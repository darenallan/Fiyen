package middleware

import (
	"io"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

// cleVue rend la clé de rate limiting calculée pour une requête portant cet
// en-tête X-Forwarded-For.
func cleVue(t *testing.T, confianceProxy bool, xff string) string {
	t.Helper()
	app := fiber.New()
	app.Get("/", func(c *fiber.Ctx) error {
		return c.SendString(CleClient(confianceProxy)(c))
	})
	req := httptest.NewRequest("GET", "/", nil)
	if xff != "" {
		req.Header.Set(fiber.HeaderXForwardedFor, xff)
	}
	rep, err := app.Test(req)
	if err != nil {
		t.Fatalf("requête: %v", err)
	}
	corps, _ := io.ReadAll(rep.Body)
	return string(corps)
}

func TestCleClient_DerriereLeProxyChaqueClientASonCompteur(t *testing.T) {
	// Sans lecture de l'en-tête, tous les clients derrière Render partageraient
	// l'adresse du proxy — donc un seul compteur pour toute la plateforme.
	a := cleVue(t, true, "41.138.0.10")
	b := cleVue(t, true, "41.138.0.11")
	if a == b {
		t.Fatalf("deux clients distincts partagent la clé %q", a)
	}
	if a != "41.138.0.10" {
		t.Errorf("clé = %q, attendu l'adresse transmise par le proxy", a)
	}
}

func TestCleClient_IgnoreLesAdressesInventeesParLeClient(t *testing.T) {
	// Le client peut écrire ce qu'il veut à gauche ; le proxy ajoute la vraie
	// adresse à droite. Prendre la gauche permettrait de changer de compteur à
	// chaque requête, donc de contourner la limite.
	if got := cleVue(t, true, "1.2.3.4, 41.138.0.10"); got != "41.138.0.10" {
		t.Errorf("clé = %q, attendu l'entrée ajoutée par le proxy (la plus à droite)", got)
	}
	if got := cleVue(t, true, "5.6.7.8, 41.138.0.10"); got != "41.138.0.10" {
		t.Errorf("une autre adresse inventée a changé la clé : %q", got)
	}
}

func TestCleClient_SansProxyDeConfianceLEnteteNeComptePas(t *testing.T) {
	// Exposée directement, l'API ne doit pas croire un en-tête que personne
	// n'a réécrit.
	sans := cleVue(t, false, "")
	avec := cleVue(t, false, "41.138.0.10")
	if sans != avec {
		t.Errorf("l'en-tête a été pris en compte sans proxy de confiance : %q vs %q", sans, avec)
	}
}

func TestCleClient_EnteteIllisibleRetombeSurLAdresseDeConnexion(t *testing.T) {
	if got, attendu := cleVue(t, true, "n'importe quoi"), cleVue(t, false, ""); got != attendu {
		t.Errorf("clé = %q, attendu l'adresse de connexion %q", got, attendu)
	}
}
