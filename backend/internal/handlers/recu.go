package handlers

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"fiyen-backend/internal/middleware"
	"fiyen-backend/internal/models"
)

// Reçu de course.
//
// Le reçu **n'a pas de numéro à lui** : c'est celui de la course, `FY-1042`.
// Une seconde numérotation obligerait à demander « lequel des deux ? » à chaque
// appel téléphonique, et il n'existe qu'un reçu par course.
//
// Le montant n'y figure **que s'il a été calculé** : prix figé à la commande
// (barème de la compagnie ou tarif au poids du partenaire), corrigé le cas
// échéant au retrait. Sans prix figé, aucun montant — un chiffre inventé sur
// un justificatif serait pire qu'aucun.

// Facturation est le détail chiffré du reçu, absent quand aucun prix n'a été
// figé. Avec lui, le reçu devient une facture.
type Facturation struct {
	// Mode : « poids » (tarif au kilo du partenaire) ou « bareme ».
	Mode            string   `json:"mode"`
	PoidsDeclareKg  *float64 `json:"poids_declare_kg,omitempty"`
	PoidsConstateKg *float64 `json:"poids_constate_kg,omitempty"`
	PrixParKg       *int     `json:"prix_par_kg,omitempty"`
	DistanceKm      *float64 `json:"distance_km,omitempty"`
	// PrixEstime est le prix annoncé à la commande ; PrixFinal, celui
	// recalculé après pesée. Montant est ce qui est dû : le final s'il
	// existe, l'annoncé sinon.
	PrixEstime *int   `json:"prix_estime,omitempty"`
	PrixFinal  *int   `json:"prix_final,omitempty"`
	Montant    int    `json:"montant"`
	Devise     string `json:"devise"`
}

// Recu rassemble ce qu'un document imprimé doit porter.
type Recu struct {
	Numero string              `json:"numero"`
	Statut models.StatutCourse `json:"statut"`

	CompagnieNom  string  `json:"compagnie_nom"`
	PartenaireNom *string `json:"partenaire_nom,omitempty"`
	// L'enseigne facturée : son type et son repère, pour l'en-tête.
	PartenaireType   *string `json:"partenaire_type,omitempty"`
	PartenaireRepere *string `json:"partenaire_repere,omitempty"`

	// Facturation est nil sans prix figé. Elle n'est jamais rendue sur la page
	// publique partagée au destinataire : le tarif est une affaire entre la
	// compagnie et son client, pas avec celui qui reçoit le colis.
	Facturation *Facturation `json:"facturation,omitempty"`

	DestinataireNom string  `json:"destinataire_nom"`
	AdresseDepart   string  `json:"adresse_depart"`
	RepereDepart    *string `json:"repere_depart,omitempty"`
	AdresseArrivee  string  `json:"adresse_arrivee"`
	RepereArrivee   *string `json:"repere_arrivee,omitempty"`

	DescriptionColis *string `json:"description_colis,omitempty"`
	Instructions     *string `json:"instructions,omitempty"`
	CreeParNom       *string `json:"cree_par_nom,omitempty"`

	// LivreurNom n'est renseigné que pour la compagnie. Le partenaire et le
	// destinataire ne connaissent jamais l'identité de leur livreur — c'est la
	// garantie centrale du produit, et un reçu imprimé la ferait tomber pour de
	// bon, sur papier.
	LivreurNom *string `json:"livreur_nom,omitempty"`

	// Journal donne les horaires réels de chaque étape. C'est ce qui distingue
	// un reçu d'une simple fiche : sans lui, le document dirait « livrée » sans
	// dire quand.
	Journal []EvenementJournal `json:"journal"`

	// MotifCloture : pourquoi la course s'est close sans livraison (annulation
	// par la compagnie, échec). Absent sinon. Jamais rendu sur la page publique
	// partagée : c'est un texte libre, écrit pour le partenaire.
	MotifCloture *string `json:"motif_cloture,omitempty"`

	// Preuve est absente tant que le livreur n'a rien déposé — et elle peut le
	// rester : la remise n'est pas conditionnée à une signature. L'image ne
	// voyage pas ici (voir `LireMediaPreuve`), seulement de quoi savoir qu'elle
	// existe et l'aller chercher.
	Preuve *Preuve `json:"preuve,omitempty"`

	CreeLe time.Time `json:"cree_le"`
	// EmisLe est l'instant de génération du document, distinct de la course.
	// Deux impressions du même reçu portent des instants différents, et c'est
	// voulu : cela dit quand la copie a été tirée.
	EmisLe time.Time `json:"emis_le"`
}

// chargerRecu lit tout ce qu'un reçu porte, sans contrôle d'accès : les deux
// appelants ont déjà fait le leur, chacun selon sa règle.
func (d *Deps) chargerRecu(c *fiber.Ctx, courseID uuid.UUID, avecLivreur bool) (*Recu, error) {
	ctx := c.Context()

	var (
		r Recu
		// Local à l'appel : une variable de paquet serait partagée entre
		// requêtes simultanées, et un reçu porterait le numéro d'un autre.
		numero int
		f      Facturation
		devise *string
		distM  *int
	)
	err := d.DB.QueryRow(ctx, `
		SELECT co.numero, co.statut,
		       comp.nom, p.nom, p.type, p.repere,
		       d.nom,
		       co.adresse_depart, co.repere_depart,
		       co.adresse_arrivee, co.repere_arrivee,
		       co.description_colis, co.instructions,
		       u.nom, l.nom,
		       co.created_at, co.motif_cloture,
		       co.poids_declare_kg::float8, co.poids_constate_kg::float8,
		       co.prix_par_kg, co.prix_estime, co.prix_final,
		       co.distance_estimee_m, COALESCE(tp.devise, bl.devise)
		FROM courses co
		JOIN compagnies comp ON comp.id = co.compagnie_id
		JOIN destinataires d ON d.id = co.destinataire_id
		LEFT JOIN partenaires p ON p.id = co.partenaire_id
		LEFT JOIN utilisateurs u ON u.id = co.cree_par
		LEFT JOIN livreurs l ON l.id = co.livreur_id
		LEFT JOIN tarifs_partenaires tp ON tp.id = co.tarif_partenaire_id
		LEFT JOIN baremes_livraison bl ON bl.id = co.bareme_id
		WHERE co.id = $1
	`, courseID).Scan(
		&numero, &r.Statut,
		&r.CompagnieNom, &r.PartenaireNom, &r.PartenaireType, &r.PartenaireRepere,
		&r.DestinataireNom,
		&r.AdresseDepart, &r.RepereDepart,
		&r.AdresseArrivee, &r.RepereArrivee,
		&r.DescriptionColis, &r.Instructions,
		&r.CreeParNom, &r.LivreurNom,
		&r.CreeLe, &r.MotifCloture,
		&f.PoidsDeclareKg, &f.PoidsConstateKg,
		&f.PrixParKg, &f.PrixEstime, &f.PrixFinal,
		&distM, &devise,
	)
	if err == pgx.ErrNoRows {
		return nil, fiber.NewError(fiber.StatusNotFound, "course introuvable")
	}
	if err != nil {
		return nil, fiber.NewError(fiber.StatusInternalServerError, "lecture du reçu échouée")
	}

	r.Numero = FormaterNumero(numero)
	r.Facturation = assemblerFacturation(f, distM, devise)

	// Le livreur est retiré ici plutôt qu'omis de la requête : une seule
	// requête pour les deux audiences, et un seul endroit où la frontière se
	// franchit — celui qu'on relit quand on doute.
	if !avecLivreur {
		r.LivreurNom = nil
	}

	journal, err := d.LireJournal(ctx, courseID)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusInternalServerError, "lecture du journal échouée")
	}
	if !avecLivreur {
		journal = journalSansLivreur(journal)
	}
	r.Journal = journal

	// La preuve passe par le même interrupteur que le livreur : c'est la seule
	// autre donnée du reçu qui distingue les deux audiences.
	preuve, err := d.lirePreuveDeCourse(ctx, courseID, avecLivreur)
	if err != nil {
		return nil, err
	}
	r.Preuve = preuve

	r.EmisLe = time.Now().UTC()

	return &r, nil
}

// assemblerFacturation rend le bloc chiffré, ou nil sans prix figé.
func assemblerFacturation(f Facturation, distM *int, devise *string) *Facturation {
	montant := f.PrixFinal
	if montant == nil {
		montant = f.PrixEstime
	}
	if montant == nil {
		return nil
	}
	f.Montant = *montant
	f.Devise = "XOF"
	if devise != nil {
		f.Devise = *devise
	}
	f.Mode = "bareme"
	if f.PrixParKg != nil {
		f.Mode = ModePoids
	}
	if distM != nil {
		km := float64(*distM) / 1000
		f.DistanceKm = &km
	}
	return &f
}

// lirePreuveDeCourse rend la fiche de preuve, ou nil s'il n'y en a pas — ce qui
// n'est pas une anomalie : la remise n'est pas conditionnée à une signature.
func (d *Deps) lirePreuveDeCourse(ctx context.Context, courseID uuid.UUID, avecLivreur bool) (*Preuve, error) {
	var p Preuve
	err := d.DB.QueryRow(ctx, `
		SELECT pr.nom_receptionnaire, pr.type_media, pr.media_mime, pr.media_octets,
		       l.nom, pr.capture_le, pr.created_at
		FROM preuves_livraison pr
		JOIN livreurs l ON l.id = pr.livreur_id
		WHERE pr.course_id = $1
	`, courseID).Scan(
		&p.NomReceptionnaire, &p.TypeMedia, &p.MediaMime, &p.MediaOctets,
		&p.LivreurNom, &p.CaptureLe, &p.RecueLe,
	)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fiber.NewError(fiber.StatusInternalServerError, "lecture de la preuve échouée")
	}
	if !avecLivreur {
		p.LivreurNom = nil
	}
	return &p, nil
}

// RecuCourse (compagnie) — le reçu complet, livreur compris.
func (d *Deps) RecuCourse(c *fiber.Ctx) error {
	claims := middleware.ClaimsDe(c)
	if claims.CompagnieID == nil {
		return fiber.NewError(fiber.StatusForbidden, "compte compagnie requis")
	}

	courseID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "identifiant de course invalide")
	}

	// Le rattachement est vérifié avant de charger : sans cela, une compagnie
	// lirait le reçu d'une course d'une autre en devinant son identifiant.
	var appartient bool
	if err := d.DB.QueryRow(c.Context(),
		`SELECT true FROM courses WHERE id = $1 AND compagnie_id = $2`,
		courseID, *claims.CompagnieID).Scan(&appartient); err != nil {
		return fiber.NewError(fiber.StatusNotFound, "course introuvable")
	}

	recu, err := d.chargerRecu(c, courseID, true)
	if err != nil {
		return err
	}
	return c.JSON(recu)
}

// RecuCommande (partenaire ou collaborateur) — le même reçu, **sans le
// livreur**.
func (d *Deps) RecuCommande(c *fiber.Ctx) error {
	claims := middleware.ClaimsDe(c)
	if claims.PartenaireID == nil {
		return fiber.NewError(fiber.StatusForbidden, "compte partenaire requis")
	}

	courseID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "identifiant de course invalide")
	}

	var appartient bool
	if err := d.DB.QueryRow(c.Context(),
		`SELECT true FROM courses WHERE id = $1 AND partenaire_id = $2`,
		courseID, *claims.PartenaireID).Scan(&appartient); err != nil {
		return fiber.NewError(fiber.StatusNotFound, "commande introuvable")
	}

	recu, err := d.chargerRecu(c, courseID, false)
	if err != nil {
		return err
	}
	return c.JSON(recu)
}

// journalSansLivreur prépare le journal pour qui ne doit pas identifier le
// livreur (partenaire, page publique). Deux portes s'y ouvraient :
//
//   - l'auteur d'une étape que le livreur fait lui-même (« colis récupéré »,
//     « livré », « échec ») est son propre compte, donc son nom ;
//   - les détails d'une assignation portent son identifiant, et ceux d'une
//     réassignation celui du livreur remplacé.
//
// Les détails sont donc réduits à une liste blanche — le motif, écrit pour
// le partenaire — plutôt qu'expurgés d'une liste noire : un détail ajouté
// plus tard au journal resterait sinon visible par défaut.
func journalSansLivreur(journal []EvenementJournal) []EvenementJournal {
	propre := make([]EvenementJournal, len(journal))
	for i, e := range journal {
		if e.AuteurRole != nil && *e.AuteurRole == string(models.RoleLivreur) {
			e.AuteurNom = nil
		}
		var details map[string]string
		if motif, ok := e.Details["motif"]; ok {
			details = map[string]string{"motif": motif}
		}
		e.Details = details
		propre[i] = e
	}
	return propre
}
