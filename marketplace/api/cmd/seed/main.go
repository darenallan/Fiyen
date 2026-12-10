// Commande seed : prépare la marketplace pour une démonstration.
//
//	go run ./cmd/seed                         compte admin + quartiers
//	go run ./cmd/seed -demo                   + une boutique de démonstration
//	go run ./cmd/seed -photos DOSSIER -boutique "Nom"
//	                                          importe chaque image du dossier
//	                                          comme un article de cette boutique
//
// Import des photos : le nom du fichier donne le nom de l'article, et un
// nombre à la fin donne le prix (« Pagne wax 7500.jpg »). Sans prix, l'article
// est créé **indisponible** à 1 FCFA : il n'apparaît pas commandable tant que
// l'admin n'a pas saisi le vrai prix — inventer un prix serait pire.
// Les photos passent par le même ré-encodage que l'envoi depuis l'admin.
package main

import (
	"context"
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
