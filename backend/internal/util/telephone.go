package util

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
)

// Le numéro de téléphone est la seule donnée qui permet de joindre quelqu'un
// hors de la plateforme : la garantie de masquage repose sur lui. Ce fichier
// porte les trois opérations qui le touchent, et elles seules :
//
//   - NormaliserTelephone : une seule écriture par numéro (+226XXXXXXXX), sans
//     quoi « 70 00 10 00 » et « +22670001000 » seraient deux comptes.
//   - HashTelephone : la clé de recherche. HMAC avec un secret serveur — un
//     SHA-256 nu se renverse en secondes, l'espace des numéros burkinabè ne
//     comptant que 10⁸ valeurs.
//   - ChiffrerTelephone : le numéro récupérable, pour que la plateforme
//     puisse appeler ou écrire au destinataire. Il n'est jamais renvoyé par
//     l'API : seul le futur relais d'appel/SMS le déchiffrera.
//
// Les deux clés dérivent d'un seul secret (CLE_TELEPHONE). Elles sont
// distinctes : connaître la clé de hachage ne donne pas celle de chiffrement.

// PrefixeHash marque un hash calculé avec la clé serveur. Les anciens hashes
// (SHA-256 nu, sans préfixe) restent lisibles le temps de la migration — voir
// HashsHerites et cmd/rehash.
const PrefixeHash = "v2:"

// IndicatifBurkina est ajouté aux numéros locaux à 8 chiffres.
const IndicatifBurkina = "+226"

var ErrTelephoneInvalide = errors.New("numéro de téléphone invalide")

// ErrCleTelephoneAbsente : le service a démarré sans CLE_TELEPHONE. On
// échoue bruyamment plutôt que de retomber sur un hash sans secret, qui
// rétablirait en silence la faille que ce fichier corrige.
var ErrCleTelephoneAbsente = errors.New("CLE_TELEPHONE non configurée")

var (
	verrouCles  sync.RWMutex
	cleHash     []byte
	aeadNumeros cipher.AEAD
)

// ConfigurerTelephone installe le secret maître (32 octets au moins). Appelée
// une fois au démarrage, avant de servir la moindre requête.
func ConfigurerTelephone(maitre []byte) error {
	if len(maitre) < 32 {
		return fmt.Errorf("CLE_TELEPHONE trop courte (%d octets, 32 minimum)", len(maitre))
	}
	hachage := deriver(maitre, "fiyen/telephone/hash/v2")
	chiffrement := deriver(maitre, "fiyen/telephone/chiffrement/v1")

	bloc, err := aes.NewCipher(chiffrement)
	if err != nil {
		return err
	}
	aead, err := cipher.NewGCM(bloc)
	if err != nil {
		return err
	}

	verrouCles.Lock()
	defer verrouCles.Unlock()
	cleHash, aeadNumeros = hachage, aead
	return nil
}

// ConfigurerTelephoneHex lit le secret tel qu'il est écrit dans
// l'environnement : 64 caractères hexadécimaux (openssl rand -hex 32).
func ConfigurerTelephoneHex(maitreHex string) error {
	maitre, err := hex.DecodeString(strings.TrimSpace(maitreHex))
	if err != nil {
		return fmt.Errorf("CLE_TELEPHONE doit être en hexadécimal (openssl rand -hex 32) : %w", err)
	}
	return ConfigurerTelephone(maitre)
}

func deriver(maitre []byte, usage string) []byte {
	m := hmac.New(sha256.New, maitre)
	m.Write([]byte(usage))
	return m.Sum(nil)
}

// NormaliserTelephone ramène un numéro saisi à la forme +<indicatif><numéro>.
//
// Accepte espaces, points, tirets et parenthèses ; « 00226 » et « 226 »
// deviennent « +226 » ; un numéro local de 8 chiffres reçoit +226. Un numéro
// burkinabè doit compter exactement 8 chiffres après l'indicatif.
func NormaliserTelephone(brut string) (string, error) {
	var b strings.Builder
	for i, r := range strings.TrimSpace(brut) {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '+' && i == 0:
			b.WriteRune(r)
		case r == ' ' || r == '.' || r == '-' || r == '(' || r == ')' || r == ' ':
			// séparateurs de saisie
		default:
			return "", ErrTelephoneInvalide
		}
	}
	s := b.String()

	switch {
	case strings.HasPrefix(s, "00"):
		s = "+" + s[2:]
	case strings.HasPrefix(s, "+"):
	case len(s) == 8:
		s = IndicatifBurkina + s
	case len(s) == 11 && strings.HasPrefix(s, "226"):
		s = "+" + s
	default:
		return "", ErrTelephoneInvalide
	}

	chiffres := s[1:]
	if len(chiffres) < 8 || len(chiffres) > 15 || strings.ContainsRune(chiffres, '+') {
		return "", ErrTelephoneInvalide
	}
	if strings.HasPrefix(s, IndicatifBurkina) && len(s) != len(IndicatifBurkina)+8 {
		return "", ErrTelephoneInvalide
	}
	return s, nil
}

// HashTelephone produit la clé de recherche d'un numéro **déjà normalisé**.
// Déterministe (on doit retrouver un compte par son numéro), mais avec un
// secret : sans CLE_TELEPHONE, une fuite de la base ne révèle aucun numéro.
func HashTelephone(normalise string) string {
	verrouCles.RLock()
	cle := cleHash
	verrouCles.RUnlock()
	if cle == nil {
		panic(ErrCleTelephoneAbsente)
	}
	m := hmac.New(sha256.New, cle)
	m.Write([]byte(normalise))
	return PrefixeHash + hex.EncodeToString(m.Sum(nil))
}

// PreparerTelephone normalise puis hache : la forme qu'utilisent les handlers.
func PreparerTelephone(brut string) (normalise, hash string, err error) {
	normalise, err = NormaliserTelephone(brut)
	if err != nil {
		return "", "", err
	}
	return normalise, HashTelephone(normalise), nil
}

// HashsHerites rend les hashes qu'aurait produits l'ancien calcul (SHA-256 nu
// de la saisie brute) pour ce numéro. Sert seulement à retrouver un compte
// créé avant la migration, le temps que cmd/rehash ait tout converti.
//
// À retirer, comme le claim `client_id`, quand plus aucune ligne n'a de hash
// sans préfixe.
func HashsHerites(brut, normalise string) []string {
	vus := map[string]bool{}
	var hashes []string
	for _, forme := range []string{strings.TrimSpace(brut), normalise, strings.TrimPrefix(normalise, IndicatifBurkina)} {
		if forme == "" {
			continue
		}
		somme := sha256.Sum256([]byte(forme))
		h := hex.EncodeToString(somme[:])
		if !vus[h] {
			vus[h] = true
			hashes = append(hashes, h)
		}
	}
	return hashes
}

// versionChiffrement précède chaque numéro chiffré, pour pouvoir changer de
// clé un jour sans deviner avec laquelle une ligne a été écrite.
const versionChiffrement byte = 1

// donneesAssociees lient le chiffré à son usage : un blob copié dans une
// autre colonne chiffrée avec la même clé ne se déchiffrerait pas.
var donneesAssociees = []byte("fiyen/telephone")

// ChiffrerTelephone chiffre un numéro normalisé (AES-256-GCM, nonce aléatoire).
// Deux chiffrements du même numéro diffèrent : le chiffré ne peut pas servir
// de clé de recherche — c'est le rôle du hash.
func ChiffrerTelephone(normalise string) ([]byte, error) {
	verrouCles.RLock()
	aead := aeadNumeros
	verrouCles.RUnlock()
	if aead == nil {
		return nil, ErrCleTelephoneAbsente
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	sortie := append([]byte{versionChiffrement}, nonce...)
	return aead.Seal(sortie, nonce, []byte(normalise), donneesAssociees), nil
}

// DechiffrerTelephone rend le numéro en clair. Ne doit jamais alimenter une
// réponse d'API : seul un relais d'appel ou de SMS côté serveur l'utilise.
func DechiffrerTelephone(chiffre []byte) (string, error) {
	verrouCles.RLock()
	aead := aeadNumeros
	verrouCles.RUnlock()
	if aead == nil {
		return "", ErrCleTelephoneAbsente
	}
	if len(chiffre) < 1+aead.NonceSize() || chiffre[0] != versionChiffrement {
		return "", errors.New("numéro chiffré illisible")
	}
	nonce := chiffre[1 : 1+aead.NonceSize()]
	clair, err := aead.Open(nil, nonce, chiffre[1+aead.NonceSize():], donneesAssociees)
	if err != nil {
		return "", errors.New("numéro chiffré illisible")
	}
	return string(clair), nil
}
