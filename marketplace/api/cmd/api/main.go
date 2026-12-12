// Commande api : démarre l'API Toolé.
//
// Configuration par variables d'environnement (voir .env.example). Aucun
// secret n'a de valeur par défaut : l'API refuse de démarrer sans eux.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"

	"toole-marketplace/internal/api"
	"toole-marketplace/internal/db"
	"toole-marketplace/internal/images"
	"toole-marketplace/internal/livraison"
	"toole-marketplace/internal/securite"
)

func env(cle, defaut string) string {
	if v := strings.TrimSpace(os.Getenv(cle)); v != "" {
		return v
	}
	return defaut
}

func requis(cle string) string {
	v := env(cle, "")
	if v == "" {
		log.Fatalf("%s manquant (voir .env.example)", cle)
	}
	return v
}

func main() {
	_ = godotenv.Load()
	ctx, arreter := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer arreter()

	pool, err := db.Ouvrir(ctx, requis("DATABASE_URL"))
	if err != nil {
		log.Fatalf("base de données injoignable : %v", err)
	}
	defer pool.Close()
	if err := db.Migrer(ctx, pool); err != nil {
		log.Fatalf("migrations : %v", err)
	}

	coffre, err := securite.NouveauCoffre(requis("CLE_TELEPHONE"))
	if err != nil {
		log.Fatal(err)
	}

	var rdb *redis.Client
	if addr := env("REDIS_ADDR", ""); addr != "" {
		// Render ne donne, pour sa base Key Value, qu'une URL redis://… ; en
		// local c'est un simple hôte:port.
		opts := &redis.Options{Addr: addr, Password: env("REDIS_PASSWORD", "")}
		if strings.HasPrefix(addr, "redis://") || strings.HasPrefix(addr, "rediss://") {
			if opts, err = redis.ParseURL(addr); err != nil {
				log.Fatalf("REDIS_ADDR illisible : %v", err)
			}
		}
		rdb = redis.NewClient(opts)
	} else {
		log.Print("REDIS_ADDR vide : limitation de débit désactivée")
	}

	var pont livraison.Livraison = livraison.NonConfigure{}
	if u := env("LIVRAISON_URL", ""); u != "" {
		pont = livraison.NouveauClient(strings.TrimRight(u, "/"),
			requis("LIVRAISON_TELEPHONE"), requis("LIVRAISON_MOT_DE_PASSE"))
	} else {
		log.Print("LIVRAISON_URL vide : aucune commande ne pourra être livrée")
	}

	heures, _ := strconv.Atoi(env("SESSION_DUREE_HEURES", "12"))
	if heures <= 0 {
		heures = 12
	}

	s := &api.Serveur{
		DB:             pool,
		Redis:          rdb,
		Coffre:         coffre,
		Livraison:      pont,
		DureeSession:   time.Duration(heures) * time.Hour,
		ProxyConfiance: env("PROXY_DE_CONFIANCE", "") == "1",
		CORSOrigines:   requis("CORS_ORIGINS"),
	}
	// Reprise unique des photos d'avant la migration 0002, si l'ancien dossier
	// est encore là (poste de développement). Sans dossier, rien à faire.
	if n, err := images.ImporterDossier(ctx, pool, env("UPLOADS_DIR", "./uploads")); err != nil {
		log.Fatalf("reprise des images : %v", err)
	} else if n > 0 {
		log.Printf("%d images reprises du dossier uploads en base", n)
	}

	go s.Boucle(ctx)

	app := s.Application()
	go func() {
		<-ctx.Done()
		_ = app.ShutdownWithTimeout(10 * time.Second)
	}()
	port := env("PORT", "8091")
	log.Printf("Toolé API sur :%s", port)
	if err := app.Listen(":" + port); err != nil {
		log.Fatal(err)
	}
}
