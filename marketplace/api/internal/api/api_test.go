package api

// Tests d'intégration : vraie base Postgres, vraie pile HTTP (app.Test),
// le service de livraison remplacé par un faux qui enregistre ce qu'on lui demande. Les
// garanties (prix lus en base, accès admin) sont portées par le SQL et les
// routes : un faux dépôt ne les prouverait pas.
//
// Sans base, ils s'ignorent ; TOOLE_TESTS_INTEGRATION=1 rend l'absence fatale.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"toole-marketplace/internal/db"
	"toole-marketplace/internal/livraison"
	"toole-marketplace/internal/securite"
)

type fauxLivraison struct {
	mu      sync.Mutex
	prix    int
	refus   bool
	statut  string
	courses []livraison.DemandeCourse
}

func (f *fauxLivraison) Estimer(context.Context, livraison.Point, livraison.Point) (livraison.Estimation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.prix
	return livraison.Estimation{Disponible: true, Prix: &p}, nil
}

func (f *fauxLivraison) CreerCourse(_ context.Context, d livraison.DemandeCourse) (livraison.Course, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refus {
		return livraison.Course{}, &livraison.ErreurLivraison{Statut: 400, Message: "adresse refusée"}
	}
	f.courses = append(f.courses, d)
	return livraison.Course{ID: uuid.NewString(), Numero: "FY-2001", Statut: "en_attente"}, nil
}

func (f *fauxLivraison) LireCourse(context.Context, string) (livraison.Course, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return livraison.Course{Statut: f.statut}, nil
}
func (f *fauxLivraison) LienSuivi(context.Context, string) (string, error) {
	return "http://suivi.example/suivi/abc", nil
}
func (f *fauxLivraison) Annuler(context.Context, string) error { return nil }

func (f *fauxLivraison) nbCourses() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.courses)
}

// panneALaCreation : l'estimation répond, la création échoue — la panne au
// pire moment, quand l'acheteur a déjà validé.
type panneALaCreation struct{ *fauxLivraison }

func (p panneALaCreation) CreerCourse(context.Context, livraison.DemandeCourse) (livraison.Course, error) {
	return livraison.Course{}, errors.New("injoignable")
}

type env struct {
	t        *testing.T
	s        *Serveur
	f        *fauxLivraison
	app      *fiber.App
	boutique uuid.UUID
	pagne    uuid.UUID
	savon    uuid.UUID
	quartier uuid.UUID
}

func preparerEnv(t *testing.T) *env {
	t.Helper()
	url := os.Getenv("TOOLE_TEST_DATABASE_URL")
	if url == "" {
		url = "postgres://toole:toole_dev_password@127.0.0.1:55020/marketplace_test?sslmode=disable"
	}
	ctx := context.Background()
	pool, err := db.Ouvrir(ctx, url)
	if err != nil {
		if os.Getenv("TOOLE_TESTS_INTEGRATION") == "1" {
			t.Fatalf("base de test injoignable : %v", err)
		}
		t.Skipf("base de test absente (%v)", err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrer(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE sessions, comptes, lignes_commande, commandes,
		photos_articles, articles, boutiques, quartiers CASCADE`); err != nil {
		t.Fatal(err)
	}
	coffre, _ := securite.NouveauCoffre(strings.Repeat("ab", 32))
	f := &fauxLivraison{prix: 1000, statut: "en_attente"}
	s := &Serveur{DB: pool, Coffre: coffre, Livraison: f, Uploads: t.TempDir(),
		DureeSession: time.Hour, CORSOrigines: "http://localhost:5178"}
	e := &env{t: t, s: s, f: f, app: s.Application()}

	q := func(sql string, args ...any) uuid.UUID {
		var id uuid.UUID
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	e.boutique = q(`INSERT INTO boutiques (nom, adresse, latitude, longitude) VALUES
		('Chez Awa', 'Marché de Rood Woko', 12.3686, -1.5275) RETURNING id`)
	e.pagne = q(`INSERT INTO articles (boutique_id, nom, prix) VALUES ($1, 'Pagne wax', 7500) RETURNING id`, e.boutique)
	e.savon = q(`INSERT INTO articles (boutique_id, nom, prix) VALUES ($1, 'Savon karité', 500) RETURNING id`, e.boutique)
	e.quartier = q(`INSERT INTO quartiers (nom, latitude, longitude) VALUES ('Ouaga 2000', 12.3200, -1.5100) RETURNING id`)
	return e
}

func (e *env) appel(methode, chemin, jeton string, corps any) (int, map[string]any, string) {
	e.t.Helper()
	var lecteur io.Reader
	if corps != nil {
		b, _ := json.Marshal(corps)
		lecteur = bytes.NewReader(b)
	}
	req := httptest.NewRequest(methode, chemin, lecteur)
	req.Header.Set("Content-Type", "application/json")
	if jeton != "" {
		req.Header.Set("Authorization", "Bearer "+jeton)
	}
	resp, err := e.app.Test(req, 20000)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	brut, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(brut, &m)
	return resp.StatusCode, m, string(brut)
}

func (e *env) commande(extra map[string]any) map[string]any {
	c := map[string]any{
		"lignes": []map[string]any{
			{"article_id": e.pagne, "quantite": 2},
			{"article_id": e.savon, "quantite": 3},
		},
		"quartier_id": e.quartier,
		"nom":         "Awa Ouédraogo",
		"telephone":   "70 00 10 03",
		"adresse":     "Rue 15.12, porte bleue",
		"repere":      "derrière la pharmacie",
	}
	for k, v := range extra {
		c[k] = v
	}
	return c
}

func (e *env) connecterAdmin() string {
	e.t.Helper()
	h, _ := bcrypt.GenerateFromPassword([]byte("motdepasse123"), bcrypt.MinCost)
	e.s.DB.Exec(context.Background(), `INSERT INTO comptes (identifiant, nom, mot_de_passe, role)
		VALUES ('admin', 'Admin', $1, 'admin') ON CONFLICT DO NOTHING`, string(h))
	_, r, brut := e.appel("POST", "/api/admin/connexion", "",
		map[string]any{"identifiant": "admin", "mot_de_passe": "motdepasse123"})
	j, ok := r["jeton"].(string)
	if !ok {
		e.t.Fatalf("connexion admin : %s", brut)
	}
	return j
}

func TestCommande_CreeUneCourseLivraisonAvecLeTotalServeur(t *testing.T) {
	e := preparerEnv(t)
	// Le client glisse des prix et un total : ils doivent être ignorés.
	corps := e.commande(map[string]any{
		"lignes": []map[string]any{
			{"article_id": e.pagne, "quantite": 2, "prix": 1, "prix_unitaire": 1},
			{"article_id": e.savon, "quantite": 3, "prix": 1},
		},
		"total": 10, "frais_livraison": 0, "sous_total": 10,
	})
	code, rep, brut := e.appel("POST", "/api/commandes", "", corps)
	if code != 201 {
		t.Fatalf("commande refusée : %d %s", code, brut)
	}
	tot := rep["totaux"].(map[string]any)
	if tot["sous_total"].(float64) != 16500 || tot["frais_livraison"].(float64) != 1000 ||
		tot["total"].(float64) != 17500 {
		t.Fatalf("totaux non recalculés côté serveur : %v", tot)
	}
	if rep["statut"] != "en_attente" {
		t.Fatalf("la course de livraison aurait dû être créée : statut %v", rep["statut"])
	}
	if e.f.nbCourses() != 1 {
		t.Fatalf("%d courses de livraison, 1 attendue", e.f.nbCourses())
	}
	d := e.f.courses[0]
	if d.DestinataireTelephone != "+22670001003" {
		t.Errorf("numéro non normalisé pour la livraison : %q", d.DestinataireTelephone)
	}
	if !strings.Contains(d.Depart.Adresse, "Chez Awa") || d.Depart.Lat == nil {
		t.Errorf("le retrait doit être la boutique : %+v", d.Depart)
	}
	if !strings.Contains(d.Arrivee.Adresse, "Ouaga 2000") || d.Arrivee.Lat == nil {
		t.Errorf("l'arrivée doit porter le quartier et son point : %+v", d.Arrivee)
	}
	if !strings.Contains(d.Description, "17 500 FCFA") || !strings.Contains(d.Description, "TL-") {
		t.Errorf("le livreur doit voir le montant et le code : %q", d.Description)
	}
	var numero *string
	e.s.DB.QueryRow(context.Background(), `SELECT course_numero FROM commandes WHERE code = $1`,
		rep["code"]).Scan(&numero)
	if numero == nil || *numero != "FY-2001" {
		t.Errorf("la commande doit garder le numéro de course : %v", numero)
	}
}

func TestCommande_TotalAttenduDifferentRendConflit(t *testing.T) {
	e := preparerEnv(t)
	code, rep, _ := e.appel("POST", "/api/commandes", "", e.commande(map[string]any{"total_attendu": 16000}))
	if code != 409 || rep["totaux"] == nil {
		t.Fatalf("un total changé doit être montré, pas facturé : %d %v", code, rep)
	}
	if e.f.nbCourses() != 0 {
		t.Fatal("aucune course ne doit partir sur un total contesté")
	}
}

func TestCommande_LivraisonEnPanne_GardeePuisTransmiseUneSeuleFois(t *testing.T) {
	e := preparerEnv(t)
	e.s.Livraison = panneALaCreation{e.f}
	code, rep, brut := e.appel("POST", "/api/commandes", "", e.commande(nil))
	if code != 201 || rep["statut"] != "recue" {
		t.Fatalf("la commande doit être gardée malgré la panne : %d %s", code, brut)
	}
	e.s.Livraison = e.f
	e.s.Passe(context.Background())
	e.s.Passe(context.Background())
	if e.f.nbCourses() != 1 {
		t.Fatalf("rejeu : %d courses, 1 attendue", e.f.nbCourses())
	}
}

func TestCommande_RefusDefinitifMisAVerifier(t *testing.T) {
	e := preparerEnv(t)
	e.f.refus = true
	code, rep, _ := e.appel("POST", "/api/commandes", "", e.commande(nil))
	if code != 201 || rep["statut"] != "recue" {
		t.Fatalf("%d %v", code, rep)
	}
	var statut string
	e.s.DB.QueryRow(context.Background(), `SELECT statut FROM commandes WHERE code = $1`, rep["code"]).Scan(&statut)
	if statut != StatutAVerifier {
		t.Fatalf("un 4xx de la livraison ne doit pas être rejoué en boucle : %s", statut)
	}
}

func TestCommande_Refus(t *testing.T) {
	e := preparerEnv(t)
	ctx := context.Background()
	autre := uuid.New()
	e.s.DB.Exec(ctx, `INSERT INTO boutiques (id, nom, adresse) VALUES ($1, 'Autre', 'x')`, autre)
	var ailleurs uuid.UUID
	e.s.DB.QueryRow(ctx,
		`INSERT INTO articles (boutique_id, nom, prix) VALUES ($1, 'Ailleurs', 100) RETURNING id`, autre).Scan(&ailleurs)

	cas := map[string]map[string]any{
		"champ piège":       {"site_web": "http://spam"},
		"téléphone":         {"telephone": "123"},
		"sans localisation": {"quartier_id": nil},
		"deux boutiques": {"lignes": []map[string]any{
			{"article_id": e.pagne, "quantite": 1}, {"article_id": ailleurs, "quantite": 1}}},
		"nom trop long": {"nom": strings.Repeat("a", 121)},
	}
	for nom, extra := range cas {
		if code, _, _ := e.appel("POST", "/api/commandes", "", e.commande(extra)); code < 400 || code >= 500 {
			t.Errorf("%s : refus attendu, obtenu %d", nom, code)
		}
	}
	if e.f.nbCourses() != 0 {
		t.Fatal("une commande refusée a créé une course")
	}
}

func TestSuivi_NExposeNiNumeroNiAdresseNiNom(t *testing.T) {
	e := preparerEnv(t)
	_, rep, _ := e.appel("POST", "/api/commandes", "", e.commande(nil))
	jeton := rep["jeton_suivi"].(string)
	code, vue, brut := e.appel("GET", "/api/suivi/"+jeton, "", nil)
	if code != 200 || vue["total"].(float64) != 17500 {
		t.Fatalf("suivi : %d %s", code, brut)
	}
	for _, interdit := range []string{"70001003", "70 00 10 03", "+226", "Ouédraogo", "porte bleue", "pharmacie"} {
		if strings.Contains(brut, interdit) {
			t.Errorf("la page de suivi transférable contient %q", interdit)
		}
	}
	if code, _, _ := e.appel("GET", "/api/suivi/"+strings.Repeat("x", 22), "", nil); code != 404 {
		t.Errorf("jeton inconnu : %d", code)
	}
	// Retrouver : le code seul ne suffit pas.
	if code, _, _ := e.appel("POST", "/api/suivi/retrouver", "",
		map[string]any{"code": rep["code"], "telephone": "70009999"}); code != 404 {
		t.Errorf("le code avec un autre numéro ne doit rien ouvrir : %d", code)
	}
	if code, r, _ := e.appel("POST", "/api/suivi/retrouver", "",
		map[string]any{"code": rep["code"], "telephone": "+226 70001003"}); code != 200 || r["jeton_suivi"] != jeton {
		t.Errorf("code + bon numéro : %d %v", code, r)
	}
}

func TestSuivi_StatutSynchroniseAvecLaLivraison(t *testing.T) {
	e := preparerEnv(t)
	_, rep, _ := e.appel("POST", "/api/commandes", "", e.commande(nil))
	e.f.mu.Lock()
	e.f.statut = "en_route"
	e.f.mu.Unlock()
	e.s.DB.Exec(context.Background(), `UPDATE commandes SET updated_at = now() - interval '1 minute'`)
	_, vue, _ := e.appel("GET", "/api/suivi/"+rep["jeton_suivi"].(string), "", nil)
	if vue["statut"] != "en_route" || vue["url_suivi_direct"] == nil {
		t.Fatalf("le statut de la livraison doit remonter, avec le lien de suivi en direct : %v", vue)
	}
}

func TestAdmin_ToutesLesRoutesExigentUneSession(t *testing.T) {
	e := preparerEnv(t)
	routes := [][2]string{
		{"GET", "/api/admin/boutiques"}, {"POST", "/api/admin/boutiques"},
		{"PUT", "/api/admin/boutiques/" + e.boutique.String()},
		{"POST", "/api/admin/articles"}, {"DELETE", "/api/admin/articles/" + e.pagne.String()},
		{"GET", "/api/admin/commandes"}, {"GET", "/api/admin/quartiers"},
		{"POST", "/api/admin/articles/" + e.pagne.String() + "/photos"},
	}
	for _, r := range routes {
		for _, jeton := range []string{"", "jeton-invente-mais-assez-long-pour-passer"} {
			if code, _, _ := e.appel(r[0], r[1], jeton, map[string]any{}); code != 401 {
				t.Errorf("%s %s (jeton %q) : %d au lieu de 401", r[0], r[1], jeton, code)
			}
		}
	}
}

func TestAdmin_ConnexionDeconnexionEtRoleBoutiqueRefuse(t *testing.T) {
	e := preparerEnv(t)
	if code, _, _ := e.appel("POST", "/api/admin/connexion", "",
		map[string]any{"identifiant": "admin", "mot_de_passe": "mauvais"}); code != 401 {
		t.Fatalf("compte inconnu : %d", code)
	}
	jeton := e.connecterAdmin()
	if code, _, _ := e.appel("POST", "/api/admin/connexion", "",
		map[string]any{"identifiant": "admin", "mot_de_passe": "mauvais"}); code != 401 {
		t.Fatalf("mauvais mot de passe : %d", code)
	}
	if code, _, _ := e.appel("GET", "/api/admin/commandes", jeton, nil); code != 200 {
		t.Fatalf("admin connecté : %d", code)
	}

	// Le rôle « boutique » existe mais n'entre pas en V1.
	h, _ := bcrypt.GenerateFromPassword([]byte("motdepasse123"), bcrypt.MinCost)
	e.s.DB.Exec(context.Background(), `INSERT INTO comptes (identifiant, nom, mot_de_passe, role, boutique_id)
		VALUES ('awa', 'Awa', $1, 'boutique', $2)`, string(h), e.boutique)
	_, r, _ := e.appel("POST", "/api/admin/connexion", "",
		map[string]any{"identifiant": "awa", "mot_de_passe": "motdepasse123"})
	if code, _, _ := e.appel("GET", "/api/admin/commandes", r["jeton"].(string), nil); code != 403 {
		t.Fatalf("un compte boutique ne doit pas lire toutes les commandes : %d", code)
	}

	// Déconnexion : le jeton meurt côté serveur.
	e.appel("POST", "/api/admin/deconnexion", jeton, nil)
	if code, _, _ := e.appel("GET", "/api/admin/commandes", jeton, nil); code != 401 {
		t.Fatalf("jeton encore valable après déconnexion : %d", code)
	}
}

func TestAdmin_HistoriqueDesCommandesProtege(t *testing.T) {
	e := preparerEnv(t)
	jeton := e.connecterAdmin()
	e.appel("POST", "/api/commandes", "", e.commande(nil))
	if code, _, _ := e.appel("DELETE", "/api/admin/articles/"+e.pagne.String(), jeton, nil); code != 409 {
		t.Fatalf("supprimer un article commandé casserait l'historique : %d", code)
	}
	// Un prix modifié ne réécrit pas la commande passée.
	if code, _, brut := e.appel("PUT", "/api/admin/articles/"+e.pagne.String(), jeton,
		map[string]any{"nom": "Pagne wax", "prix": 9000}); code != 204 {
		t.Fatalf("modification : %d %s", code, brut)
	}
	var pu int
	e.s.DB.QueryRow(context.Background(),
		`SELECT prix_unitaire FROM lignes_commande WHERE article_id = $1`, e.pagne).Scan(&pu)
	if pu != 7500 {
		t.Fatalf("le prix d'une commande passée a changé : %d", pu)
	}
}
