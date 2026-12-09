package handlers

import (
	"context"
	"testing"
	"time"

	"fiyen-backend/internal/models"
	"fiyen-backend/internal/testdb"
)

// Le canal de position relayé au destinataire est celui du livreur : il émet
// encore après la livraison. Ces tests gardent la règle qui referme le suivi
// une fois la course terminée — sans elle, un destinataire pouvait suivre son
// ancien livreur jusque chez lui.

func TestSuiviOuvert_SeulementPendantLaCourse(t *testing.T) {
	ouverts := []models.StatutCourse{models.CourseAssignee, models.CourseRecuperee, models.CourseEnRoute}
	fermes := []models.StatutCourse{models.CourseEnAttente, models.CourseLivree, models.CourseAnnulee, "inconnu"}

	for _, s := range ouverts {
		if !suiviOuvert(s) {
			t.Errorf("une course %q doit pouvoir être suivie", s)
		}
	}
	for _, s := range fermes {
		if suiviOuvert(s) {
			t.Errorf("une course %q ne doit plus exposer la position du livreur", s)
		}
	}
}

func TestCourseEncoreSuivie_SeFermeALaLivraison(t *testing.T) {
	pool := testdb.Ouvrir(t)
	jeu := testdb.CreerJeu(t, pool, time.Now().Add(time.Hour))
	d := &Deps{DB: pool}
	ctx := context.Background()

	if !d.courseEncoreSuivie(ctx, jeu.CourseID, jeu.LivreurID) {
		t.Fatal("une course assignée doit être suivie")
	}

	if _, err := pool.Exec(ctx, `UPDATE courses SET statut = 'livree' WHERE id = $1`, jeu.CourseID); err != nil {
		t.Fatalf("passage à livree: %v", err)
	}
	if d.courseEncoreSuivie(ctx, jeu.CourseID, jeu.LivreurID) {
		t.Error("une course livrée ne doit plus relayer la position du livreur")
	}
}

func TestCourseEncoreSuivie_RefuseUnAutreLivreur(t *testing.T) {
	pool := testdb.Ouvrir(t)
	jeu := testdb.CreerJeu(t, pool, time.Now().Add(time.Hour))
	d := &Deps{DB: pool}

	// Le suivi est ouvert pour un livreur précis : si la course change de
	// porteur, l'ancien abonnement ne doit pas continuer sur l'ancien livreur.
	if d.courseEncoreSuivie(context.Background(), jeu.CourseID, jeu.AutreLivreu) {
		t.Error("le suivi ne doit pas valoir pour un livreur qui ne porte pas la course")
	}
}
