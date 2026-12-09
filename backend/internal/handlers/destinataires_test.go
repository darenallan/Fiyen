package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"fiyen-backend/internal/middleware"
	"fiyen-backend/internal/models"
	"fiyen-backend/internal/testdb"
	"fiyen-backend/internal/util"
)

// `destinataires` est partagée entre toutes les compagnies. La recherche par
// numéro ne doit pas devenir un annuaire : une compagnie ne doit pas lire le
// nom qu'un concurrent a saisi pour l'un de ses clients.

func rechercherDestinataire(t *testing.T, pool *pgxpool.Pool, compagnieID uuid.UUID, telephone string) int {
	t.Helper()
	deps := &Deps{DB: pool}
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("claims", &middleware.Claims{Role: models.RoleCompagnie, CompagnieID: &compagnieID})
		return c.Next()
	})
	app.Get("/recherche", deps.RechercherDestinataireParTelephone)

	rep, err := app.Test(httptest.NewRequest(http.MethodGet,
		"/recherche?telephone="+url.QueryEscape(telephone), nil), 5000)
	if err != nil {
		t.Fatalf("appel: %v", err)
	}
	defer rep.Body.Close()
	return rep.StatusCode
}

func TestRechercheDestinataire_CloisonneeParCompagnie(t *testing.T) {
	pool := testdb.Ouvrir(t)
	jeu := testdb.CreerJeu(t, pool, time.Now().Add(time.Hour))
	ctx := context.Background()

	// Un vrai hash, pour passer par le même calcul que le handler.
	telephone := "+2267" + uuid.NewString()[:7]
	if _, err := pool.Exec(ctx, `UPDATE destinataires SET telephone_hash = $1 WHERE id = $2`,
		util.HashTelephone(telephone), jeu.DestinataireID); err != nil {
		t.Fatalf("préparation: %v", err)
	}

	var concurrente uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO compagnies (nom) VALUES ($1) RETURNING id`,
		"Concurrente "+uuid.NewString()[:8]).Scan(&concurrente); err != nil {
		t.Fatalf("préparation: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM compagnies WHERE id = $1`, concurrente) })

	// La compagnie qui l'a livré le retrouve.
	if code := rechercherDestinataire(t, pool, jeu.CompagnieID, telephone); code != fiber.StatusOK {
		t.Errorf("la compagnie qui a livré ce destinataire doit le retrouver, reçu %d", code)
	}
	// Le concurrent, qui ne l'a jamais livré, reçoit le même 404 qu'un numéro
	// inconnu : rien ne lui dit que ce numéro existe ailleurs.
	if code := rechercherDestinataire(t, pool, concurrente, telephone); code != fiber.StatusNotFound {
		t.Errorf("une autre compagnie ne doit pas lire ce destinataire, reçu %d", code)
	}
}
