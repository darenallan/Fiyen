package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"fiyen-backend/internal/config"
	"fiyen-backend/internal/middleware"
	"fiyen-backend/internal/models"
	"fiyen-backend/internal/testdb"
)

// Le cycle de vie se juge à ses effets de bord autant qu'au statut : un
// livreur resté « en course » ne reçoit plus rien, une messagerie restée
// ouverte le relie encore au destinataire. Ces tests lisent donc la base
// après chaque action, pas seulement le code HTTP.

type decorCycle struct {
	pool      *pgxpool.Pool
	jeu       testdb.Jeu
	compagnie *middleware.Claims
	livreur   *middleware.Claims
	app       func(*middleware.Claims) *fiber.App
}

func nouveauDecorCycle(t *testing.T) decorCycle {
	t.Helper()
	pool := testdb.Ouvrir(t)
	jeu := testdb.CreerJeu(t, pool, time.Now().Add(time.Hour))
	// Le décor pose le livreur « dispo » ; en production l'assignation le
	// passe « en_course ». Sans ce réalignement, « le livreur est libéré » ne
	// prouverait rien.
	if _, err := pool.Exec(context.Background(),
		`UPDATE livreurs SET statut = 'en_course' WHERE id = $1`, jeu.LivreurID); err != nil {
		t.Fatal(err)
	}
	deps := &Deps{DB: pool, Config: &config.Config{MasquageDureeHeures: 4}}
	compagnie := &middleware.Claims{Role: models.RoleCompagnie, CompagnieID: &jeu.CompagnieID, UtilisateurID: utilisateurJetable(t, pool)}
	livreur := &middleware.Claims{Role: models.RoleLivreur, LivreurID: &jeu.LivreurID, UtilisateurID: utilisateurJetable(t, pool)}

	monter := func(claims *middleware.Claims) *fiber.App {
		app := fiber.New(fiber.Config{DisableStartupMessage: true})
		app.Use(func(c *fiber.Ctx) error { c.Locals("claims", claims); return c.Next() })
		app.Patch("/api/courses/:id/assigner", deps.AssignerCourse)
		app.Patch("/api/courses/:id/statut", deps.MettreAJourStatutCourse)
		app.Post("/api/courses/:id/annuler", deps.AnnulerCourseCompagnie)
		app.Post("/api/courses/:id/echec", deps.DeclarerEchecCompagnie)
		app.Post("/api/courses/:id/retirer-livreur", deps.RetirerLivreur)
		return app
	}
	return decorCycle{pool: pool, jeu: jeu, compagnie: compagnie, livreur: livreur, app: monter}
}

func (d decorCycle) appeler(t *testing.T, claims *middleware.Claims, methode, action string, corps any) int {
	t.Helper()
	var lecteur *bytes.Reader
	if corps != nil {
		b, _ := json.Marshal(corps)
		lecteur = bytes.NewReader(b)
	} else {
		lecteur = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(methode, "/api/courses/"+d.jeu.CourseID.String()+"/"+action, lecteur)
	if corps != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rep, err := d.app(claims).Test(req, 5000)
	if err != nil {
		t.Fatalf("appel %s: %v", action, err)
	}
	return rep.StatusCode
}

type etatCourse struct {
	statut       string
	livreur      *uuid.UUID
	motif        *string
	livreurStat  string
	autreStat    string
	sessionOuvre bool
}

func (d decorCycle) lire(t *testing.T) etatCourse {
	t.Helper()
	var e etatCourse
	ctx := context.Background()
	if err := d.pool.QueryRow(ctx, `
		SELECT co.statut, co.livreur_id, co.motif_cloture,
		       (SELECT statut FROM livreurs WHERE id = $2),
		       (SELECT statut FROM livreurs WHERE id = $3),
		       COALESCE((SELECT expire_at > now() FROM sessions_masquage WHERE course_id = co.id), false)
		FROM courses co WHERE co.id = $1`,
		d.jeu.CourseID, d.jeu.LivreurID, d.jeu.AutreLivreu,
	).Scan(&e.statut, &e.livreur, &e.motif, &e.livreurStat, &e.autreStat, &e.sessionOuvre); err != nil {
		t.Fatalf("lecture: %v", err)
	}
	return e
}

func (d decorCycle) dernierEvenement(t *testing.T) (string, map[string]string) {
	t.Helper()
	var typ string
	var brut []byte
	if err := d.pool.QueryRow(context.Background(), `
		SELECT type, details FROM evenements_course WHERE course_id = $1
		ORDER BY created_at DESC, id DESC LIMIT 1`, d.jeu.CourseID).Scan(&typ, &brut); err != nil {
		t.Fatalf("journal: %v", err)
	}
	details := map[string]string{}
	_ = json.Unmarshal(brut, &details)
	return typ, details
}

func (d decorCycle) forcerStatut(t *testing.T, statut models.StatutCourse) {
	t.Helper()
	if _, err := d.pool.Exec(context.Background(),
		`UPDATE courses SET statut = $1 WHERE id = $2`, statut, d.jeu.CourseID); err != nil {
		t.Fatal(err)
	}
}

func TestCycle_CompagnieAnnuleEtLibereLeLivreur(t *testing.T) {
	d := nouveauDecorCycle(t)

	if code := d.appeler(t, d.compagnie, http.MethodPost, "annuler", map[string]string{"motif": "  "}); code != fiber.StatusBadRequest {
		t.Errorf("annulation sans motif = %d, attendu 400", code)
	}
	if code := d.appeler(t, d.compagnie, http.MethodPost, "annuler", map[string]string{"motif": "Client injoignable"}); code != fiber.StatusOK {
		t.Fatalf("annulation = %d, attendu 200", code)
	}

	e := d.lire(t)
	if e.statut != "annulee" || e.motif == nil || *e.motif != "Client injoignable" {
		t.Errorf("course = %s / motif %v, attendu annulee / « Client injoignable »", e.statut, e.motif)
	}
	if e.livreurStat != "dispo" {
		t.Errorf("livreur = %s, attendu dispo : il ne recevrait plus d'assignation", e.livreurStat)
	}
	if e.sessionOuvre {
		t.Error("la messagerie doit être close avec la course")
	}
	if typ, det := d.dernierEvenement(t); typ != "annulee" || det["motif"] != "Client injoignable" {
		t.Errorf("journal = %s %v, attendu annulee avec motif", typ, det)
	}

	if code := d.appeler(t, d.compagnie, http.MethodPost, "annuler", map[string]string{"motif": "encore"}); code != fiber.StatusConflict {
		t.Errorf("annuler une course close = %d, attendu 409", code)
	}
}

func TestCycle_CompagnieNAnnulePlusUneCourseEnRoute(t *testing.T) {
	d := nouveauDecorCycle(t)
	d.forcerStatut(t, models.CourseEnRoute)
	if code := d.appeler(t, d.compagnie, http.MethodPost, "annuler", map[string]string{"motif": "trop tard"}); code != fiber.StatusConflict {
		t.Errorf("annulation en route = %d, attendu 409 (c'est un échec qu'on constate)", code)
	}
	if code := d.appeler(t, d.compagnie, http.MethodPost, "echec", map[string]string{"motif": "Adresse introuvable"}); code != fiber.StatusOK {
		t.Fatalf("échec déclaré par la compagnie = %d, attendu 200", code)
	}
	if e := d.lire(t); e.statut != "echec_livraison" || e.livreurStat != "dispo" {
		t.Errorf("après échec : %s / livreur %s", e.statut, e.livreurStat)
	}
}

func TestCycle_UneAutreCompagnieNeTouchePasLaCourse(t *testing.T) {
	d := nouveauDecorCycle(t)
	autre := uuid.New()
	intrus := &middleware.Claims{Role: models.RoleCompagnie, CompagnieID: &autre, UtilisateurID: d.compagnie.UtilisateurID}
	for _, action := range []string{"annuler", "echec", "retirer-livreur"} {
		if code := d.appeler(t, intrus, http.MethodPost, action, map[string]string{"motif": "x"}); code != fiber.StatusNotFound {
			t.Errorf("%s par une autre compagnie = %d, attendu 404", action, code)
		}
	}
	if e := d.lire(t); e.statut != "assignee" {
		t.Errorf("la course a bougé : %s", e.statut)
	}
}

func TestCycle_RetirerPuisReassigner(t *testing.T) {
	d := nouveauDecorCycle(t)

	if code := d.appeler(t, d.compagnie, http.MethodPost, "retirer-livreur", nil); code != fiber.StatusOK {
		t.Fatalf("retrait = %d, attendu 200", code)
	}
	e := d.lire(t)
	if e.statut != "en_attente" || e.livreur != nil || e.livreurStat != "dispo" || e.sessionOuvre {
		t.Fatalf("après retrait : %+v", e)
	}
	if typ, det := d.dernierEvenement(t); typ != EvtJournalLivreurRetire || det["livreur_id"] != d.jeu.LivreurID.String() {
		t.Errorf("journal = %s %v : il doit garder qui a été retiré", typ, det)
	}

	// La session de masquage est unique par course : une seconde assignation
	// doit la rouvrir, pas échouer sur la contrainte.
	if code := d.appeler(t, d.compagnie, http.MethodPatch, "assigner", map[string]string{"livreur_id": d.jeu.AutreLivreu.String()}); code != fiber.StatusOK {
		t.Fatalf("nouvelle assignation = %d, attendu 200", code)
	}
	e = d.lire(t)
	if e.statut != "assignee" || e.livreur == nil || *e.livreur != d.jeu.AutreLivreu || !e.sessionOuvre {
		t.Errorf("après réassignation : %+v", e)
	}
}

func TestCycle_ReassignationDirecte(t *testing.T) {
	d := nouveauDecorCycle(t)

	if code := d.appeler(t, d.compagnie, http.MethodPatch, "assigner", map[string]string{"livreur_id": d.jeu.LivreurID.String()}); code != fiber.StatusConflict {
		t.Errorf("réassigner au même livreur = %d, attendu 409", code)
	}
	if code := d.appeler(t, d.compagnie, http.MethodPatch, "assigner", map[string]string{"livreur_id": d.jeu.AutreLivreu.String()}); code != fiber.StatusOK {
		t.Fatalf("réassignation = %d, attendu 200", code)
	}
	e := d.lire(t)
	if e.livreur == nil || *e.livreur != d.jeu.AutreLivreu {
		t.Fatalf("la course n'a pas changé de livreur : %+v", e)
	}
	if e.livreurStat != "dispo" || e.autreStat != "en_course" {
		t.Errorf("ancien = %s (attendu dispo), nouveau = %s (attendu en_course)", e.livreurStat, e.autreStat)
	}
	if !e.sessionOuvre {
		t.Error("la messagerie doit rester ouverte pour le nouveau livreur")
	}
	if typ, det := d.dernierEvenement(t); typ != "assignee" || det["remplace"] != d.jeu.LivreurID.String() {
		t.Errorf("journal = %s %v, attendu assignee avec « remplace »", typ, det)
	}

	// L'ancien livreur perd le suivi : la position diffusée est celle du nouveau.
	deps := &Deps{DB: d.pool}
	if deps.courseEncoreSuivie(context.Background(), d.jeu.CourseID, d.jeu.LivreurID) {
		t.Error("le suivi doit se couper pour l'ancien livreur")
	}
	// Et il ne peut plus faire avancer la course.
	if code := d.appeler(t, d.livreur, http.MethodPatch, "statut", map[string]string{"statut": "recuperee"}); code != fiber.StatusForbidden {
		t.Errorf("l'ancien livreur fait avancer la course = %d, attendu 403", code)
	}
}

func TestCycle_PlusDeReassignationApresRecuperation(t *testing.T) {
	d := nouveauDecorCycle(t)
	d.forcerStatut(t, models.CourseRecuperee)
	if code := d.appeler(t, d.compagnie, http.MethodPatch, "assigner", map[string]string{"livreur_id": d.jeu.AutreLivreu.String()}); code != fiber.StatusConflict {
		t.Errorf("réassigner un colis déjà récupéré = %d, attendu 409", code)
	}
	if code := d.appeler(t, d.compagnie, http.MethodPost, "retirer-livreur", nil); code != fiber.StatusConflict {
		t.Errorf("retirer le livreur après récupération = %d, attendu 409", code)
	}
}

func TestCycle_LivreurDeclareUnEchec(t *testing.T) {
	d := nouveauDecorCycle(t)

	// Pas d'échec avant d'avoir le colis : il n'y a rien à ne pas remettre.
	if code := d.appeler(t, d.livreur, http.MethodPatch, "statut", map[string]string{"statut": "echec_livraison", "motif": "x"}); code != fiber.StatusConflict {
		t.Errorf("échec depuis assignee = %d, attendu 409", code)
	}

	d.forcerStatut(t, models.CourseEnRoute)
	if code := d.appeler(t, d.livreur, http.MethodPatch, "statut", map[string]string{"statut": "echec_livraison"}); code != fiber.StatusBadRequest {
		t.Errorf("échec sans motif = %d, attendu 400", code)
	}
	if code := d.appeler(t, d.livreur, http.MethodPatch, "statut", map[string]string{"statut": "echec_livraison", "motif": "Destinataire absent"}); code != fiber.StatusOK {
		t.Fatalf("échec = %d, attendu 200", code)
	}
	e := d.lire(t)
	if e.statut != "echec_livraison" || e.motif == nil || *e.motif != "Destinataire absent" {
		t.Errorf("course = %s / %v", e.statut, e.motif)
	}
	if e.livreurStat != "dispo" || e.sessionOuvre {
		t.Errorf("livreur %s, session ouverte %v : il doit être libéré", e.livreurStat, e.sessionOuvre)
	}
	if typ, _ := d.dernierEvenement(t); typ != "echec_livraison" {
		t.Errorf("journal = %s", typ)
	}
}

func TestCycle_LeLivreurNAnnuleNiNeSeRetire(t *testing.T) {
	d := nouveauDecorCycle(t)
	if code := d.appeler(t, d.livreur, http.MethodPatch, "statut", map[string]string{"statut": "annulee"}); code != fiber.StatusForbidden {
		t.Errorf("annulation par le livreur = %d, attendu 403", code)
	}
	if code := d.appeler(t, d.livreur, http.MethodPatch, "statut", map[string]string{"statut": "en_attente"}); code != fiber.StatusConflict {
		t.Errorf("retour en file par le livreur = %d, attendu 409", code)
	}
	// Les routes de la compagnie refusent un jeton de livreur, même sans
	// le filtre de rôle de main.go.
	if code := d.appeler(t, d.livreur, http.MethodPost, "retirer-livreur", nil); code != fiber.StatusForbidden {
		t.Errorf("retrait par le livreur = %d, attendu 403", code)
	}
}
