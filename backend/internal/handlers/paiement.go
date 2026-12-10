package handlers

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"toole-backend/internal/middleware"
	"toole-backend/internal/models"
	"toole-backend/internal/paiements"
)

// Paiement mobile money d'une course — voir le paquet paiements pour la règle
// centrale : une notification déclenche une consultation, elle ne prouve rien.
//
// Qui paie : le commanditaire (partenaire, collaborateur, particulier), depuis
// son espace. Le paiement par le destinataire à la remise — l'équivalent du
// paiement à la livraison — n'est pas fait : il passerait par le lien de
// suivi, que n'importe qui peut ouvrir, et demande d'abord une décision sur ce
// qu'on y laisse faire.

const delaiAgregateur = 20 * time.Second

// Paiement tel que le voient le partenaire et la compagnie.
type Paiement struct {
	Reference          string     `json:"reference"`
	Statut             string     `json:"statut"`
	Montant            int        `json:"montant"`
	Devise             string     `json:"devise"`
	URLPaiement        *string    `json:"url_paiement,omitempty"`
	Operateur          *string    `json:"operateur,omitempty"`
	ReferenceOperateur *string    `json:"reference_operateur,omitempty"`
	Motif              *string    `json:"motif,omitempty"`
	CreeLe             time.Time  `json:"cree_le"`
	IssueLe            *time.Time `json:"issue_le,omitempty"`
}

// EtatPaiement répond à « peut-on payer cette course, et où en est-on ? ».
// `possible` et `raison` évitent au front de recalculer la règle : un bouton
// qui s'affiche puis répond 409 enseigne surtout à ne plus cliquer.
type EtatPaiement struct {
	Possible bool      `json:"possible"`
	Raison   string    `json:"raison,omitempty"`
	Montant  *int      `json:"montant,omitempty"`
	Devise   string    `json:"devise"`
	Dernier  *Paiement `json:"dernier,omitempty"`
}

func (d *Deps) agregateur() paiements.Agregateur {
	if d.Paiements == nil {
		return paiements.NonConfigure{}
	}
	return d.Paiements
}

func (d *Deps) expirationPaiement() time.Duration {
	if d.Config == nil || d.Config.PaiementExpirationMin <= 0 {
		return 30 * time.Minute
	}
	return time.Duration(d.Config.PaiementExpirationMin) * time.Minute
}

// coursePayable : ce qu'il faut savoir d'une course pour décider du paiement.
type coursePayable struct {
	compagnieID  uuid.UUID
	partenaireID *uuid.UUID
	numero       int
	statut       models.StatutCourse
	montant      *int
	devise       string
}

func (d *Deps) chargerCoursePayable(ctx context.Context, courseID uuid.UUID) (coursePayable, error) {
	var cp coursePayable
	// Le montant est celui **figé sur la course** : le prix corrigé après
	// pesée s'il existe, sinon le prix annoncé à la commande. Jamais recalculé
	// ici — le barème a pu changer depuis.
	err := d.DB.QueryRow(ctx, `
		SELECT co.compagnie_id, co.partenaire_id, co.numero, co.statut,
		       COALESCE(co.prix_final, co.prix_estime),
		       COALESCE(bl.devise, tp.devise, 'XOF')
		FROM courses co
		LEFT JOIN baremes_livraison bl ON bl.id = co.bareme_id
		LEFT JOIN tarifs_partenaires tp ON tp.id = co.tarif_partenaire_id
		WHERE co.id = $1
	`, courseID).Scan(&cp.compagnieID, &cp.partenaireID, &cp.numero, &cp.statut, &cp.montant, &cp.devise)
	return cp, err
}

const colonnesPaiement = `reference, statut, montant, devise, url_paiement, operateur,
	reference_operateur, motif, created_at, issue_le`

func scannerPaiement(row pgx.Row) (Paiement, error) {
	var p Paiement
	err := row.Scan(&p.Reference, &p.Statut, &p.Montant, &p.Devise, &p.URLPaiement,
		&p.Operateur, &p.ReferenceOperateur, &p.Motif, &p.CreeLe, &p.IssueLe)
	return p, err
}

// etatPaiement assemble la réponse commune aux trois lectures.
func (d *Deps) etatPaiement(ctx context.Context, courseID uuid.UUID, cp coursePayable) (EtatPaiement, error) {
	e := EtatPaiement{Montant: cp.montant, Devise: cp.devise}

	dernier, err := scannerPaiement(d.DB.QueryRow(ctx,
		`SELECT `+colonnesPaiement+` FROM paiements WHERE course_id = $1 ORDER BY created_at DESC LIMIT 1`,
		courseID))
	switch {
	case err == nil:
		e.Dernier = &dernier
	case !errors.Is(err, pgx.ErrNoRows):
		return e, err
	}

	var regle bool
	if err := d.DB.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM paiements WHERE course_id = $1 AND statut IN ('reussi', 'anomalie'))
	`, courseID).Scan(&regle); err != nil {
		return e, err
	}

	switch {
	case regle:
		e.Raison = "Un paiement a déjà été encaissé pour cette course."
	case !paiements.EstConfigure(d.agregateur()):
		e.Raison = "Le paiement mobile money n'est pas encore activé."
	case cp.statut == models.CourseAnnulee || cp.statut == models.CourseEchec:
		// Facturer ou non une course non livrée est une décision commerciale
		// de la compagnie ; le code ne la prend pas à sa place.
		e.Raison = "Cette course est close sans livraison : rien à régler ici."
	case cp.montant == nil || *cp.montant <= 0:
		// Inventer un montant serait pire que de n'en demander aucun.
		e.Raison = "Aucun prix n'est fixé sur cette course : réglez-la directement avec votre compagnie."
	default:
		e.Possible = true
	}
	return e, nil
}

// ObtenirPaiementCommande (partenaire, collaborateur).
func (d *Deps) ObtenirPaiementCommande(c *fiber.Ctx) error {
	courseID, cp, err := d.commandePayable(c)
	if err != nil {
		return err
	}
	e, err := d.etatPaiement(c.Context(), courseID, cp)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}
	return c.JSON(e)
}

// ObtenirPaiementCourse (compagnie).
func (d *Deps) ObtenirPaiementCourse(c *fiber.Ctx) error {
	claims := middleware.ClaimsDe(c)
	courseID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "identifiant de course invalide")
	}
	cp, err := d.chargerCoursePayable(c.Context(), courseID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (claims.CompagnieID == nil || cp.compagnieID != *claims.CompagnieID)) {
		return fiber.NewError(fiber.StatusNotFound, "course introuvable")
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}
	e, err := d.etatPaiement(c.Context(), courseID, cp)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}
	// La compagnie ne paie pas : elle lit. Le bouton n'a pas à apparaître
	// chez elle, et l'adresse de la page de paiement ne la concerne pas.
	e.Possible = false
	if e.Dernier != nil {
		e.Dernier.URLPaiement = nil
	}
	return c.JSON(e)
}

// commandePayable charge une commande du partenaire appelant. Une commande
// d'un autre partenaire rend le même 404 qu'une commande inexistante.
func (d *Deps) commandePayable(c *fiber.Ctx) (uuid.UUID, coursePayable, error) {
	claims := middleware.ClaimsDe(c)
	if claims.PartenaireID == nil {
		return uuid.Nil, coursePayable{}, fiber.NewError(fiber.StatusForbidden, "compte partenaire requis")
	}
	courseID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return uuid.Nil, coursePayable{}, fiber.NewError(fiber.StatusBadRequest, "identifiant de commande invalide")
	}
	cp, err := d.chargerCoursePayable(c.Context(), courseID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (cp.partenaireID == nil || *cp.partenaireID != *claims.PartenaireID)) {
		return uuid.Nil, coursePayable{}, fiber.NewError(fiber.StatusNotFound, "commande introuvable")
	}
	if err != nil {
		return uuid.Nil, coursePayable{}, fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}
	return courseID, cp, nil
}

// InitierPaiementCommande (partenaire, collaborateur) — ouvre une page de
// paiement chez l'agrégateur et en renvoie l'adresse.
//
// Deux clics donnent la même page : une tentative encore ouverte est rendue
// telle quelle, au lieu d'en ouvrir une seconde que le client pourrait payer
// aussi.
func (d *Deps) InitierPaiementCommande(c *fiber.Ctx) error {
	claims := middleware.ClaimsDe(c)
	courseID, cp, err := d.commandePayable(c)
	if err != nil {
		return err
	}
	ctx := c.Context()

	e, err := d.etatPaiement(ctx, courseID, cp)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}
	if e.Dernier != nil && e.Dernier.Statut == string(paiements.EnAttente) && e.Dernier.URLPaiement != nil {
		return c.JSON(e.Dernier)
	}
	if !e.Possible {
		code := fiber.StatusConflict
		if !paiements.EstConfigure(d.agregateur()) {
			code = fiber.StatusServiceUnavailable
		}
		return fiber.NewError(code, e.Raison)
	}

	// Une tentative ouverte sans adresse est une initiation interrompue
	// (agrégateur muet, processus arrêté) : elle ne mènera nulle part.
	if _, err := d.DB.Exec(ctx, `
		UPDATE paiements SET statut = 'echoue', motif = 'initiation interrompue', issue_le = now()
		WHERE course_id = $1 AND statut = 'en_attente' AND url_paiement IS NULL
	`, courseID); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}

	reference, err := paiements.NouvelleReference()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}
	ag := d.agregateur()
	role := string(claims.Role)
	tag, err := d.DB.Exec(ctx, `
		INSERT INTO paiements (course_id, compagnie_id, reference, agregateur, montant, devise,
		                       initie_par, initie_par_role)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT DO NOTHING
	`, courseID, cp.compagnieID, reference, ag.Nom(), *cp.montant, cp.devise, claims.UtilisateurID, role)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}
	if tag.RowsAffected() == 0 {
		// Un autre clic vient d'ouvrir une tentative, à la même seconde.
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{
			"erreur": "un paiement vient d'être lancé pour cette commande, réessayez dans un instant",
		})
	}

	ctxAg, annuler := context.WithTimeout(context.Background(), delaiAgregateur)
	defer annuler()
	base := strings.TrimRight(d.Config.URLPublique, "/")
	init, err := ag.Initier(ctxAg, paiements.Demande{
		Reference:       reference,
		Montant:         *cp.montant,
		Devise:          cp.devise,
		Description:     "Livraison " + FormaterNumero(cp.numero),
		URLNotification: base + "/api/public/paiements/notification",
		URLRetour:       strings.TrimRight(d.Config.URLEspacePartenaire, "/"),
	})
	if err != nil || init.URLPaiement == "" {
		log.Printf("paiement %s : initiation refusée par %s : %v", reference, ag.Nom(), err)
		_, _ = d.DB.Exec(ctx, `
			UPDATE paiements SET statut = 'echoue', motif = 'page de paiement non ouverte', issue_le = now()
			WHERE reference = $1
		`, reference)
		return fiber.NewError(fiber.StatusBadGateway,
			"le service de paiement n'a pas répondu, réessayez dans un instant")
	}

	p, err := scannerPaiement(d.DB.QueryRow(ctx, `
		UPDATE paiements SET url_paiement = $2 WHERE reference = $1
		RETURNING `+colonnesPaiement, reference, init.URLPaiement))
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}
	return c.Status(fiber.StatusCreated).JSON(p)
}

// NotificationPaiement — appelée par l'agrégateur, sans authentification
// Toolé. La signature est vérifiée par l'agrégateur concerné ; elle filtre le
// bruit, mais **ce n'est pas elle qui marque une course réglée** : c'est la
// consultation qui suit, faite avec nos identifiants.
//
// Codes rendus : 401 si la signature est refusée ; 200 si la référence est
// inconnue (une relance n'y changerait rien) ; 503 si la consultation échoue,
// pour que l'agrégateur relance.
func (d *Deps) NotificationPaiement(c *fiber.Ctx) error {
	ag := d.agregateur()
	if !paiements.EstConfigure(ag) {
		return fiber.NewError(fiber.StatusServiceUnavailable, "paiement non activé")
	}

	entetes := make(map[string]string)
	c.Request().Header.VisitAll(func(cle, valeur []byte) {
		entetes[strings.ToLower(string(cle))] = string(valeur)
	})
	reference, err := ag.ReferenceNotifiee(entetes, c.Body())
	if err != nil {
		log.Printf("paiements : notification refusée (%s) : %v", c.IP(), err)
		return fiber.NewError(fiber.StatusUnauthorized, "notification refusée")
	}

	ctx, annuler := context.WithTimeout(context.Background(), delaiAgregateur)
	defer annuler()
	_, err = paiements.Rapprocher(ctx, d.DB, ag, reference, d.expirationPaiement())
	switch {
	case errors.Is(err, paiements.ErrReferenceInconnue):
		log.Printf("paiements : notification pour une référence inconnue %q", reference)
		return c.JSON(fiber.Map{"ok": true})
	case err != nil:
		log.Printf("paiements : rapprochement de %s échoué : %v", reference, err)
		return fiber.NewError(fiber.StatusServiceUnavailable, "réessayez plus tard")
	}
	return c.JSON(fiber.Map{"ok": true})
}
