package handlers

import (
	"errors"
	"regexp"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"toole-backend/internal/middleware"
	"toole-backend/internal/models"
	"toole-backend/internal/util"
)

// Commande par un particulier.
//
// Le client a demandé qu'un particulier puisse « demander un livreur »
// lui-même. Ce n'est pas une marketplace pour autant : le particulier arrive
// par le **lien d'une compagnie** (WhatsApp, affiche, QR code) et commande chez
// elle seule. Il ne choisit pas entre plusieurs compagnies.
//
// Côté données, un particulier est un partenaire de type `particulier`, avec
// un compte principal et aucun collaborateur. Toute la mécanique de commande
// des entreprises s'applique telle quelle — commande, suivi, reçu, annulation,
// cloisonnement — sans en écrire une seconde version.
//
// Ce qui n'est pas fait : la vérification du numéro par SMS. Il n'y a pas de
// passerelle (voir CLAUDE.md). Le garde-fou est ailleurs : la compagnie ouvre
// et ferme son lien, et **assigne chaque course à la main** — une commande
// fantaisiste ne part pas d'elle-même.

// codePublicValide : ce qu'accepte la contrainte en base, vérifié avant pour
// rendre un message lisible plutôt qu'une violation de contrainte.
var codePublicValide = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,59}$`)

var accents = strings.NewReplacer(
	"à", "a", "â", "a", "ä", "a", "á", "a", "ã", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i",
	"ó", "o", "ò", "o", "ô", "o", "ö", "o", "õ", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ç", "c", "ñ", "n",
)

var horsSlug = regexp.MustCompile(`[^a-z0-9]+`)

// CodePublicDepuisNom tire du nom de la compagnie le code de son lien :
// « Toolé Démo » → « toole-demo ». Même règle que la reprise en SQL de la
// migration 0015.
func CodePublicDepuisNom(nom string) string {
	s := horsSlug.ReplaceAllString(accents.Replace(strings.ToLower(nom)), "-")
	s = strings.Trim(s, "-")
	if len(s) > 40 {
		s = strings.Trim(s[:40], "-")
	}
	if len(s) < 2 {
		return "compagnie"
	}
	return s
}

// CompagniePublique est tout ce que le lien révèle d'une compagnie : son nom,
// pour que le particulier sache chez qui il commande. Rien d'autre.
type CompagniePublique struct {
	Nom  string `json:"nom"`
	Code string `json:"code"`
}

// ObtenirCompagniePublique (public) — résout le lien d'une compagnie.
//
// Un code inconnu et un lien fermé rendent le **même** 404 : la réponse ne
// doit pas servir à dresser la liste des compagnies clientes de la plateforme.
func (d *Deps) ObtenirCompagniePublique(c *fiber.Ctx) error {
	code := strings.ToLower(strings.TrimSpace(c.Params("code")))
	if !codePublicValide.MatchString(code) {
		return fiber.NewError(fiber.StatusNotFound, "lien inconnu ou désactivé")
	}
	var p CompagniePublique
	err := d.DB.QueryRow(c.Context(), `
		SELECT nom, code_public FROM compagnies
		WHERE code_public = $1 AND accepte_particuliers AND statut = 'actif'
	`, code).Scan(&p.Nom, &p.Code)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "lien inconnu ou désactivé")
	}
	return c.JSON(p)
}

type registerParticulierBody struct {
	CodeCompagnie string `json:"code_compagnie"`
	Nom           string `json:"nom"`
	Telephone     string `json:"telephone"`
	MotDePasse    string `json:"mot_de_passe"`
}

// RegisterParticulier (public) — ouvre un compte particulier chez la
// compagnie du lien, et le connecte aussitôt.
func (d *Deps) RegisterParticulier(c *fiber.Ctx) error {
	var body registerParticulierBody
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "corps de requête invalide")
	}
	body.CodeCompagnie = strings.ToLower(strings.TrimSpace(body.CodeCompagnie))
	body.Nom = tronquer(body.Nom, 120)
	body.Telephone = strings.TrimSpace(body.Telephone)
	if body.Nom == "" || body.Telephone == "" || len(body.MotDePasse) < 8 {
		return fiber.NewError(fiber.StatusBadRequest,
			"nom, telephone et mot_de_passe (8+ caractères) requis")
	}

	ctx := c.Context()

	// La compagnie vient du lien, jamais d'un identifiant envoyé par
	// l'appelant ; et seulement si elle a ouvert son lien.
	var compagnieID uuid.UUID
	if err := d.DB.QueryRow(ctx, `
		SELECT id FROM compagnies
		WHERE code_public = $1 AND accepte_particuliers AND statut = 'actif'
	`, body.CodeCompagnie).Scan(&compagnieID); err != nil {
		return fiber.NewError(fiber.StatusNotFound, "lien inconnu ou désactivé")
	}

	_, telephoneHash, errTel := hacherTelephone(body.Telephone)
	if errTel != nil {
		return errTel
	}
	mdpHash, err := util.HashMotDePasse(body.MotDePasse)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}

	tx, err := d.DB.Begin(ctx)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}
	defer tx.Rollback(ctx)

	var partenaireID uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO partenaires (compagnie_id, nom, telephone_hash, type)
		VALUES ($1, $2, $3, 'particulier') RETURNING id
	`, compagnieID, body.Nom, telephoneHash).Scan(&partenaireID); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "inscription échouée")
	}

	var utilisateurID uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO utilisateurs (role, nom, telephone_hash, mot_de_passe_hash, compagnie_id, partenaire_id)
		VALUES ('partenaire', $1, $2, $3, $4, $5) RETURNING id
	`, body.Nom, telephoneHash, mdpHash, compagnieID, partenaireID).Scan(&utilisateurID); err != nil {
		// Un numéro = un compte, tous rôles confondus. On le dit sans préciser
		// de quel compte il s'agit ni chez quelle compagnie.
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return fiber.NewError(fiber.StatusConflict,
				"ce numéro a déjà un compte : connectez-vous avec votre mot de passe")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "inscription échouée")
	}

	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}

	token, refresh, err := d.emettreJetons(ctx, middleware.Claims{
		UtilisateurID: utilisateurID,
		Role:          models.RolePartenaire,
		CompagnieID:   &compagnieID,
		PartenaireID:  &partenaireID,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"token":         token,
		"refresh_token": refresh,
	})
}

// CommandePublique est le réglage du lien, vu depuis le dashboard.
type CommandePublique struct {
	CodePublic          string `json:"code_public"`
	AccepteParticuliers bool   `json:"accepte_particuliers"`
	NbParticuliers      int    `json:"nb_particuliers"`
}

func (d *Deps) lireCommandePublique(c *fiber.Ctx, compagnieID uuid.UUID) (CommandePublique, error) {
	var cp CommandePublique
	err := d.DB.QueryRow(c.Context(), `
		SELECT code_public, accepte_particuliers,
		       (SELECT count(*) FROM partenaires
		         WHERE compagnie_id = $1 AND type = 'particulier')
		FROM compagnies WHERE id = $1
	`, compagnieID).Scan(&cp.CodePublic, &cp.AccepteParticuliers, &cp.NbParticuliers)
	return cp, err
}

// ObtenirCommandePublique (compagnie) — l'état de son lien.
func (d *Deps) ObtenirCommandePublique(c *fiber.Ctx) error {
	claims := middleware.ClaimsDe(c)
	cp, err := d.lireCommandePublique(c, *claims.CompagnieID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}
	return c.JSON(cp)
}

type majCommandePubliqueBody struct {
	CodePublic          *string `json:"code_public"`
	AccepteParticuliers *bool   `json:"accepte_particuliers"`
}

// MajCommandePublique (compagnie) — ouvre ou ferme le lien, change son code.
//
// Changer le code invalide les liens et affiches déjà diffusés : c'est voulu,
// c'est le moyen de couper un lien qui circule là où il ne devrait pas. Les
// comptes déjà créés, eux, restent valides.
func (d *Deps) MajCommandePublique(c *fiber.Ctx) error {
	claims := middleware.ClaimsDe(c)
	var body majCommandePubliqueBody
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "corps de requête invalide")
	}
	if body.CodePublic != nil {
		code := strings.ToLower(strings.TrimSpace(*body.CodePublic))
		if !codePublicValide.MatchString(code) {
			return fiber.NewError(fiber.StatusBadRequest,
				"le code ne peut contenir que des lettres minuscules, des chiffres et des tirets (2 à 60 caractères)")
		}
		body.CodePublic = &code
	}

	_, err := d.DB.Exec(c.Context(), `
		UPDATE compagnies SET
			code_public = COALESCE($2, code_public),
			accepte_particuliers = COALESCE($3, accepte_particuliers)
		WHERE id = $1
	`, *claims.CompagnieID, body.CodePublic, body.AccepteParticuliers)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return fiber.NewError(fiber.StatusConflict, "ce code est déjà pris")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "mise à jour échouée")
	}

	cp, err := d.lireCommandePublique(c, *claims.CompagnieID)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "compagnie introuvable")
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}
	return c.JSON(cp)
}
