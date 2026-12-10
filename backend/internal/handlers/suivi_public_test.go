package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/fasthttp/websocket"
	"github.com/gofiber/fiber/v2"
	fiberws "github.com/gofiber/websocket/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"toole-backend/internal/config"
	"toole-backend/internal/testdb"
)

// Le lien de suivi quitte les applications de confiance et peut être
// transféré : ces tests portent sur ce que la page laisse passer, et sur le
// fait qu'elle se taise une fois la course terminée.

func jetonSuiviTest(t *testing.T, pool *pgxpool.Pool, courseID uuid.UUID, expireAt time.Time) string {
	t.Helper()
	jeton, err := genererJetonPartage()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO liens_partages_recu (course_id, jeton, expire_at) VALUES ($1, $2, $3)`,
		courseID, jeton, expireAt); err != nil {
		t.Fatalf("jeton: %v", err)
	}
	return jeton
}

func lireSuivi(t *testing.T, pool *pgxpool.Pool, jeton string) (int, string) {
	t.Helper()
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	app.Get("/api/public/suivi/:jeton", (&Deps{DB: pool}).ObtenirSuiviPublic)
	rep, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/public/suivi/"+jeton, nil), 5000)
	if err != nil {
		t.Fatalf("appel: %v", err)
	}
	defer rep.Body.Close()
	corps, _ := io.ReadAll(rep.Body)
	return rep.StatusCode, string(corps)
}

func poserPosition(t *testing.T, pool *pgxpool.Pool, livreurID uuid.UUID, lat, lon float64) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO positions_livreurs (livreur_id, position)
		VALUES ($1, ST_SetSRID(ST_MakePoint($3, $2), 4326)::geography)
		ON CONFLICT (livreur_id) DO UPDATE SET position = EXCLUDED.position, updated_at = now()
	`, livreurID, lat, lon); err != nil {
		t.Fatalf("position: %v", err)
	}
}

func TestSuiviPublic_RendLEtatSansRienDeTrop(t *testing.T) {
	pool := testdb.Ouvrir(t)
	jeu := testdb.CreerJeu(t, pool, time.Now().Add(time.Hour))
	ctx := context.Background()

	// Un opérateur nommé fait avancer la course : son nom est au journal, et
	// ne doit pas en sortir par ce lien.
	auteur := utilisateurJetable(t, pool)
	var auteurNom, livreurNom, destinataireNom string
	_ = pool.QueryRow(ctx, `SELECT nom FROM utilisateurs WHERE id = $1`, auteur).Scan(&auteurNom)
	_ = pool.QueryRow(ctx, `SELECT nom FROM livreurs WHERE id = $1`, jeu.LivreurID).Scan(&livreurNom)
	_ = pool.QueryRow(ctx, `SELECT nom FROM destinataires WHERE id = $1`, jeu.DestinataireID).Scan(&destinataireNom)
	if _, err := pool.Exec(ctx, `
		INSERT INTO evenements_course (course_id, type, auteur_id, auteur_role)
		VALUES ($1, 'assignee', $2, 'compagnie')`, jeu.CourseID, auteur); err != nil {
		t.Fatalf("journal: %v", err)
	}
	poserPosition(t, pool, jeu.LivreurID, 12.37, -1.52)
	jeton := jetonSuiviTest(t, pool, jeu.CourseID, time.Now().Add(time.Hour))

	code, corps := lireSuivi(t, pool, jeton)
	if code != fiber.StatusOK {
		t.Fatalf("statut = %d (%s)", code, corps)
	}

	var s SuiviPublic
	if err := json.Unmarshal([]byte(corps), &s); err != nil {
		t.Fatalf("décodage: %v", err)
	}
	if s.Statut != "assignee" || !s.EnDirect {
		t.Errorf("statut=%q en_direct=%v, attendu assignee/true", s.Statut, s.EnDirect)
	}
	if s.AdresseArrivee != "Zone du Bois" || !strings.HasPrefix(s.Numero, "FY-") {
		t.Errorf("course mal chargée : %+v", s)
	}
	if s.Position == nil || s.Position.Latitude < 12.36 || s.Position.Latitude > 12.38 {
		t.Errorf("dernière position absente ou fausse : %+v", s.Position)
	}
	if len(s.Etapes) != 1 || s.Etapes[0].Type != "assignee" {
		t.Errorf("étapes = %+v, attendu une étape assignee", s.Etapes)
	}

	// Ce qu'un inconnu tenant le lien ne doit jamais lire.
	interdits := map[string]string{
		"identifiant du livreur":   jeu.LivreurID.String(),
		"nom du livreur":           livreurNom,
		"nom du destinataire":      destinataireNom,
		"auteur du journal":        auteurNom,
		"adresse de retrait":       "Marché de Rood Woko",
		"identifiant de la course": jeu.CourseID.String(),
	}
	for quoi, valeur := range interdits {
		if valeur != "" && strings.Contains(corps, valeur) {
			t.Errorf("le suivi public expose le %s (%q)", quoi, valeur)
		}
	}
}

func TestSuiviPublic_PlusDePositionApresLaLivraison(t *testing.T) {
	pool := testdb.Ouvrir(t)
	jeu := testdb.CreerJeu(t, pool, time.Now().Add(time.Hour))
	poserPosition(t, pool, jeu.LivreurID, 12.37, -1.52)
	jeton := jetonSuiviTest(t, pool, jeu.CourseID, time.Now().Add(time.Hour))

	if _, err := pool.Exec(context.Background(),
		`UPDATE courses SET statut = 'livree' WHERE id = $1`, jeu.CourseID); err != nil {
		t.Fatal(err)
	}

	code, corps := lireSuivi(t, pool, jeton)
	if code != fiber.StatusOK {
		t.Fatalf("statut = %d", code)
	}
	var s SuiviPublic
	_ = json.Unmarshal([]byte(corps), &s)
	// Le livreur continue sa journée : sa position ne concerne plus ce lien.
	if s.EnDirect || s.Position != nil {
		t.Errorf("une course livrée expose encore la position : en_direct=%v position=%+v", s.EnDirect, s.Position)
	}
	if s.Statut != "livree" {
		t.Errorf("statut = %q, attendu livree", s.Statut)
	}
}

func TestSuiviPublic_JetonInconnuOuExpireMemeReponse(t *testing.T) {
	pool := testdb.Ouvrir(t)
	jeu := testdb.CreerJeu(t, pool, time.Now().Add(time.Hour))
	expire := jetonSuiviTest(t, pool, jeu.CourseID, time.Now().Add(-time.Minute))

	codeInconnu, corpsInconnu := lireSuivi(t, pool, "jeton-qui-n-existe-pas")
	codeExpire, corpsExpire := lireSuivi(t, pool, expire)
	if codeInconnu != fiber.StatusNotFound || codeExpire != fiber.StatusNotFound {
		t.Fatalf("codes = %d / %d, attendu 404 / 404", codeInconnu, codeExpire)
	}
	if corpsInconnu != corpsExpire {
		t.Errorf("inconnu et expiré se distinguent : %q vs %q", corpsInconnu, corpsExpire)
	}
}

// serveurSuiviPublic monte la route WebSocket publique comme main.go : le
// jeton est résolu avant l'upgrade.
func serveurSuiviPublic(t *testing.T, deps *Deps) string {
	t.Helper()
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	app.Get("/ws/public/suivi/:jeton",
		deps.JetonSuiviValide,
		func(c *fiber.Ctx) error {
			if fiberws.IsWebSocketUpgrade(c) {
				return c.Next()
			}
			return fiber.ErrUpgradeRequired
		},
		fiberws.New(deps.SuiviPublicWS),
	)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("écoute: %v", err)
	}
	go func() { _ = app.Listener(ln) }()
	t.Cleanup(func() { _ = app.Shutdown() })
	time.Sleep(120 * time.Millisecond)
	return fmt.Sprintf("ws://%s", ln.Addr().String())
}

func TestSuiviPublicWS_RelaieUnePositionAnonyme(t *testing.T) {
	pool := testdb.Ouvrir(t)
	rdb := testdb.OuvrirRedis(t)
	jeu := testdb.CreerJeu(t, pool, time.Now().Add(time.Hour))
	jeton := jetonSuiviTest(t, pool, jeu.CourseID, time.Now().Add(time.Hour))
	base := serveurSuiviPublic(t, &Deps{DB: pool, Redis: rdb, Config: &config.Config{}})

	conn, _, err := websocket.DefaultDialer.Dial(base+"/ws/public/suivi/"+jeton, nil)
	if err != nil {
		t.Fatalf("connexion: %v", err)
	}
	defer conn.Close()

	// Le canal Redis porte le livreur_id, comme en production.
	payload := fmt.Sprintf(`{"livreur_id":%q,"latitude":12.37,"longitude":-1.52,"horodatage":%q}`,
		jeu.LivreurID, time.Now().UTC().Format(time.RFC3339))
	canal := fmt.Sprintf("course:%s:position", jeu.LivreurID)

	// L'abonnement Redis s'établit après l'upgrade : on republie jusqu'à
	// réception plutôt que de deviner un délai.
	recu := make(chan []byte, 1)
	go func() {
		_, msg, err := conn.ReadMessage()
		if err == nil {
			recu <- msg
		}
	}()
	delai := time.After(5 * time.Second)
	for {
		if err := rdb.Publish(context.Background(), canal, payload).Err(); err != nil {
			t.Fatalf("publication: %v", err)
		}
		select {
		case msg := <-recu:
			if strings.Contains(string(msg), jeu.LivreurID.String()) || strings.Contains(string(msg), "livreur_id") {
				t.Fatalf("la position relayée identifie le livreur : %s", msg)
			}
			if !strings.Contains(string(msg), "12.37") {
				t.Fatalf("position inattendue : %s", msg)
			}
			return
		case <-delai:
			t.Fatal("aucune position relayée en 5 s")
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func TestSuiviPublicWS_JetonInconnuRefuseAvantUpgrade(t *testing.T) {
	pool := testdb.Ouvrir(t)
	rdb := testdb.OuvrirRedis(t)
	base := serveurSuiviPublic(t, &Deps{DB: pool, Redis: rdb, Config: &config.Config{}})

	_, rep, err := websocket.DefaultDialer.Dial(base+"/ws/public/suivi/inconnu", nil)
	if err == nil {
		t.Fatal("un jeton inconnu ne doit pas ouvrir de socket")
	}
	if rep == nil || rep.StatusCode != http.StatusNotFound {
		code := 0
		if rep != nil {
			code = rep.StatusCode
		}
		t.Errorf("statut = %d, attendu 404", code)
	}
}

func TestSuiviPublicWS_CourseLivreeNeRelaieRien(t *testing.T) {
	pool := testdb.Ouvrir(t)
	rdb := testdb.OuvrirRedis(t)
	jeu := testdb.CreerJeu(t, pool, time.Now().Add(time.Hour))
	jeton := jetonSuiviTest(t, pool, jeu.CourseID, time.Now().Add(time.Hour))
	if _, err := pool.Exec(context.Background(),
		`UPDATE courses SET statut = 'livree' WHERE id = $1`, jeu.CourseID); err != nil {
		t.Fatal(err)
	}
	base := serveurSuiviPublic(t, &Deps{DB: pool, Redis: rdb, Config: &config.Config{}})

	conn, _, err := websocket.DefaultDialer.Dial(base+"/ws/public/suivi/"+jeton, nil)
	if err != nil {
		t.Fatalf("connexion: %v", err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, msg, err := conn.ReadMessage()
	if err == nil {
		t.Fatalf("une course livrée ne doit rien relayer, reçu : %s", msg)
	}
	var fermeture *websocket.CloseError
	if !errors.As(err, &fermeture) {
		t.Errorf("attendu une fermeture propre, obtenu : %v", err)
	}
}
