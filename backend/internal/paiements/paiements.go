// Package paiements porte le paiement mobile money d'une course.
//
// Il ne connaît aucun agrégateur en particulier : chacun (CinetPay, LigdiCash,
// PayDunya…) s'y branche en implémentant Agregateur. Le choix commercial n'est
// pas fait, et le format exact des notifications de chacun se lit dans sa
// documentation de marchand — il ne s'écrit pas de mémoire.
//
// Règle centrale : **une notification n'est jamais une preuve de paiement.**
// Elle déclenche une consultation de l'agrégateur, faite avec nos propres
// identifiants ; seule la réponse à cette consultation change l'état d'un
// paiement. Ainsi, une notification forgée ne peut rien marquer « réglé », et
// une notification perdue est rattrapée par le rapprochement périodique.
package paiements

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
)

// Statut d'un paiement — miroir de la contrainte CHECK de la migration 0018.
type Statut string

const (
	EnAttente Statut = "en_attente"
	Reussi    Statut = "reussi"
	Echoue    Statut = "echoue"
	Expire    Statut = "expire"
	Anomalie  Statut = "anomalie"
)

// Demande est ce qu'on transmet à l'agrégateur pour ouvrir une page de
// paiement.
type Demande struct {
	Reference   string
	Montant     int
	Devise      string
	Description string
	// URLNotification : où l'agrégateur nous prévient (route publique).
	URLNotification string
	// URLRetour : où revient le payeur une fois la page fermée.
	URLRetour string
}

// Initiation est la réponse de l'agrégateur à une Demande.
type Initiation struct {
	URLPaiement string
}

// Etat est ce que l'agrégateur dit d'une transaction quand on le consulte.
// C'est la seule source qui fasse foi.
type Etat struct {
	Statut             Statut // EnAttente, Reussi ou Echoue — jamais Expire ni Anomalie
	Montant            int
	Devise             string
	Operateur          string
	ReferenceOperateur string
	Motif              string
}

// Agregateur est le contrat qu'un fournisseur de paiement doit remplir.
type Agregateur interface {
	// Nom est recopié sur chaque paiement : il dit, des mois plus tard, à qui
	// demander des comptes.
	Nom() string
	Initier(ctx context.Context, d Demande) (Initiation, error)
	// ReferenceNotifiee authentifie une notification et en extrait notre
	// référence. Elle ne dit **rien** de l'issue : c'est Consulter qui la donne.
	// Les en-têtes sont passés avec des noms en minuscules.
	ReferenceNotifiee(entetes map[string]string, corps []byte) (string, error)
	Consulter(ctx context.Context, reference string) (Etat, error)
}

// ErrNonConfigure : aucun agrégateur n'est branché. L'API le dit au lieu de
// simuler un paiement — un faux « payé » ferait livrer des courses que
// personne n'a réglées, comme un faux numéro PSTN ferait croire à un canal de
// secours.
var ErrNonConfigure = errors.New("aucun agrégateur de paiement n'est configuré")

// ErrSignature : la notification n'a pas pu être authentifiée.
var ErrSignature = errors.New("notification de paiement non authentifiée")

// NonConfigure est l'agrégateur par défaut : il refuse tout, explicitement.
type NonConfigure struct{}

func (NonConfigure) Nom() string { return "aucun" }

func (NonConfigure) Initier(context.Context, Demande) (Initiation, error) {
	return Initiation{}, ErrNonConfigure
}

func (NonConfigure) ReferenceNotifiee(map[string]string, []byte) (string, error) {
	return "", ErrNonConfigure
}

func (NonConfigure) Consulter(context.Context, string) (Etat, error) {
	return Etat{}, ErrNonConfigure
}

// EstConfigure dit si un vrai agrégateur est branché.
func EstConfigure(a Agregateur) bool {
	if a == nil {
		return false
	}
	_, nonConfigure := a.(NonConfigure)
	return !nonConfigure
}

// SignatureHMACValide compare, en temps constant, une signature hexadécimale
// reçue au HMAC-SHA256 du message. C'est le schéma le plus répandu chez les
// agrégateurs ouest-africains ; chacun décide **quoi** signer, ce que
// l'implémentation concernée assemble avant d'appeler cette fonction.
//
// La casse de l'hexadécimal est ignorée : certains l'émettent en majuscules.
// Une signature vide ou mal formée est refusée, jamais comparée.
func SignatureHMACValide(secret, message []byte, signatureHex string) bool {
	if len(secret) == 0 {
		return false
	}
	recue, err := hex.DecodeString(strings.TrimSpace(signatureHex))
	if err != nil || len(recue) != sha256.Size {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(message)
	return hmac.Equal(recue, mac.Sum(nil))
}

// NouvelleReference tire une référence de transaction : « FYP » puis 20
// caractères hexadécimaux en majuscules (80 bits d'aléa).
//
// Aléatoire et non dérivée du numéro de course : la référence circule chez
// l'agrégateur et sur les relevés, et un numéro séquentiel y laisserait lire
// le volume d'affaires de la compagnie.
func NouvelleReference() (string, error) {
	b := make([]byte, 10)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "FYP" + strings.ToUpper(hex.EncodeToString(b)), nil
}
