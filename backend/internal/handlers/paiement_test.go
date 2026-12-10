package handlers

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"fiyen-backend/internal/config"
	"fiyen-backend/internal/middleware"
	"fiyen-backend/internal/models"
	"fiyen-backend/internal/paiements"
	"fiyen-backend/internal/testdb"
)

// Ce qu'on prouve ici tient en une phrase : rien ne marque une course réglée
// sinon la réponse de l'agrégateur à une consultation faite par nous. Ni une
// notification forgée, ni une notification authentique dont l'agrégateur ne
// confirme pas l'issue, ni un montant qui ne correspond pas.

// agregateurFactice signe ses notifications en HMAC-SHA256 du corps, dans
// l'en-tête `x-signature`, et répond aux consultations depuis une table que le
// test remplit. Il n'existe que dans les tests : en production, l'absence
// d'agrégateur se dit (NonConfigure), elle ne se simule pas.
type agregateurFactice struct {
	mu            sync.Mutex
	secret        []byte
	etats         map[string]paiements.Etat
	demandes      []paiements.Demande
	consultations int
}

func nouvelAgregateurFactice() *agregateurFactice {
	return &agregateurFactice{secret: []byte("secret-de-test-agregateur"), etats: map[string]paiements.Etat{}}
}

func (a *agregateurFactice) Nom() string { return "factice" }

func (a *agregateurFactice) Initier(_ context.Context, d paiements.Demande) (paiements.Initiation, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.demandes = append(a.demandes, d)
	return paiements.Initiation{URLPaiement: "https://paiement.example/" + d.Reference}, nil
}

func (a *agregateurFactice) ReferenceNotifiee(entetes map[string]string, corps []byte) (string, error) {
	if !paiements.SignatureHMACValide(a.secret, corps, entetes["x-signature"]) {
		return "", paiements.ErrSignature
	}
	var n struct {
		Reference string `json:"reference"`
	}
	if err := json.Unmarshal(corps, &n); err != nil {
		return "", paiements.ErrSignature
	}
	return n.Reference, nil
}

func (a *agregateurFactice) Consulter(_ context.Context, ref string) (paiements.Etat, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.consultations++
	if e, ok := a.etats[ref]; ok {
		return e, nil
	}
	return paiements.Etat{Statut: paiements.EnAttente}, nil
}

func (a *agregateurFactice) poser(ref string, e paiements.Etat) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.etats[ref] = e
}

func (a *agregateurFactice) signer(corps []byte) string {
	mac := hmac.New(sha256.New, a.secret)
	mac.Write(corps)
	return hex.EncodeToString(mac.Sum(nil))
}

func depsPaiement(pool *pgxpool.Pool, ag paiements.Agregateur) *Deps {
	return &Deps{
		DB: pool,
		Config: &config.Config{
			URLPublique:           "http://api.test",
			URLEspacePartenaire:   "http://partenaire.test",
			PaiementExpirationMin: 30,
		},
		Paiements: ag,
	}
}

func appPaiement(deps *Deps, claims *middleware.Claims) *fiber.App {
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	// La notification est publique : montée avant l'injection des claims.
	app.Post("/api/public/paiements/notification", deps.NotificationPaiement)
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("claims", claims)
		return c.Next()
	})
	app.Get("/api/commandes/:id/paiement", deps.ObtenirPaiementCommande)
	app.Post("/api/commandes/:id/paiement", deps.InitierPaiementCommande)
	app.Get("/api/courses/:id/paiement", deps.ObtenirPaiementCourse)
	return app
}

func appelPaiement(t *testing.T, app *fiber.App, methode, chemin string, corps []byte, entetes map[string]string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(methode, chemin, bytes.NewReader(corps))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range entetes {
		req.Header.Set(k, v)
	}
	rep, err := app.Test(req, 10000)
	if err != nil {
		t.Fatalf("appel %s %s: %v", methode, chemin, err)
	}
	defer rep.Body.Close()
	var m map[string]any
	_ = json.NewDecoder(rep.Body).Decode(&m)
	return rep.StatusCode, m
}

// decorPaiement : une course de partenaire, au prix figé de 1 500 F.
func decorPaiement(t *testing.T, pool *pgxpool.Pool) (testdb.Jeu, uuid.UUID, *middleware.Claims) {
	t.Helper()
	jeu := testdb.CreerJeu(t, pool, time.Now().Add(time.Hour))
	partenaireID := partenaireJetable(t, pool, jeu.CompagnieID, jeu.CourseID)
	if _, err := pool.Exec(context.Background(),
		`UPDATE courses SET prix_estime = 1500 WHERE id = $1`, jeu.CourseID); err != nil {
		t.Fatalf("prix: %v", err)
	}
	claims := &middleware.Claims{
		UtilisateurID: uuid.New(),
		Role:          models.RolePartenaire,
		CompagnieID:   &jeu.CompagnieID,
		PartenaireID:  &partenaireID,
	}
	return jeu, partenaireID, claims
}

func notifier(t *testing.T, app *fiber.App, ag *agregateurFactice, ref string, signatureValide bool) int {
	t.Helper()
	corps, _ := json.Marshal(map[string]string{"reference": ref})
	sig := ag.signer(corps)
	if !signatureValide {
		sig = ag.signer([]byte("autre chose"))
	}
	code, _ := appelPaiement(t, app, http.MethodPost, "/api/public/paiements/notification",
		corps, map[string]string{"X-Signature": sig})
	return code
}

func statutPaiement(t *testing.T, pool *pgxpool.Pool, ref string) string {
	t.Helper()
	var s string
	if err := pool.QueryRow(context.Background(),
		`SELECT statut FROM paiements WHERE reference = $1`, ref).Scan(&s); err != nil {
		t.Fatalf("lecture du paiement %s: %v", ref, err)
	}
	return s
}

func compterJournalPaiement(t *testing.T, pool *pgxpool.Pool, courseID uuid.UUID) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM evenements_course WHERE course_id = $1 AND type = 'paiement_recu'`,
		courseID).Scan(&n); err != nil {
		t.Fatalf("journal: %v", err)
	}
	return n
}

func TestPaiement_SansAgregateurRefuseExplicitement(t *testing.T) {
	pool := testdb.Ouvrir(t)
	jeu, _, claims := decorPaiement(t, pool)
	app := appPaiement(depsPaiement(pool, nil), claims)

	code, etat := appelPaiement(t, app, http.MethodGet, "/api/commandes/"+jeu.CourseID.String()+"/paiement", nil, nil)
	if code != 200 || etat["possible"] != false {
		t.Fatalf("lecture : code %d, état %v — attendu possible=false", code, etat)
	}
	code, _ = appelPaiement(t, app, http.MethodPost, "/api/commandes/"+jeu.CourseID.String()+"/paiement", nil, nil)
	if code != fiber.StatusServiceUnavailable {
		t.Fatalf("initiation sans agrégateur : code %d, attendu 503", code)
	}
	var n int
	_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM paiements WHERE course_id = $1`, jeu.CourseID).Scan(&n)
	if n != 0 {
		t.Fatalf("%d paiement(s) créé(s) sans agrégateur", n)
	}
}

func TestPaiement_NotificationSigneeEtConfirmeeMarqueRegle(t *testing.T) {
	pool := testdb.Ouvrir(t)
	jeu, _, claims := decorPaiement(t, pool)
	ag := nouvelAgregateurFactice()
	app := appPaiement(depsPaiement(pool, ag), claims)
	chemin := "/api/commandes/" + jeu.CourseID.String() + "/paiement"

	code, p := appelPaiement(t, app, http.MethodPost, chemin, nil, nil)
	if code != fiber.StatusCreated {
		t.Fatalf("initiation : code %d (%v)", code, p)
	}
	ref, _ := p["reference"].(string)
	if p["url_paiement"] != "https://paiement.example/"+ref || p["montant"] != float64(1500) {
		t.Fatalf("paiement inattendu : %v", p)
	}
	if d := ag.demandes[0]; d.URLNotification != "http://api.test/api/public/paiements/notification" || d.Montant != 1500 {
		t.Fatalf("demande transmise à l'agrégateur inattendue : %+v", d)
	}

	// Un second clic rend la même page, il n'en ouvre pas une seconde.
	code, p2 := appelPaiement(t, app, http.MethodPost, chemin, nil, nil)
	if code != 200 || p2["reference"] != ref {
		t.Fatalf("second clic : code %d, référence %v — attendu la même %s", code, p2["reference"], ref)
	}

	ag.poser(ref, paiements.Etat{Statut: paiements.Reussi, Montant: 1500, Devise: "XOF",
		Operateur: "orange", ReferenceOperateur: "OM12345"})
	if code := notifier(t, app, ag, ref, true); code != 200 {
		t.Fatalf("notification : code %d", code)
	}
	if s := statutPaiement(t, pool, ref); s != "reussi" {
		t.Fatalf("statut %q après confirmation, attendu reussi", s)
	}

	code, etat := appelPaiement(t, app, http.MethodGet, chemin, nil, nil)
	dernier, _ := etat["dernier"].(map[string]any)
	if code != 200 || etat["possible"] != false || dernier["reference_operateur"] != "OM12345" {
		t.Fatalf("état après paiement : %v", etat)
	}
	code, _ = appelPaiement(t, app, http.MethodPost, chemin, nil, nil)
	if code != fiber.StatusConflict {
		t.Fatalf("payer une course réglée : code %d, attendu 409", code)
	}
	if n := compterJournalPaiement(t, pool, jeu.CourseID); n != 1 {
		t.Fatalf("%d évènement(s) paiement_recu au journal, attendu 1", n)
	}

	// Une notification rejouée ne refait rien.
	if code := notifier(t, app, ag, ref, true); code != 200 {
		t.Fatalf("rejeu : code %d", code)
	}
	if n := compterJournalPaiement(t, pool, jeu.CourseID); n != 1 {
		t.Fatalf("rejeu : %d évènement(s) au journal, attendu 1", n)
	}
}

func TestPaiement_UneNotificationNeProuveRien(t *testing.T) {
	pool := testdb.Ouvrir(t)
	jeu, _, claims := decorPaiement(t, pool)
	ag := nouvelAgregateurFactice()
	app := appPaiement(depsPaiement(pool, ag), claims)

	_, p := appelPaiement(t, app, http.MethodPost, "/api/commandes/"+jeu.CourseID.String()+"/paiement", nil, nil)
	ref, _ := p["reference"].(string)

	// Signature fausse : refusée, et l'agrégateur n'est même pas consulté.
	if code := notifier(t, app, ag, ref, false); code != fiber.StatusUnauthorized {
		t.Fatalf("signature fausse : code %d, attendu 401", code)
	}
	if ag.consultations != 0 {
		t.Fatalf("%d consultation(s) pour une notification non authentifiée", ag.consultations)
	}

	// Signature juste, mais l'agrégateur ne confirme rien : rien ne change.
	if code := notifier(t, app, ag, ref, true); code != 200 {
		t.Fatalf("notification authentique : code %d", code)
	}
	if s := statutPaiement(t, pool, ref); s != "en_attente" {
		t.Fatalf("statut %q sur la seule foi d'une notification, attendu en_attente", s)
	}
}

func TestPaiement_MontantDifferentDonneUneAnomalie(t *testing.T) {
	pool := testdb.Ouvrir(t)
	jeu, _, claims := decorPaiement(t, pool)
	ag := nouvelAgregateurFactice()
	app := appPaiement(depsPaiement(pool, ag), claims)

	_, p := appelPaiement(t, app, http.MethodPost, "/api/commandes/"+jeu.CourseID.String()+"/paiement", nil, nil)
	ref, _ := p["reference"].(string)
	ag.poser(ref, paiements.Etat{Statut: paiements.Reussi, Montant: 100, Devise: "XOF"})
	notifier(t, app, ag, ref, true)

	if s := statutPaiement(t, pool, ref); s != "anomalie" {
		t.Fatalf("statut %q pour 100 F encaissés sur 1 500 attendus, attendu anomalie", s)
	}
	if n := compterJournalPaiement(t, pool, jeu.CourseID); n != 0 {
		t.Fatal("une anomalie ne doit pas être journalisée comme paiement reçu")
	}
}

func TestPaiement_SansPrixFigeRefuse(t *testing.T) {
	pool := testdb.Ouvrir(t)
	jeu, _, claims := decorPaiement(t, pool)
	_, _ = pool.Exec(context.Background(), `UPDATE courses SET prix_estime = NULL WHERE id = $1`, jeu.CourseID)
	app := appPaiement(depsPaiement(pool, nouvelAgregateurFactice()), claims)

	code, _ := appelPaiement(t, app, http.MethodPost, "/api/commandes/"+jeu.CourseID.String()+"/paiement", nil, nil)
	if code != fiber.StatusConflict {
		t.Fatalf("course sans prix : code %d, attendu 409", code)
	}
}

func TestPaiement_CloisonnementPartenairesEtCompagnies(t *testing.T) {
	pool := testdb.Ouvrir(t)
	jeu, _, _ := decorPaiement(t, pool)
	ag := nouvelAgregateurFactice()

	// Un autre partenaire de la même compagnie (rattaché à aucune course).
	voisin := partenaireJetable(t, pool, jeu.CompagnieID, uuid.Nil)
	app := appPaiement(depsPaiement(pool, ag), &middleware.Claims{
		UtilisateurID: uuid.New(), Role: models.RolePartenaire,
		CompagnieID: &jeu.CompagnieID, PartenaireID: &voisin,
	})
	for _, m := range []string{http.MethodGet, http.MethodPost} {
		if code, _ := appelPaiement(t, app, m, "/api/commandes/"+jeu.CourseID.String()+"/paiement", nil, nil); code != 404 {
			t.Fatalf("%s par un partenaire voisin : code %d, attendu 404", m, code)
		}
	}

	autre := testdb.CreerJeu(t, pool, time.Now().Add(time.Hour))
	app = appPaiement(depsPaiement(pool, ag), &middleware.Claims{
		UtilisateurID: uuid.New(), Role: models.RoleCompagnie, CompagnieID: &autre.CompagnieID,
	})
	if code, _ := appelPaiement(t, app, http.MethodGet, "/api/courses/"+jeu.CourseID.String()+"/paiement", nil, nil); code != 404 {
		t.Fatalf("lecture par une autre compagnie : code %d, attendu 404", code)
	}
}

func TestPaiement_LaCompagnieLitSansLAdresseDePaiement(t *testing.T) {
	pool := testdb.Ouvrir(t)
	jeu, _, claims := decorPaiement(t, pool)
	ag := nouvelAgregateurFactice()
	appelPaiement(t, appPaiement(depsPaiement(pool, ag), claims), http.MethodPost,
		"/api/commandes/"+jeu.CourseID.String()+"/paiement", nil, nil)

	app := appPaiement(depsPaiement(pool, ag), &middleware.Claims{
		UtilisateurID: uuid.New(), Role: models.RoleCompagnie, CompagnieID: &jeu.CompagnieID,
	})
	code, etat := appelPaiement(t, app, http.MethodGet, "/api/courses/"+jeu.CourseID.String()+"/paiement", nil, nil)
	dernier, _ := etat["dernier"].(map[string]any)
	if code != 200 || dernier == nil || dernier["statut"] != "en_attente" {
		t.Fatalf("lecture compagnie : code %d, état %v", code, etat)
	}
	if _, present := dernier["url_paiement"]; present || etat["possible"] != false {
		t.Fatalf("la compagnie ne paie pas : ni adresse ni bouton attendus (%v)", etat)
	}
}

func TestPaiement_UneIssueNeSeReecritPas(t *testing.T) {
	pool := testdb.Ouvrir(t)
	jeu, _, claims := decorPaiement(t, pool)
	ag := nouvelAgregateurFactice()
	app := appPaiement(depsPaiement(pool, ag), claims)
	_, p := appelPaiement(t, app, http.MethodPost, "/api/commandes/"+jeu.CourseID.String()+"/paiement", nil, nil)
	ref, _ := p["reference"].(string)

	ctx := context.Background()
	if _, err := pool.Exec(ctx, `UPDATE paiements SET montant = 1 WHERE reference = $1`, ref); err == nil {
		t.Fatal("le montant d'un paiement a pu être modifié")
	}
	ag.poser(ref, paiements.Etat{Statut: paiements.Reussi, Montant: 1500, Devise: "XOF"})
	notifier(t, app, ag, ref, true)
	if _, err := pool.Exec(ctx, `UPDATE paiements SET statut = 'echoue' WHERE reference = $1`, ref); err == nil {
		t.Fatal("un paiement réussi a pu être réécrit en échec")
	}
}

func TestPaiement_LeRapprochementRattrapeEtExpire(t *testing.T) {
	pool := testdb.Ouvrir(t)
	ctx := context.Background()
	ag := nouvelAgregateurFactice()

	// Premier décor : la notification s'est perdue, l'agrégateur dit « réglé ».
	jeu, _, claims := decorPaiement(t, pool)
	_, p := appelPaiement(t, appPaiement(depsPaiement(pool, ag), claims), http.MethodPost,
		"/api/commandes/"+jeu.CourseID.String()+"/paiement", nil, nil)
	perdue, _ := p["reference"].(string)
	ag.poser(perdue, paiements.Etat{Statut: paiements.Reussi, Montant: 1500, Devise: "XOF"})

	// Second décor : page abandonnée depuis 40 minutes.
	jeu2, _, claims2 := decorPaiement(t, pool)
	app2 := appPaiement(depsPaiement(pool, ag), claims2)
	_, p = appelPaiement(t, app2, http.MethodPost, "/api/commandes/"+jeu2.CourseID.String()+"/paiement", nil, nil)
	abandonnee, _ := p["reference"].(string)

	_, _ = pool.Exec(ctx, `UPDATE paiements SET created_at = now() - interval '2 minutes' WHERE reference = $1`, perdue)
	_, _ = pool.Exec(ctx, `UPDATE paiements SET created_at = now() - interval '40 minutes' WHERE reference = $1`, abandonnee)

	if _, err := paiements.RapprocherEnAttente(ctx, pool, ag, 30*time.Minute); err != nil {
		t.Fatalf("rapprochement: %v", err)
	}
	if s := statutPaiement(t, pool, perdue); s != "reussi" {
		t.Fatalf("notification perdue : statut %q après rapprochement, attendu reussi", s)
	}
	if s := statutPaiement(t, pool, abandonnee); s != "expire" {
		t.Fatalf("page abandonnée : statut %q, attendu expire", s)
	}

	// Le client a payé à la dernière seconde : la confirmation tardive l'emporte.
	ag.poser(abandonnee, paiements.Etat{Statut: paiements.Reussi, Montant: 1500, Devise: "XOF"})
	if code := notifier(t, app2, ag, abandonnee, true); code != 200 {
		t.Fatalf("confirmation tardive : code %d", code)
	}
	if s := statutPaiement(t, pool, abandonnee); s != "reussi" {
		t.Fatalf("confirmation tardive : statut %q, attendu reussi", s)
	}
}
