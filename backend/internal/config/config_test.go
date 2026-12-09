package config

import (
	"strings"
	"testing"
)

func TestValiderSecretJWT(t *testing.T) {
	cas := []struct {
		nom    string
		secret string
		valide bool
	}{
		// Publique dans .env.example : la garder revient à publier la clé.
		{"valeur d'exemple", secretExemple, false},
		{"trop court", "court", false},
		{"juste en dessous", strings.Repeat("a", longueurMinSecret-1), false},
		{"longueur minimale", strings.Repeat("a", longueurMinSecret), true},
		{"openssl rand -hex 32", strings.Repeat("0f", 32), true},
	}
	for _, c := range cas {
		err := ValiderSecretJWT(c.secret)
		if c.valide && err != nil {
			t.Errorf("%s : refusé à tort (%v)", c.nom, err)
		}
		if !c.valide && err == nil {
			t.Errorf("%s : accepté alors qu'il devait être refusé", c.nom)
		}
	}
}
