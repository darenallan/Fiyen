package handlers

import (
	"context"
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"fiyen-backend/internal/middleware"
)

// Tarif au poids, par partenaire.
//
// Certains partenaires ne sont pas facturés au barème de la compagnie mais au
// kilo : « Orange envoie 10 kg, le kilo fait tant ». La compagnie saisit ce
// prix à la main, partenaire par partenaire ; il prime sur le barème pour les
// commandes de ce partenaire.
//
// Comme le barème, le tarif est **immuable** : le changer, c'est publier une
// nouvelle version. Une version sans prix (`prix_par_kg` nul) remet le
// partenaire au barème de la compagnie.

// sqlPrixParKgEnVigueur s'insère dans une requête qui expose l'alias `p` pour
// `partenaires`. Une seule définition : la liste du dashboard et la fiche du
// partenaire ne doivent pas pouvoir afficher deux tarifs différents.
const sqlPrixParKgEnVigueur = `(SELECT tp.prix_par_kg FROM tarifs_partenaires tp
	WHERE tp.partenaire_id = p.id ORDER BY tp.created_at DESC, tp.id DESC LIMIT 1)`

// TarifPartenaire est une version publiée du tarif au poids.
type TarifPartenaire struct {
	ID         uuid.UUID `json:"id"`
	PrixParKg  *int      `json:"prix_par_kg"`
	Devise     string    `json:"devise"`
	Motif      *string   `json:"motif,omitempty"`
	AuteurRole *string   `json:"auteur_role,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

const colonnesTarif = `id, prix_par_kg, devise, motif, auteur_role, created_at`

func scannerTarif(row pgx.Row) (TarifPartenaire, error) {
	var t TarifPartenaire
	err := row.Scan(&t.ID, &t.PrixParKg, &t.Devise, &t.Motif, &t.AuteurRole, &t.CreatedAt)
	return t, err
}

// tarifAuPoidsEnVigueur rend la version en vigueur **si elle porte un prix**,
// nil sinon (jamais publié, ou remis au barème).
func tarifAuPoidsEnVigueur(ctx context.Context, db lecteur, partenaireID uuid.UUID) (*TarifPartenaire, error) {
	t, err := scannerTarif(db.QueryRow(ctx,
		`SELECT `+colonnesTarif+` FROM tarifs_partenaires
		 WHERE partenaire_id = $1 ORDER BY created_at DESC, id DESC LIMIT 1`, partenaireID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if t.PrixParKg == nil {
		return nil, nil
	}
	return &t, nil
}

// ObtenirTarifPartenaire (compagnie) — tarif en vigueur et historique.
func (d *Deps) ObtenirTarifPartenaire(c *fiber.Ctx) error {
	partenaireID, err := d.partenaireVise(c)
	if err != nil {
		return err
	}

	rows, err := d.DB.Query(c.Context(),
		`SELECT `+colonnesTarif+` FROM tarifs_partenaires
		 WHERE partenaire_id = $1 ORDER BY created_at DESC, id DESC LIMIT 50`, partenaireID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "lecture du tarif échouée")
	}
	defer rows.Close()

	historique := []TarifPartenaire{}
	for rows.Next() {
		t, err := scannerTarif(rows)
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "lecture du tarif échouée")
		}
		historique = append(historique, t)
	}

	// « actuel » n'est renseigné que si le partenaire est réellement facturé au
	// poids : une dernière version sans prix veut dire « au barème ».
	var actuel *TarifPartenaire
	if len(historique) > 0 && historique[0].PrixParKg != nil {
		actuel = &historique[0]
	}
	return c.JSON(fiber.Map{"actuel": actuel, "historique": historique})
}

type publierTarifBody struct {
	// Nul pour remettre le partenaire au barème de la compagnie.
	PrixParKg *int   `json:"prix_par_kg"`
	Motif     string `json:"motif"`
}

// PublierTarifPartenaire (compagnie) — fixe (ou retire) le prix au kilo d'un
// partenaire. Les commandes déjà passées gardent le prix figé à leur création.
func (d *Deps) PublierTarifPartenaire(c *fiber.Ctx) error {
	claims := middleware.ClaimsDe(c)
	partenaireID, err := d.partenaireVise(c)
	if err != nil {
		return err
	}

	var body publierTarifBody
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "corps de requête invalide")
	}
	if body.PrixParKg != nil && (*body.PrixParKg <= 0 || *body.PrixParKg > 1_000_000) {
		return fiber.NewError(fiber.StatusBadRequest, "le prix du kilo doit être compris entre 1 et 1 000 000")
	}

	role := string(claims.Role)
	t, err := scannerTarif(d.DB.QueryRow(c.Context(), `
		INSERT INTO tarifs_partenaires (partenaire_id, compagnie_id, prix_par_kg, motif, auteur_id, auteur_role)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING `+colonnesTarif,
		partenaireID, *claims.CompagnieID, body.PrixParKg,
		nilSiVide(tronquer(body.Motif, 200)), claims.UtilisateurID, role))
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "publication du tarif échouée")
	}
	return c.Status(fiber.StatusCreated).JSON(t)
}
