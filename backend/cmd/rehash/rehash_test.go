package main

import (
	"crypto/sha256"
	"testing"
)

func TestRetrouver_ToutesLesFormesDeSaisieHeritees(t *testing.T) {
	// L'ancien code hachait la saisie brute : selon l'écran, le même numéro a
	// pu être haché sous l'une de ces quatre formes. Toutes doivent ramener au
	// numéro normalisé.
	formes := []string{"+22600004242", "00004242", "22600004242", "0022600004242"}
	cibles := map[[32]byte]struct{}{}
	for _, f := range formes {
		cibles[sha256.Sum256([]byte(f))] = struct{}{}
	}
	// Une cible hors de l'espace parcouru ne doit pas être inventée.
	etranger := sha256.Sum256([]byte("+33612345678"))
	cibles[etranger] = struct{}{}

	retrouves := Retrouver(cibles, 0, 10_000, 3)

	for _, f := range formes {
		h := sha256.Sum256([]byte(f))
		if got := retrouves[h]; got != "+22600004242" {
			t.Errorf("forme %q : retrouvé %q, attendu +22600004242", f, got)
		}
	}
	if _, ok := retrouves[etranger]; ok {
		t.Error("un numéro hors de l'espace parcouru a été « retrouvé »")
	}
}

func TestRetrouver_DecoupageSansTrou(t *testing.T) {
	// Les bornes des tranches : le premier et le dernier numéro de l'intervalle
	// doivent être visités, quel que soit le nombre de travailleurs.
	premier := sha256.Sum256([]byte("+22600000000"))
	dernier := sha256.Sum256([]byte("+22600000996"))
	cibles := map[[32]byte]struct{}{premier: {}, dernier: {}}
	for _, n := range []int{1, 3, 7, 64} {
		r := Retrouver(cibles, 0, 997, n)
		if len(r) != 2 {
			t.Errorf("%d travailleur(s) : %d trouvé(s) sur 2", n, len(r))
		}
	}
}
