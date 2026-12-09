package handlers

import (
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"fiyen-backend/internal/middleware"
)

// RechercherDestinataireParTelephone (compagnie) — résout un numéro de téléphone en
// destinataire_id pour la création de course depuis le dashboard, sans jamais
// exposer le numéro en clair d'un autre destinataire.
func (d *Deps) RechercherDestinataireParTelephone(c *fiber.Ctx) error {
	telephone := c.Query("telephone")
	if telephone == "" {
		return fiber.NewError(fiber.StatusBadRequest, "paramètre telephone requis")
	}

	claims := middleware.ClaimsDe(c)
	if claims.CompagnieID == nil {
		return fiber.NewError(fiber.StatusForbidden, "compte compagnie requis")
	}

	_, telephoneHash, errTel := hacherTelephone(telephone)
	if errTel != nil {
		return errTel
	}

	// `destinataires` est commune à toute la plateforme, et son `nom` peut
	// avoir été saisi par un partenaire d'une **autre** compagnie. Le rendre
	// tel quel révélait à n'importe quelle compagnie qui un concurrent livre.
	//
	// Le destinataire n'est donc visible que si :
	//   - il a déjà été livré par cette compagnie (elle connaît ce nom), ou
	//   - il a lui-même ouvert un compte, et a donc choisi son nom en sachant
	//     qu'une compagnie le retrouverait par son numéro.
	// Sinon, la réponse est le même 404 qu'un numéro inconnu.
	var id uuid.UUID
	var nom string
	err := d.DB.QueryRow(c.Context(), `
		SELECT d.id, d.nom FROM destinataires d
		WHERE d.telephone_hash = $1
		  AND (EXISTS (SELECT 1 FROM courses co
		               WHERE co.destinataire_id = d.id AND co.compagnie_id = $2)
		    OR EXISTS (SELECT 1 FROM utilisateurs u WHERE u.destinataire_id = d.id))`,
		telephoneHash, *claims.CompagnieID,
	).Scan(&id, &nom)

	if err == pgx.ErrNoRows {
		return fiber.NewError(fiber.StatusNotFound, "aucun destinataire trouvé pour ce numéro")
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "requête échouée")
	}

	return c.JSON(fiber.Map{"id": id, "nom": nom})
}
