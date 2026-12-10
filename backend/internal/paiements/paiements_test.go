package paiements

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
	"testing"
)

func signature(secret, message string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(message))
	return hex.EncodeToString(mac.Sum(nil))
}

func TestSignatureHMACValide(t *testing.T) {
	bonne := signature("secret", "corps")
	cas := []struct {
		nom    string
		secret string
		sig    string
		valide bool
	}{
		{"juste", "secret", bonne, true},
		{"majuscules acceptées", "secret", strings.ToUpper(bonne), true},
		{"mauvais secret", "autre", bonne, false},
		{"corps différent", "secret", signature("secret", "corps modifié"), false},
		{"vide", "secret", "", false},
		{"pas de l'hexadécimal", "secret", "zz" + bonne[2:], false},
		{"tronquée", "secret", bonne[:32], false},
		// Un secret vide rendrait la signature calculable par n'importe qui.
		{"secret vide", "", signature("", "corps"), false},
	}
	for _, c := range cas {
		if got := SignatureHMACValide([]byte(c.secret), []byte("corps"), c.sig); got != c.valide {
			t.Errorf("%s : %v, attendu %v", c.nom, got, c.valide)
		}
	}
}

// Le format doit satisfaire la contrainte CHECK de la migration 0018.
func TestNouvelleReference(t *testing.T) {
	format := regexp.MustCompile(`^[A-Z0-9]{8,40}$`)
	vues := map[string]bool{}
	for i := 0; i < 1000; i++ {
		r, err := NouvelleReference()
		if err != nil {
			t.Fatal(err)
		}
		if !format.MatchString(r) || !strings.HasPrefix(r, "FYP") {
			t.Fatalf("référence %q hors format", r)
		}
		if vues[r] {
			t.Fatalf("référence %q tirée deux fois", r)
		}
		vues[r] = true
	}
}

func TestNonConfigureRefuseTout(t *testing.T) {
	var a Agregateur = NonConfigure{}
	if EstConfigure(a) || EstConfigure(nil) {
		t.Fatal("NonConfigure et nil ne sont pas des agrégateurs configurés")
	}
	if _, err := a.Initier(nil, Demande{}); err != ErrNonConfigure {
		t.Fatalf("Initier : %v", err)
	}
	if _, err := a.Consulter(nil, "X"); err != ErrNonConfigure {
		t.Fatalf("Consulter : %v", err)
	}
}
