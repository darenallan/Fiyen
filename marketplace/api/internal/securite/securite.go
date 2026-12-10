// Package securite regroupe ce qui touche aux données sensibles : numéros
// de téléphone (normalisés, hachés, chiffrés) et jetons aléatoires.
//
// Reprend les choix de la livraison (backend/internal/util/telephone.go) sans en importer
// le code : Toolé est un module séparé, et un couplage de build entre les
// deux dépôts ferait d'une évolution de la livraison une panne de Toolé.
package securite

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
)

var ErrTelephone = errors.New("numéro de téléphone invalide (8 chiffres au Burkina Faso)")

// NormaliserTelephone ramène « 70 00 10 00 », « 0022670001000 » et
// « +22670001000 » à la même forme +226XXXXXXXX. Sans cela, un même
// acheteur aurait autant d'empreintes que de façons d'écrire son numéro.
func NormaliserTelephone(brut string) (string, error) {
	var b strings.Builder
	for _, r := range brut {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	ch := b.String()
	switch {
	case strings.HasPrefix(ch, "00226"):
		ch = ch[5:]
	case strings.HasPrefix(ch, "226") && len(ch) == 11:
		ch = ch[3:]
	}
	if len(ch) != 8 {
		return "", ErrTelephone
	}
	// Les numéros burkinabè commencent par 0, 2, 5, 6 ou 7.
	if !strings.ContainsRune("02567", rune(ch[0])) {
		return "", ErrTelephone
	}
	return "+226" + ch, nil
}

// Coffre porte les deux clés dérivées de la clé maîtresse : l'une pour
// l'empreinte (HMAC), l'autre pour le chiffrement. Une seule clé pour les
// deux usages lierait leur sécurité.
type Coffre struct {
	cleHMAC []byte
	aead    cipher.AEAD
}

func NouveauCoffre(cleHex string) (*Coffre, error) {
	maitre, err := hex.DecodeString(cleHex)
	if err != nil || len(maitre) != 32 {
		return nil, errors.New("CLE_TELEPHONE doit faire 64 caractères hexadécimaux")
	}
	deriver := func(etiquette string) []byte {
		m := hmac.New(sha256.New, maitre)
		m.Write([]byte(etiquette))
		return m.Sum(nil)
	}
	bloc, err := aes.NewCipher(deriver("toole/chiffrement"))
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(bloc)
	if err != nil {
		return nil, err
	}
	return &Coffre{cleHMAC: deriver("toole/empreinte"), aead: aead}, nil
}

// Empreinte : HMAC et non SHA-256 nu, qui se renverserait en quelques
// secondes sur les 10⁸ numéros possibles.
func (c *Coffre) Empreinte(tel string) string {
	m := hmac.New(sha256.New, c.cleHMAC)
	m.Write([]byte(tel))
	return "v1:" + hex.EncodeToString(m.Sum(nil))
}

func (c *Coffre) Chiffrer(clair string) ([]byte, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return c.aead.Seal(nonce, nonce, []byte(clair), nil), nil
}

func (c *Coffre) Dechiffrer(donnees []byte) (string, error) {
	n := c.aead.NonceSize()
	if len(donnees) < n {
		return "", errors.New("chiffré tronqué")
	}
	clair, err := c.aead.Open(nil, donnees[:n], donnees[n:], nil)
	if err != nil {
		return "", err
	}
	return string(clair), nil
}

// JetonAleatoire rend n octets aléatoires en base64url (sans remplissage).
func JetonAleatoire(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// HashJeton : ce qui est stocké d'un jeton de session. Une fuite de la table
// ne donne alors aucune session utilisable.
func HashJeton(jeton string) string {
	s := sha256.Sum256([]byte(jeton))
	return hex.EncodeToString(s[:])
}
