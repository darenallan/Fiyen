package util

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func configurerPourTest(t *testing.T, octet byte) {
	t.Helper()
	if err := ConfigurerTelephone(bytes.Repeat([]byte{octet}, 32)); err != nil {
		t.Fatalf("configuration: %v", err)
	}
}

func TestNormaliserTelephone_UneSeuleEcritureParNumero(t *testing.T) {
	// Toutes ces saisies désignent le même téléphone : elles doivent produire
	// le même compte, pas trois.
	saisies := []string{
		"+22670001000", "70001000", "70 00 10 00", "70.00.10.00", "70-00-10-00",
		"0022670001000", "22670001000", "+226 70 00 10 00", " +226 (70) 00 10 00 ",
	}
	for _, s := range saisies {
		got, err := NormaliserTelephone(s)
		if err != nil || got != "+22670001000" {
			t.Errorf("NormaliserTelephone(%q) = %q, %v ; attendu +22670001000", s, got, err)
		}
	}
}

func TestNormaliserTelephone_RefuseLesSaisiesInvalides(t *testing.T) {
	for _, s := range []string{"", "abc", "7000100", "700010001", "+2267000100", "+226700010001", "70+001000", "+33"} {
		if got, err := NormaliserTelephone(s); err == nil {
			t.Errorf("NormaliserTelephone(%q) = %q, une erreur était attendue", s, got)
		}
	}
}

func TestNormaliserTelephone_AccepteUnNumeroEtranger(t *testing.T) {
	// Un collaborateur ivoirien ou un expatrié : le numéro reste international,
	// sans contrainte de longueur burkinabè.
	if got, err := NormaliserTelephone("+225 07 07 07 07 07"); err != nil || got != "+2250707070707" {
		t.Errorf("numéro ivoirien : %q, %v", got, err)
	}
}

func TestHashTelephone_DependDuSecret(t *testing.T) {
	configurerPourTest(t, 1)
	a := HashTelephone("+22670001000")
	if !strings.HasPrefix(a, PrefixeHash) {
		t.Fatalf("hash sans préfixe de version : %q", a)
	}
	if a != HashTelephone("+22670001000") {
		t.Error("le hash doit être déterministe, sinon on ne retrouve plus un compte")
	}

	// La faille corrigée : un SHA-256 nu se renverse en parcourant les 10⁸
	// numéros. Le hash ne doit pas en être un.
	nu := sha256.Sum256([]byte("+22670001000"))
	if strings.TrimPrefix(a, PrefixeHash) == hex.EncodeToString(nu[:]) {
		t.Error("le hash est un SHA-256 sans secret : il se renverse par force brute")
	}

	configurerPourTest(t, 2)
	if HashTelephone("+22670001000") == a {
		t.Error("un autre secret doit donner un autre hash")
	}
}

func TestChiffrerTelephone_AllerRetour(t *testing.T) {
	configurerPourTest(t, 3)
	c1, err := ChiffrerTelephone("+22670001000")
	if err != nil {
		t.Fatalf("chiffrement: %v", err)
	}
	if bytes.Contains(c1, []byte("70001000")) {
		t.Fatal("le numéro apparaît en clair dans le chiffré")
	}
	c2, _ := ChiffrerTelephone("+22670001000")
	if bytes.Equal(c1, c2) {
		t.Error("deux chiffrements identiques : le nonce n'est pas aléatoire")
	}
	clair, err := DechiffrerTelephone(c1)
	if err != nil || clair != "+22670001000" {
		t.Errorf("déchiffrement = %q, %v", clair, err)
	}
}

func TestDechiffrerTelephone_RefuseUnChiffreAltere(t *testing.T) {
	configurerPourTest(t, 4)
	c, _ := ChiffrerTelephone("+22670001000")
	c[len(c)-1] ^= 0xff
	if _, err := DechiffrerTelephone(c); err == nil {
		t.Error("un chiffré altéré doit être refusé")
	}
	if _, err := DechiffrerTelephone([]byte{9, 9}); err == nil {
		t.Error("un blob trop court doit être refusé")
	}
}

func TestDechiffrerTelephone_UnAutreSecretNeDechiffrePas(t *testing.T) {
	configurerPourTest(t, 5)
	c, _ := ChiffrerTelephone("+22670001000")
	configurerPourTest(t, 6)
	if _, err := DechiffrerTelephone(c); err == nil {
		t.Error("un autre secret ne doit pas déchiffrer le numéro")
	}
}

func TestHashsHerites_RetrouveLAncienCalcul(t *testing.T) {
	// L'ancien code hachait la saisie brute : c'est ce hash qui est en base
	// pour les comptes créés avant la migration.
	ancien := sha256.Sum256([]byte("+22670001000"))
	attendu := hex.EncodeToString(ancien[:])
	trouve := false
	for _, h := range HashsHerites("+22670001000", "+22670001000") {
		if h == attendu {
			trouve = true
		}
	}
	if !trouve {
		t.Error("le hash hérité d'une saisie +226 doit être proposé")
	}
}

func TestConfigurerTelephone_RefuseUnSecretCourt(t *testing.T) {
	if err := ConfigurerTelephone([]byte("court")); err == nil {
		t.Error("un secret de moins de 32 octets doit être refusé")
	}
	if err := ConfigurerTelephoneHex("pas-de-l-hexa"); err == nil {
		t.Error("un secret non hexadécimal doit être refusé")
	}
}
