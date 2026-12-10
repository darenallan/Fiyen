package handlers

import (
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"toole-backend/internal/middleware"
	"toole-backend/internal/models"
	"toole-backend/internal/tarifs"
)

// EvtJournalPoidsCorrige : le poids pesé au retrait diffère de celui annoncé.
const EvtJournalPoidsCorrige = "poids_corrige"

// CorrectionPoids est ce que rend la correction : de quoi afficher l'écart.
type CorrectionPoids struct {
	PoidsDeclareKg  *float64 `json:"poids_declare_kg,omitempty"`
	PoidsConstateKg float64  `json:"poids_constate_kg"`
	PrixParKg       *int     `json:"prix_par_kg,omitempty"`
	PrixEstime      *int     `json:"prix_estime,omitempty"`
	PrixFinal       *int     `json:"prix_final,omitempty"`
}

type corrigerPoidsBody struct {
	PoidsKg *float64 `json:"poids_kg"`
}

// CorrigerPoids (livreur assigné ou compagnie) — enregistre le poids réel.
//
// Le partenaire déclare un poids à la commande ; c'est sur la balance, au
// retrait, qu'on sait ce qu'il pèse vraiment. Le prix est alors recalculé au
// **tarif figé sur la course** — pas au tarif en vigueur aujourd'hui, qui a pu
// changer entre-temps.
//
// Le prix annoncé (`prix_estime`) n'est pas écrasé : la facture montre les
// deux, et l'écart se justifie par la ligne du journal qui dit qui a pesé, et
// quand.
//
// Le partenaire, lui, ne corrige pas : c'est sa propre déclaration qu'on
// vérifie.
func (d *Deps) CorrigerPoids(c *fiber.Ctx) error {
	claims := middleware.ClaimsDe(c)
	courseID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "identifiant de course invalide")
	}

	var body corrigerPoidsBody
	if err := c.BodyParser(&body); err != nil || body.PoidsKg == nil {
		return fiber.NewError(fiber.StatusBadRequest, "poids_kg requis")
	}
	if err := tarifs.ValiderPoids(*body.PoidsKg); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	ctx := c.Context()
	tx, err := d.DB.Begin(ctx)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}
	defer tx.Rollback(ctx)

	var (
		compagnieID uuid.UUID
		livreurID   *uuid.UUID
		statut      models.StatutCourse
		r           CorrectionPoids
	)
	// FOR UPDATE : deux corrections simultanées (le livreur et l'opérateur)
	// se sérialisent, et le journal les raconte dans l'ordre où elles ont
	// réellement pris effet.
	err = tx.QueryRow(ctx, `
		SELECT compagnie_id, livreur_id, statut,
		       poids_declare_kg::float8, prix_par_kg, prix_estime
		FROM courses WHERE id = $1 FOR UPDATE
	`, courseID).Scan(&compagnieID, &livreurID, &statut, &r.PoidsDeclareKg, &r.PrixParKg, &r.PrixEstime)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "course introuvable")
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}

	// Introuvable et interdit rendent le même 404, comme ailleurs : la réponse
	// ne doit pas confirmer qu'une course existe chez une autre compagnie.
	switch claims.Role {
	case models.RoleCompagnie:
		if claims.CompagnieID == nil || *claims.CompagnieID != compagnieID {
			return fiber.NewError(fiber.StatusNotFound, "course introuvable")
		}
		// L'opérateur peut encore corriger après la livraison — c'est souvent
		// au retour du livreur, ticket de pesée en main, qu'il le fait.
		if statut == models.CourseAnnulee {
			return fiber.NewError(fiber.StatusConflict, "course annulée : rien à facturer")
		}
	case models.RoleLivreur:
		if claims.LivreurID == nil || livreurID == nil || *claims.LivreurID != *livreurID {
			return fiber.NewError(fiber.StatusNotFound, "course introuvable")
		}
		// Le livreur pèse pendant la course, pas après l'avoir rendue.
		if statut != models.CourseAssignee && statut != models.CourseRecuperee && statut != models.CourseEnRoute {
			return fiber.NewError(fiber.StatusConflict, "le poids se corrige pendant la course")
		}
	default:
		return fiber.NewError(fiber.StatusForbidden, "rôle non autorisé")
	}

	r.PoidsConstateKg = *body.PoidsKg
	// Une course hors facturation au poids garde son prix : le poids constaté
	// y est une information pour le livreur, pas une base de calcul.
	if r.PrixParKg != nil {
		p := tarifs.CalculerAuPoids(*r.PrixParKg, r.PoidsConstateKg)
		r.PrixFinal = &p
	}

	if _, err := tx.Exec(ctx, `
		UPDATE courses SET poids_constate_kg = $2, prix_final = $3, updated_at = now()
		WHERE id = $1
	`, courseID, r.PoidsConstateKg, r.PrixFinal); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "correction du poids échouée")
	}

	details := map[string]string{
		"poids_constate_kg": strconv.FormatFloat(r.PoidsConstateKg, 'f', -1, 64),
	}
	if r.PoidsDeclareKg != nil {
		details["poids_declare_kg"] = strconv.FormatFloat(*r.PoidsDeclareKg, 'f', -1, 64)
	}
	if r.PrixFinal != nil {
		details["prix_final"] = strconv.Itoa(*r.PrixFinal)
	}
	journaliser(ctx, tx, courseID, EvtJournalPoidsCorrige, claims, details)

	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}
	return c.JSON(r)
}
