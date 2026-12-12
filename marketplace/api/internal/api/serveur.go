// Package api expose Toolé en HTTP : catalogue public, commande, suivi
// sans compte, et espace admin.
package api

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"toole-marketplace/internal/images"
	"toole-marketplace/internal/livraison"
	"toole-marketplace/internal/securite"
)

type Serveur struct {
	DB             *pgxpool.Pool
	Redis          *redis.Client
	Coffre         *securite.Coffre
	Livraison      livraison.Livraison
	DureeSession   time.Duration
	ProxyConfiance bool
	CORSOrigines   string
}

// Application monte toutes les routes. Ordre volontaire : les routes
// publiques d'abord, puis le groupe admin qui pose son middleware.
func (s *Serveur) Application() *fiber.App {
	app := fiber.New(fiber.Config{
		AppName:      "toole-marketplace",
		BodyLimit:    8 << 20, // photos ; les routes JSON sont bornées champ par champ
		ErrorHandler: gestionnaireErreurs,
		ReadTimeout:  20 * time.Second,
		WriteTimeout: 20 * time.Second,
	})
	app.Use(func(c *fiber.Ctx) error {
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("Referrer-Policy", "no-referrer")
		c.Set("X-Frame-Options", "DENY")
		return c.Next()
	})
	app.Use(cors.New(cors.Config{
		AllowOrigins: s.CORSOrigines,
		AllowHeaders: "Content-Type, Authorization",
		AllowMethods: "GET, POST, PUT, DELETE",
	}))

	// Sonde de VIE pour l'hébergeur : ne dépend de rien. Branchée sur
	// /health, une panne de Postgres ferait redémarrer l'API en boucle.
	app.Get("/health/live", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"statut": "ok"})
	})
	app.Get("/health", func(c *fiber.Ctx) error {
		ctx, annuler := context.WithTimeout(c.Context(), 2*time.Second)
		defer annuler()
		if err := s.DB.Ping(ctx); err != nil {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"postgres": "en panne"})
		}
		return c.JSON(fiber.Map{"statut": "ok"})
	})

	// Images : noms aléatoires, contenu ré-encodé, donc cache immuable.
	// Lues en base (voir internal/images) : le disque de l'hébergeur s'efface.
	app.Get("/uploads/:fichier", func(c *fiber.Ctx) error {
		b, err := images.Lire(c.Context(), s.DB, c.Params("fichier"))
		if errors.Is(err, images.ErrIntrouvable) {
			return fiber.NewError(fiber.StatusNotFound, "image introuvable")
		}
		if err != nil {
			return err
		}
		c.Set("Content-Type", "image/jpeg")
		c.Set("Cache-Control", "public, max-age=31536000, immutable")
		c.Set("X-Content-Type-Options", "nosniff")
		return c.Send(b)
	})

	pub := app.Group("/api")
	pub.Get("/boutiques", s.ListerBoutiques)
	pub.Get("/boutiques/:id", s.ObtenirBoutique)
	pub.Get("/articles/:id", s.ObtenirArticle)
	pub.Get("/recherche", s.limite("recherche", 60, time.Minute), s.Rechercher)
	pub.Get("/quartiers", s.ListerQuartiers)
	pub.Post("/panier/devis", s.limite("devis", 30, time.Minute), s.Devis)
	pub.Post("/commandes", s.limite("commande", 6, 10*time.Minute), s.Commander)
	pub.Get("/suivi/:jeton", s.limite("suivi", 60, time.Minute), s.Suivi)
	pub.Post("/suivi/retrouver", s.limite("retrouver", 10, 15*time.Minute), s.RetrouverCommande)

	pub.Post("/admin/connexion", s.limite("connexion", 10, 15*time.Minute), s.Connexion)

	adm := app.Group("/api/admin", s.sessionRequise, s.roleRequis("admin"))
	adm.Post("/deconnexion", s.Deconnexion)
	adm.Get("/moi", s.Moi)
	adm.Get("/boutiques", s.AdminListerBoutiques)
	adm.Post("/boutiques", s.AdminCreerBoutique)
	adm.Put("/boutiques/:id", s.AdminModifierBoutique)
	adm.Post("/boutiques/:id/logo", s.AdminLogo)
	adm.Get("/boutiques/:id/articles", s.AdminListerArticles)
	adm.Post("/articles", s.AdminCreerArticle)
	adm.Put("/articles/:id", s.AdminModifierArticle)
	adm.Delete("/articles/:id", s.AdminSupprimerArticle)
	adm.Post("/articles/:id/photos", s.AdminAjouterPhoto)
	adm.Delete("/photos/:id", s.AdminSupprimerPhoto)
	adm.Get("/commandes", s.AdminListerCommandes)
	adm.Get("/commandes/:id", s.AdminObtenirCommande)
	adm.Post("/commandes/:id/transmettre", s.AdminTransmettre)
	adm.Post("/commandes/:id/annuler", s.AdminAnnuler)
	adm.Get("/quartiers", s.AdminListerQuartiers)
	adm.Post("/quartiers", s.AdminCreerQuartier)
	adm.Put("/quartiers/:id", s.AdminModifierQuartier)

	return app
}

// gestionnaireErreurs : les messages des fiber.Error sont écrits pour
// l'utilisateur ; toute autre erreur est journalisée et rendue muette — un
// message de pgx contient l'utilisateur et l'hôte de la base.
func gestionnaireErreurs(c *fiber.Ctx, err error) error {
	var fe *fiber.Error
	if errors.As(err, &fe) {
		return c.Status(fe.Code).JSON(fiber.Map{"error": fe.Message})
	}
	log.Printf("erreur %s %s : %v", c.Method(), c.Route().Path, err)
	return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "erreur interne"})
}

// ipClient : derrière le proxy de Render, l'entrée la plus à droite de
// X-Forwarded-For est celle que le proxy a ajoutée — les autres sont
// fournies par le client et donc falsifiables.
func (s *Serveur) ipClient(c *fiber.Ctx) string {
	if s.ProxyConfiance {
		if xff := c.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	return c.IP()
}

// limite compte dans Redis (commun à toutes les instances), par IP et par
// route. Si Redis tombe, on laisse passer : bloquer toutes les commandes
// parce que le compteur est indisponible serait pire que le spam.
func (s *Serveur) limite(nom string, max int64, fenetre time.Duration) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if !s.compter(c.Context(), "ip:"+nom+":"+s.ipClient(c), max, fenetre) {
			c.Set("Retry-After", "60")
			return fiber.NewError(fiber.StatusTooManyRequests, "trop de demandes, réessayez dans un moment")
		}
		return c.Next()
	}
}

// compter rend false si la clé a dépassé `max` dans la fenêtre.
func (s *Serveur) compter(ctx context.Context, cle string, max int64, fenetre time.Duration) bool {
	if s.Redis == nil {
		return true
	}
	cle = "marche:lim:" + cle
	n, err := s.Redis.Incr(ctx, cle).Result()
	if err != nil {
		log.Printf("limiteur indisponible : %v", err)
		return true
	}
	if n == 1 {
		s.Redis.Expire(ctx, cle, fenetre)
	}
	return n <= max
}
