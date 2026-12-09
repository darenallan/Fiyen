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

func TestTransitionPourRole_Table(t *testing.T) {
	cas := []struct {
		role     Role
		de, vers StatutCourse
		permis   bool
	}{
		// Livreur : avancer, ou constater un échec sur place.
		{RoleLivreur, CourseEnRoute, CourseEchec, true},
		{RoleLivreur, CourseRecuperee, CourseEchec, true},
		{RoleLivreur, CourseAssignee, CourseEchec, false}, // il n'a même pas le colis
		{RoleLivreur, CourseAssignee, CourseEnAttente, false},
		{RoleLivreur, CourseRecuperee, CourseAnnulee, false},
		// Compagnie : annuler avant en_route, retirer le livreur avant récupération.
		{RoleCompagnie, CourseEnAttente, CourseAnnulee, true},
		{RoleCompagnie, CourseAssignee, CourseAnnulee, true},
		{RoleCompagnie, CourseRecuperee, CourseAnnulee, true},
		{RoleCompagnie, CourseEnRoute, CourseAnnulee, false},
		{RoleCompagnie, CourseAssignee, CourseEnAttente, true},
		{RoleCompagnie, CourseRecuperee, CourseEnAttente, false}, // colis déjà en main
		{RoleCompagnie, CourseEnRoute, CourseEchec, true},
		// La compagnie ne fait pas les étapes du livreur à sa place.
		{RoleCompagnie, CourseEnRoute, CourseLivree, false},
		{RoleCompagnie, CourseAssignee, CourseRecuperee, false},
		// Partenaire : seulement avant prise en charge.
		{RolePartenaire, CourseEnAttente, CourseAnnulee, true},
		{RoleCollaborateur, CourseAssignee, CourseAnnulee, false},
		// Destinataire : rien.
		{RoleDestinataire, CourseEnAttente, CourseAnnulee, false},
	}
	for _, c := range cas {
		if got := TransitionPourRole(c.role, c.de, c.vers); got != c.permis {
			t.Errorf("%s : %s → %s = %v, attendu %v", c.role, c.de, c.vers, got, c.permis)
		}
	}
}

func TestStatutsTerminaux_SansIssue(t *testing.T) {
	for _, s := range []StatutCourse{CourseLivree, CourseAnnulee, CourseEchec} {
		if !s.EstTerminal() {
			t.Errorf("%s doit être terminal", s)
		}
		if len(transitionsAutorisees[s]) != 0 {
			t.Errorf("%s est terminal mais a des transitions sortantes", s)
		}
	}
}
