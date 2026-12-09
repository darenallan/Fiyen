package models

import "testing"

func TestTransitionLivreurValide_NAnnuleJamais(t *testing.T) {
	// Annuler reste permis en général (le partenaire, avant assignation) ; ce
	// test garde seulement que le livreur, lui, ne le peut depuis aucun statut.
	for _, de := range []StatutCourse{CourseEnAttente, CourseAssignee, CourseRecuperee, CourseEnRoute} {
		if TransitionLivreurValide(de, CourseAnnulee) {
			t.Errorf("le livreur ne doit pas pouvoir annuler depuis %q", de)
		}
	}
	if !TransitionValide(CourseAssignee, CourseAnnulee) {
		t.Error("la règle générale doit continuer d'autoriser l'annulation d'une course assignée")
	}
}

func TestTransitionLivreurValide_FaitAvancerLaCourse(t *testing.T) {
	avancees := [][2]StatutCourse{
		{CourseAssignee, CourseRecuperee},
		{CourseRecuperee, CourseEnRoute},
		{CourseEnRoute, CourseLivree},
	}
	for _, p := range avancees {
		if !TransitionLivreurValide(p[0], p[1]) {
			t.Errorf("le livreur doit pouvoir passer de %q à %q", p[0], p[1])
		}
	}
	if TransitionLivreurValide(CourseAssignee, CourseLivree) {
		t.Error("sauter des étapes doit rester refusé")
	}
}
