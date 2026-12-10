package handlers

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"toole-backend/internal/middleware"
	"toole-backend/internal/models"
	"toole-backend/internal/testdb"
)

// Le journal du reçu est une seconde porte vers l'identité du livreur :
// l'auteur d'un « colis récupéré » est le livreur lui-même, et le détail d'une
// assignation porte son identifiant. `livreur_nom` retiré, le reçu du
// partenaire les laissait passer par là.
func TestRecu_LeJournalDuPartenaireNIdentifiePasLeLivreur(t *testing.T) {
	pool := testdb.Ouvrir(t)
	jeu := testdb.CreerJeu(t, pool, time.Now().Add(time.Hour))
	partenaireID := partenaireJetable(t, pool, jeu.CompagnieID, jeu.CourseID)
	ctx := context.Background()

	nomLivreur := "Livreur Journal " + uuid.NewString()[:8]
	var compteLivreur uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO utilisateurs (role, telephone_hash, mot_de_passe_hash, livreur_id, nom)
		VALUES ('livreur', $1, 'x', $2, $3) RETURNING id
	`, "hash-journal-"+uuid.NewString()[:8], jeu.LivreurID, nomLivreur).Scan(&compteLivreur); err != nil {
		t.Fatalf("compte livreur: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM utilisateurs WHERE id = $1`, compteLivreur)
	})

	if _, err := pool.Exec(ctx, `
		INSERT INTO evenements_course (course_id, type, auteur_role, details)
		VALUES ($1, 'assignee', 'compagnie', jsonb_build_object('livreur_id', $2::text, 'remplace', $3::text))
	`, jeu.CourseID, jeu.LivreurID, jeu.AutreLivreu); err != nil {
		t.Fatalf("journal assignee: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO evenements_course (course_id, type, auteur_id, auteur_role, details)
		VALUES ($1, 'echec_livraison', $2, 'livreur', jsonb_build_object('motif', 'Destinataire absent'))
	`, jeu.CourseID, compteLivreur); err != nil {
		t.Fatalf("journal échec: %v", err)
	}

	brut := func(claims *middleware.Claims, chemin string) string {
		rep, err := appRecu(&Deps{DB: pool}, claims).Test(httptest.NewRequest(http.MethodGet, chemin, nil), 5000)
		if err != nil || rep.StatusCode != fiber.StatusOK {
			t.Fatalf("%s : %v / %v", chemin, err, rep)
		}
		b, _ := io.ReadAll(rep.Body)
		return string(b)
	}

	partenaire := brut(&middleware.Claims{Role: models.RolePartenaire, PartenaireID: &partenaireID},
		"/api/commandes/"+jeu.CourseID.String()+"/recu")
	for quoi, valeur := range map[string]string{
		"nom du livreur (auteur)": nomLivreur,
		"identifiant du livreur":  jeu.LivreurID.String(),
		"identifiant du remplacé": jeu.AutreLivreu.String(),
	} {
		if strings.Contains(partenaire, valeur) {
			t.Errorf("le reçu du partenaire expose le %s", quoi)
		}
	}
	// Le motif, lui, est pour le partenaire : c'est lui qui attend le colis.
	if !strings.Contains(partenaire, "Destinataire absent") {
		t.Error("le partenaire doit lire le motif de l'échec")
	}

	// Contrôle inverse : la compagnie, elle, lit tout.
	compagnie := brut(&middleware.Claims{Role: models.RoleCompagnie, CompagnieID: &jeu.CompagnieID},
		"/api/courses/"+jeu.CourseID.String()+"/recu")
	if !strings.Contains(compagnie, nomLivreur) || !strings.Contains(compagnie, jeu.LivreurID.String()) {
		t.Error("le reçu de la compagnie doit garder l'auteur et le détail du journal")
	}
}
