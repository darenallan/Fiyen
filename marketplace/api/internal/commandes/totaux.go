// Package commandes porte les règles métier d'une commande Toolé.
//
// Le calcul du total est une fonction pure, séparée de la base et du HTTP :
// c'est la règle la plus sensible du produit (un prix lu chez le client
// permettrait d'acheter à 1 FCFA), et une fonction pure se teste sans rien
// démarrer.
package commandes

import (
	"errors"
	"fmt"

	"github.com/google/uuid"
)

const (
	LignesMax   = 30
	QuantiteMax = 99
	// Plafond de garde : une commande au-delà relève d'un appel, pas d'un panier.
	TotalMax = 50_000_000
)

// LignePanier : ce que l'acheteur envoie. **Aucun prix** : il serait ignoré.
type LignePanier struct {
	ArticleID uuid.UUID `json:"article_id"`
	Quantite  int       `json:"quantite"`
}

// ArticleTarif : l'état de l'article lu en base au moment de la commande.
type ArticleTarif struct {
	ID             uuid.UUID
	BoutiqueID     uuid.UUID
	Nom            string
	Prix           int
	Disponible     bool
	BoutiqueActive bool
}

type LigneCalculee struct {
	ArticleID    uuid.UUID `json:"article_id"`
	Nom          string    `json:"nom"`
	PrixUnitaire int       `json:"prix_unitaire"`
	Quantite     int       `json:"quantite"`
	Montant      int       `json:"montant"`
}

type Totaux struct {
	BoutiqueID     uuid.UUID       `json:"boutique_id"`
	Lignes         []LigneCalculee `json:"lignes"`
	SousTotal      int             `json:"sous_total"`
	FraisLivraison int             `json:"frais_livraison"`
	Total          int             `json:"total"`
}

// ErreurPanier est montrée telle quelle à l'acheteur : elle doit lui dire
// quoi corriger.
type ErreurPanier struct{ Message string }

func (e *ErreurPanier) Error() string { return e.Message }

func refus(format string, a ...any) error { return &ErreurPanier{fmt.Sprintf(format, a...)} }

var ErrFraisInvalides = errors.New("frais de livraison invalides")

// Calculer rend les totaux d'un panier à partir des **prix en base** et des
// frais rendus par la livraison. Un panier = une boutique : la course part
// d'un seul point de retrait.
func Calculer(panier []LignePanier, articles map[uuid.UUID]ArticleTarif, frais int) (Totaux, error) {
	if frais < 0 || frais > TotalMax {
		return Totaux{}, ErrFraisInvalides
	}
	if len(panier) == 0 {
		return Totaux{}, refus("le panier est vide")
	}

	// Fusionne les doublons en gardant l'ordre : deux lignes du même article
	// contourneraient sinon le plafond de quantité.
	ordre := make([]uuid.UUID, 0, len(panier))
	quantites := make(map[uuid.UUID]int, len(panier))
	for _, l := range panier {
		if l.Quantite < 1 || l.Quantite > QuantiteMax {
			return Totaux{}, refus("quantité invalide")
		}
		if _, vu := quantites[l.ArticleID]; !vu {
			ordre = append(ordre, l.ArticleID)
		}
		quantites[l.ArticleID] += l.Quantite
	}
	if len(ordre) > LignesMax {
		return Totaux{}, refus("%d articles différents au plus", LignesMax)
	}

	var t Totaux
	var sousTotal int64
	for i, id := range ordre {
		a, ok := articles[id]
		if !ok {
			return Totaux{}, refus("un article du panier n'existe plus")
		}
		if i == 0 {
			t.BoutiqueID = a.BoutiqueID
		} else if a.BoutiqueID != t.BoutiqueID {
			return Totaux{}, refus("un panier ne peut contenir les articles que d'une seule boutique")
		}
		if !a.BoutiqueActive {
			return Totaux{}, refus("cette boutique ne prend pas de commande pour le moment")
		}
		if !a.Disponible {
			return Totaux{}, refus("« %s » n'est plus disponible", a.Nom)
		}
		if a.Prix <= 0 {
			return Totaux{}, refus("« %s » n'a pas de prix", a.Nom)
		}
		q := quantites[id]
		if q > QuantiteMax {
			return Totaux{}, refus("%d exemplaires au plus de « %s »", QuantiteMax, a.Nom)
		}
		montant := int64(a.Prix) * int64(q)
		sousTotal += montant
		if sousTotal > TotalMax {
			return Totaux{}, refus("montant trop élevé pour une commande en ligne")
		}
		t.Lignes = append(t.Lignes, LigneCalculee{
			ArticleID: id, Nom: a.Nom, PrixUnitaire: a.Prix, Quantite: q, Montant: int(montant),
		})
	}
	t.SousTotal = int(sousTotal)
	t.FraisLivraison = frais
	t.Total = t.SousTotal + frais
	if t.Total > TotalMax {
		return Totaux{}, refus("montant trop élevé pour une commande en ligne")
	}
	return t, nil
}
