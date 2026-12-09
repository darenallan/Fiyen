package middleware

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func statutAvecJeton(t *testing.T, methode jwt.SigningMethod) int {
	t.Helper()
	charge := jwt.MapClaims{
		"utilisateur_id": uuid.New().String(),
		"role":           "compagnie",
		"exp":            time.Now().Add(time.Hour).Unix(),
	}
	signe, err := jwt.NewWithClaims(methode, charge).SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("signature: %v", err)
	}

	app := fiber.New()
	app.Get("/", AuthRequis(secret), func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Authorization", "Bearer "+signe)
	rep, err := app.Test(req)
	if err != nil {
		t.Fatalf("requête: %v", err)
	}
	return rep.StatusCode
}

func TestAuthRequis_NAccepteQueHS256(t *testing.T) {
	if code := statutAvecJeton(t, jwt.SigningMethodHS256); code != fiber.StatusOK {
		t.Fatalf("un jeton HS256 valide doit passer, reçu %d", code)
	}
	// Même secret, autre algorithme : la plateforme n'en émet jamais, elle ne
	// doit donc jamais en accepter.
	if code := statutAvecJeton(t, jwt.SigningMethodHS384); code != fiber.StatusUnauthorized {
		t.Errorf("un jeton HS384 doit être refusé, reçu %d", code)
	}
}
