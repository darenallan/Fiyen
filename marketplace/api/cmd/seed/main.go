// Commande seed : prépare la marketplace pour une démonstration.
//
//	go run ./cmd/seed                         compte admin + quartiers
//	go run ./cmd/seed -demo                   + une boutique de démonstration
//	go run ./cmd/seed -photos DOSSIER -boutique "Nom"
//	                                          importe chaque image du dossier
//	                                          comme un article de cette boutique
//	go run ./cmd/seed -catalogue FICHIER.json -photos DOSSIER
//	                                          boutique et articles décrits en JSON,
//	                                          quand les noms de fichiers ne disent
//	                                          rien (photos WhatsApp)
//
// Import des photos : le nom du fichier donne le nom de l'article, et un
// nombre à la fin donne le prix (« Pagne wax 7500.jpg »). Sans prix, l'article
// est créé **indisponible** à 1 FCFA : il n'apparaît pas commandable tant que
// l'admin n'a pas saisi le vrai prix — inventer un prix serait pire.
// Les photos passent par le même ré-encodage que l'envoi depuis l'admin.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"

	"toole-marketplace/internal/db"
	"toole-marketplace/internal/images"
	"toole-marketplace/internal/securite"
)

// Points centraux **approximatifs**, à ajuster dans l'admin. Ils ne servent
// qu'à mesurer une distance pour le barème de livraison.
var quartiers = []struct {
	nom      string
	lat, lon float64
}{
	{"Centre-ville (Rood Woko)", 12.3686, -1.5275},
	{"Cissin", 12.3330, -1.5450},
	{"Dapoya", 12.3780, -1.5320},
	{"Gounghin", 12.3660, -1.5530},
	{"Kalgondin", 12.3540, -1.4880},
	{"Ouaga 2000", 12.3200, -1.4900},
	{"Patte d'Oie", 12.3290, -1.5180},
	{"Pissy", 12.3420, -1.5730},
	{"Somgandé", 12.4100, -1.5050},
	{"Tampouy", 12.4020, -1.5550},
	{"Tanghin", 12.3960, -1.5150},
	{"Zogona", 12.3790, -1.4990},
}

func main() {
	_ = godotenv.Load()
	demo := flag.Bool("demo", false, "créer une boutique de démonstration")
	dossier := flag.String("photos", "", "dossier d'images à importer comme articles")
	nomBoutique := flag.String("boutique", "", "boutique qui reçoit les articles importés (créée si absente)")
	catalogue := flag.String("catalogue", "", "fichier JSON décrivant boutique et articles (photos lues dans -photos)")
	flag.Parse()

	ctx := context.Background()
	pool, err := db.Ouvrir(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	if err := db.Migrer(ctx, pool); err != nil {
		log.Fatal(err)
	}

	creerAdmin(ctx, pool)
	for _, q := range quartiers {
		_, err := pool.Exec(ctx, `INSERT INTO quartiers (nom, latitude, longitude) VALUES ($1,$2,$3)
			ON CONFLICT (nom) DO NOTHING`, q.nom, q.lat, q.lon)
		if err != nil {
			log.Fatal(err)
		}
	}
	fmt.Printf("%d quartiers en place\n", len(quartiers))

	if *demo {
		boutiqueDemo(ctx, pool)
	}
	if *catalogue != "" {
		if *dossier == "" {
			log.Fatal("-photos requis avec -catalogue")
		}
		importerCatalogue(ctx, pool, *catalogue, *dossier)
		return
	}
	if *dossier != "" {
		if *nomBoutique == "" {
			log.Fatal("-boutique requis avec -photos")
		}
		importer(ctx, pool, *dossier, *nomBoutique)
	}
}

func creerAdmin(ctx context.Context, pool *pgxpool.Pool) {
	var existe bool
	pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM comptes WHERE identifiant = 'admin')`).Scan(&existe)
	if existe {
		fmt.Println("compte admin déjà présent")
		return
	}
	mdp := os.Getenv("ADMIN_MOT_DE_PASSE")
	if mdp == "" {
		j, _ := securite.JetonAleatoire(9)
		mdp = j
	}
	h, err := bcrypt.GenerateFromPassword([]byte(mdp), bcrypt.DefaultCost)
	if err != nil {
		log.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO comptes (identifiant, nom, mot_de_passe, role)
		VALUES ('admin', 'Administrateur', $1, 'admin')`, string(h)); err != nil {
		log.Fatal(err)
	}
	// Affiché une seule fois, jamais journalisé ni stocké en clair.
	fmt.Printf("compte admin créé — identifiant : admin — mot de passe : %s\n", mdp)
}

func boutiqueID(ctx context.Context, pool *pgxpool.Pool, nom, adresse string, lat, lon float64, zone, desc string) string {
	var id string
	if err := pool.QueryRow(ctx, `SELECT id FROM boutiques WHERE nom = $1`, nom).Scan(&id); err == nil {
		return id
	}
	err := pool.QueryRow(ctx, `INSERT INTO boutiques (nom, description, adresse, latitude, longitude, zone)
		VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`, nom, desc, adresse, lat, lon, zone).Scan(&id)
	if err != nil {
		log.Fatal(err)
	}
	return id
}

func boutiqueDemo(ctx context.Context, pool *pgxpool.Pool) {
	id := boutiqueID(ctx, pool, "Boutique de démonstration", "Marché de Rood Woko, allée centrale",
		12.3686, -1.5275, "Centre-ville",
		"Boutique d'exemple pour la présentation. À désactiver avant la mise en service.")
	articles := []struct {
		nom  string
		prix int
	}{
		{"Pagne wax 6 yards", 7500},
		{"Savon au karité", 500},
		{"Sac de riz 5 kg", 4000},
	}
	for _, a := range articles {
		if _, err := pool.Exec(ctx, `INSERT INTO articles (boutique_id, nom, prix, description)
			SELECT $1, $2, $3, 'Article d''exemple.'
			WHERE NOT EXISTS (SELECT 1 FROM articles WHERE boutique_id = $1 AND nom = $2)`,
			id, a.nom, a.prix); err != nil {
			log.Fatal(err)
		}
	}
	fmt.Println("boutique de démonstration en place")
}

var prixFin = regexp.MustCompile(`[\s_-]+(\d{2,8})\s*(?:f|fcfa|cfa)?$`)

func importer(ctx context.Context, pool *pgxpool.Pool, dossier, nomBoutique string) {
	id := boutiqueID(ctx, pool, nomBoutique, "Adresse à compléter", 12.3686, -1.5275, "", "")
	uploads := os.Getenv("UPLOADS_DIR")
	if uploads == "" {
		uploads = "./uploads"
	}
	entrees, err := os.ReadDir(dossier)
	if err != nil {
		log.Fatal(err)
	}
	sort.Slice(entrees, func(i, j int) bool { return entrees[i].Name() < entrees[j].Name() })
	n, sansPrix := 0, 0
	for _, e := range entrees {
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if e.IsDir() || (ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".webp") {
			continue
		}
		donnees, err := os.ReadFile(filepath.Join(dossier, e.Name()))
		if err != nil {
			log.Printf("%s : %v", e.Name(), err)
			continue
		}
		fichier, err := images.Enregistrer(uploads, donnees)
		if err != nil {
			log.Printf("%s ignorée : %v", e.Name(), err)
			continue
		}
		base := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		prix, disponible := 1, false
		if m := prixFin.FindStringSubmatch(strings.ToLower(base)); m != nil {
			prix, _ = strconv.Atoi(m[1])
			disponible = prix > 0
			base = base[:len(base)-len(m[0])]
		} else {
			sansPrix++
		}
		nom := strings.TrimSpace(strings.NewReplacer("_", " ", "-", " ").Replace(base))
		if nom == "" {
			nom = "Article"
		}
		if r := []rune(nom); len(r) > 120 {
			nom = string(r[:120])
		}
		var aid string
		if err := pool.QueryRow(ctx, `INSERT INTO articles (boutique_id, nom, prix, disponible)
			VALUES ($1,$2,$3,$4) RETURNING id`, id, nom, max(prix, 1), disponible).Scan(&aid); err != nil {
			log.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO photos_articles (article_id, fichier) VALUES ($1,$2)`, aid, fichier); err != nil {
			log.Fatal(err)
		}
		n++
	}
	fmt.Printf("%d articles importés dans « %s »", n, nomBoutique)
	if sansPrix > 0 {
		fmt.Printf(" — %d sans prix, créés indisponibles : saisir leur prix dans l'admin", sansPrix)
	}
	fmt.Println()
}

// Catalogue décrit en JSON, pour des photos dont le nom de fichier ne dit
// rien. Un article déjà présent (même nom, même boutique) est laissé tel
// quel : relancer l'import ne crée pas de doublons. Un prix absent ou nul
// crée l'article indisponible, comme l'import par noms de fichiers.
type catalogueJSON struct {
	Boutique struct {
		Nom         string   `json:"nom"`
		Description string   `json:"description"`
		Adresse     string   `json:"adresse"`
		Repere      string   `json:"repere"`
		Zone        string   `json:"zone"`
		Latitude    *float64 `json:"latitude"`
		Longitude   *float64 `json:"longitude"`
	} `json:"boutique"`
	Articles []struct {
		Nom         string   `json:"nom"`
		Prix        int      `json:"prix"`
		Description string   `json:"description"`
		Photos      []string `json:"photos"`
	} `json:"articles"`
}

func importerCatalogue(ctx context.Context, pool *pgxpool.Pool, fichierJSON, dossier string) {
	brut, err := os.ReadFile(fichierJSON)
	if err != nil {
		log.Fatal(err)
	}
	var c catalogueJSON
	if err := json.Unmarshal(brut, &c); err != nil {
		log.Fatalf("%s : %v", fichierJSON, err)
	}
	b := c.Boutique
	if b.Nom == "" || b.Adresse == "" {
		log.Fatal("boutique.nom et boutique.adresse sont requis")
	}
	lat, lon := 12.3686, -1.5275 // centre-ville, à défaut de point connu
	if b.Latitude != nil && b.Longitude != nil {
		lat, lon = *b.Latitude, *b.Longitude
	}
	id := boutiqueID(ctx, pool, b.Nom, b.Adresse, lat, lon, b.Zone, b.Description)
	if b.Repere != "" {
		if _, err := pool.Exec(ctx, `UPDATE boutiques SET repere = $2 WHERE id = $1 AND repere = ''`, id, b.Repere); err != nil {
			log.Fatal(err)
		}
	}
	uploads := os.Getenv("UPLOADS_DIR")
	if uploads == "" {
		uploads = "./uploads"
	}
	crees, deja := 0, 0
	for _, a := range c.Articles {
		if a.Nom == "" {
			log.Fatal("article sans nom dans le catalogue")
		}
		if len(a.Photos) > 6 {
			log.Fatalf("%s : 6 photos au plus", a.Nom)
		}
		var existe bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM articles WHERE boutique_id = $1 AND nom = $2)`,
			id, a.Nom).Scan(&existe); err != nil {
			log.Fatal(err)
		}
		if existe {
			deja++
			continue
		}
		var aid string
		if err := pool.QueryRow(ctx, `INSERT INTO articles (boutique_id, nom, prix, description, disponible)
			VALUES ($1,$2,$3,$4,$5) RETURNING id`, id, a.Nom, max(a.Prix, 1), a.Description, a.Prix > 0).Scan(&aid); err != nil {
			log.Fatalf("%s : %v", a.Nom, err)
		}
		for i, p := range a.Photos {
			// Le chemin vient du fichier JSON : on n'en garde que le nom, pour
			// ne jamais lire hors du dossier indiqué.
			donnees, err := os.ReadFile(filepath.Join(dossier, filepath.Base(p)))
			if err != nil {
				log.Fatalf("%s : %v", a.Nom, err)
			}
			fichier, err := images.Enregistrer(uploads, donnees)
			if err != nil {
				log.Fatalf("%s, photo %s : %v", a.Nom, p, err)
			}
			if _, err := pool.Exec(ctx, `INSERT INTO photos_articles (article_id, fichier, ordre) VALUES ($1,$2,$3)`,
				aid, fichier, i); err != nil {
				log.Fatal(err)
			}
		}
		crees++
	}
	fmt.Printf("« %s » : %d articles créés, %d déjà présents\n", b.Nom, crees, deja)
}
