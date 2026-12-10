package commandes

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

func catalogue() (uuid.UUID, map[uuid.UUID]ArticleTarif, uuid.UUID, uuid.UUID) {
	b := uuid.New()
	a1, a2 := uuid.New(), uuid.New()
	return b, map[uuid.UUID]ArticleTarif{
		a1: {ID: a1, BoutiqueID: b, Nom: "Pagne wax", Prix: 7500, Disponible: true, BoutiqueActive: true},
		a2: {ID: a2, BoutiqueID: b, Nom: "Savon karité", Prix: 500, Disponible: true, BoutiqueActive: true},
	}, a1, a2
}

func TestCalculer_TotalEgalArticlesPlusLivraison(t *testing.T) {
	b, arts, a1, a2 := catalogue()
	tot, err := Calculer([]LignePanier{{a1, 2}, {a2, 3}}, arts, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if tot.SousTotal != 16500 || tot.FraisLivraison != 1000 || tot.Total != 17500 {
		t.Fatalf("totaux inattendus : %+v", tot)
	}
	if tot.BoutiqueID != b || len(tot.Lignes) != 2 || tot.Lignes[0].Montant != 15000 {
		t.Fatalf("lignes inattendues : %+v", tot.Lignes)
	}
}

// Le prix vient toujours de la base : la structure envoyée par l'acheteur
// n'a même pas de champ pour en porter un. Ce test fige ce contrat.
func TestCalculer_LePrixEnBaseFaitFoi(t *testing.T) {
	_, arts, a1, _ := catalogue()
	arts[a1] = ArticleTarif{ID: a1, BoutiqueID: arts[a1].BoutiqueID, Nom: "Pagne wax",
		Prix: 9000, Disponible: true, BoutiqueActive: true}
	tot, err := Calculer([]LignePanier{{a1, 1}}, arts, 0)
	if err != nil || tot.Total != 9000 {
		t.Fatalf("le prix en base doit faire foi : %+v %v", tot, err)
	}
}

func TestCalculer_DoublonsFusionnesEtPlafonnes(t *testing.T) {
	_, arts, a1, _ := catalogue()
	tot, err := Calculer([]LignePanier{{a1, 1}, {a1, 2}}, arts, 0)
	if err != nil || len(tot.Lignes) != 1 || tot.Lignes[0].Quantite != 3 {
		t.Fatalf("doublons non fusionnés : %+v %v", tot, err)
	}
	// 60 + 60 : chaque ligne passe, leur somme non.
	if _, err := Calculer([]LignePanier{{a1, 60}, {a1, 60}}, arts, 0); err == nil {
		t.Fatal("deux lignes du même article contournent le plafond de quantité")
	}
}

func TestCalculer_Refus(t *testing.T) {
	b, arts, a1, a2 := catalogue()
	autre := uuid.New()
	arts[autre] = ArticleTarif{ID: autre, BoutiqueID: uuid.New(), Nom: "Ailleurs", Prix: 100,
		Disponible: true, BoutiqueActive: true}
	indispo := uuid.New()
	arts[indispo] = ArticleTarif{ID: indispo, BoutiqueID: b, Nom: "Rupture", Prix: 100, BoutiqueActive: true}
	fermee := uuid.New()
	arts[fermee] = ArticleTarif{ID: fermee, BoutiqueID: b, Nom: "Fermée", Prix: 100, Disponible: true}

	cas := map[string][]LignePanier{
		"panier vide":          {},
		"quantité nulle":       {{a1, 0}},
		"quantité négative":    {{a1, -3}},
		"article inconnu":      {{uuid.New(), 1}},
		"deux boutiques":       {{a1, 1}, {autre, 1}},
		"article indisponible": {{a2, 1}, {indispo, 1}},
		"boutique inactive":    {{fermee, 1}},
		"quantité excessive":   {{a1, 100}},
	}
	for nom, panier := range cas {
		_, err := Calculer(panier, arts, 500)
		var ep *ErreurPanier
		if !errors.As(err, &ep) {
			t.Errorf("%s : refus attendu, obtenu %v", nom, err)
		}
	}
}

func TestCalculer_FraisNegatifsRefuses(t *testing.T) {
	_, arts, a1, _ := catalogue()
	if _, err := Calculer([]LignePanier{{a1, 1}}, arts, -500); !errors.Is(err, ErrFraisInvalides) {
		t.Fatalf("des frais négatifs feraient baisser le total : %v", err)
	}
}

func TestCalculer_PlafondDeMontant(t *testing.T) {
	b := uuid.New()
	a := uuid.New()
	arts := map[uuid.UUID]ArticleTarif{a: {ID: a, BoutiqueID: b, Nom: "Moto", Prix: 9_000_000,
		Disponible: true, BoutiqueActive: true}}
	if _, err := Calculer([]LignePanier{{a, 6}}, arts, 0); err == nil {
		t.Fatal("54 M FCFA passés sans refus")
	}
}
