package main

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/gofiber/websocket/v2"

	"toole-backend/internal/auth"
	"toole-backend/internal/config"
	"toole-backend/internal/database"
	"toole-backend/internal/handlers"
	"toole-backend/internal/middleware"
	"toole-backend/internal/models"
	"toole-backend/internal/notifications"
	"toole-backend/internal/paiements"
	"toole-backend/internal/tracking"
	"toole-backend/internal/util"
)

func main() {
	cfg := config.Load()

	// Avant toute requête : sans clé, hacher un numéro panique plutôt que de
	// retomber sur un hash sans secret.
	if err := util.ConfigurerTelephoneHex(cfg.CleTelephone); err != nil {
		log.Fatalf("CLE_TELEPHONE : %v", err)
	}

	ctx := context.Background()

	pool, err := database.NewPostgresPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connexion PostgreSQL échouée: %v", err)
	}
	defer pool.Close()

	rdb, err := database.NewRedisClient(ctx, cfg.RedisAddr, cfg.RedisPassword)
	if err != nil {
		log.Fatalf("connexion Redis échouée: %v", err)
	}
	defer rdb.Close()

	deps := &handlers.Deps{
		DB:     pool,
		Redis:  rdb,
		Config: cfg,
		// Expo n'exige aucune configuration pour envoyer : le jeton d'accès
		// ne sert que si la sécurité push est activée côté EAS.
		Notifications: notifications.NouvelEnvoyeurExpo(cfg.ExpoJetonAcces),
		Paiements:     choisirAgregateur(cfg.PaiementAgregateur),
	}

	app := fiber.New(fiber.Config{
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			var e *fiber.Error
			if errors.As(err, &e) {
				// Message choisi par un handler : il est fait pour être lu.
				return c.Status(e.Code).JSON(fiber.Map{"erreur": e.Message})
			}
			// Erreur imprévue : son texte peut contenir une requête SQL, un
			// hôte ou un utilisateur de base. Il reste dans les journaux.
			log.Printf("erreur interne %s %s : %v", c.Method(), c.Path(), err)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"erreur": "erreur interne"})
		},
	})

	// Un limiteur par usage, compté par appelant et partagé entre instances via
	// Redis. Le nom sépare les compteurs : sans lui, les tentatives de login et
	// les renouvellements d'un même client se cumuleraient.
	limite := func(nom string, max int) fiber.Handler {
		return middleware.Limite(rdb, cfg.ProxyDeConfiance, nom, max)
	}

	app.Use(recover.New())
	app.Use(logger.New())
	app.Use(cors.New(cors.Config{
		AllowOrigins: cfg.CORSOrigins,
		AllowHeaders: "Origin, Content-Type, Accept, Authorization",
		// DELETE compris : l'annulation d'une invitation et l'oubli d'un jeton
		// de notification passent par lui. Une méthode absente d'ici est
		// bloquée par le navigateur au pré-vol, sans que le serveur voie rien
		// — le genre de panne qui ne se lit que dans la console du client.
		AllowMethods: "GET, POST, PATCH, DELETE, OPTIONS",
	}))

	// --- Auth publique (rate limitée) ---
	authGroup := app.Group("/api/auth", limite("auth", 10))
	authGroup.Post("/register-compagnie", deps.RegisterCompagnie)
	authGroup.Post("/register-destinataire", deps.RegisterDestinataire)
	authGroup.Post("/login", deps.Login)
	// Inscription d'un particulier depuis le lien public d'une compagnie. Le
	// handler vérifie que le lien existe et qu'il est ouvert.
	authGroup.Post("/register-particulier", deps.RegisterParticulier)

	// Résolution du lien public d'une compagnie (`/c/:code` côté front). Un
	// code inconnu et un lien fermé rendent le même 404.
	app.Get("/api/public/compagnies/:code", limite("public", 60), deps.ObtenirCompagniePublique)

	// État d'une course derrière un lien de suivi (`/suivi/:jeton`). Déclarée
	// **avant** `app.Group("/api", AuthRequis)` : ce groupe pose son middleware
	// sur tout le préfixe `/api`, et une route publique déclarée après lui
	// recevrait un 401. Plafond plus large que le reçu : la page se rafraîchit
	// toutes les 20 s, et derrière le NAT d'un opérateur mobile plusieurs
	// destinataires partagent une même adresse.
	app.Get("/api/public/suivi/:jeton", limite("suivi", 120), deps.ObtenirSuiviPublic)

	// Notification de l'agrégateur de paiement. Publique par nature, déclarée
	// avant le groupe authentifié pour la même raison que le suivi. Elle ne
	// marque rien « payé » à elle seule : voir handlers.NotificationPaiement.
	// Plafond large : l'agrégateur notifie depuis quelques adresses seulement,
	// toutes les compagnies confondues.
	app.Post("/api/public/paiements/notification", limite("paiement", 600), deps.NotificationPaiement)

	// Le renouvellement a sa propre limite, plus haute : il n'y a rien à
	// deviner sur un jeton de 256 bits d'aléa, alors qu'un opérateur mobile
	// burkinabè fait sortir beaucoup d'abonnés derrière la même IP. Une limite
	// calquée sur celle du login déconnecterait des utilisateurs légitimes.
	refreshLimiter := limite("refresh", 60)
	app.Post("/api/auth/refresh", refreshLimiter, deps.Refresh)
	app.Post("/api/auth/deconnexion", refreshLimiter, deps.Deconnexion)

	// Activation d'un collaborateur invité : nécessairement publique, l'invité
	// n'ayant pas encore de compte. Le code à 6 chiffres tient lieu de preuve,
	// d'où une limite plus serrée que le login — c'est le seul endroit du
	// système où un secret court est accepté.
	authGroup.Post("/activer-collaborateur",
		limite("activation", 5),
		deps.ActiverCollaborateur,
	)

	// --- API authentifiée ---
	api := app.Group("/api", middleware.AuthRequis(cfg.JWTSecret))

	livreursGroup := api.Group("/livreurs")
	livreursGroup.Post("/", middleware.RolesRequis(models.RoleCompagnie), deps.CreerLivreur)
	livreursGroup.Get("/", middleware.RolesRequis(models.RoleCompagnie), deps.ListerLivreurs)
	livreursGroup.Get("/me", middleware.RolesRequis(models.RoleLivreur), deps.ObtenirMonProfilLivreur)
	livreursGroup.Patch("/me/statut", middleware.RolesRequis(models.RoleLivreur), deps.MettreAJourStatutLivreur)

	// Dépôt de positions par lots, utilisé par l'app mobile dont la tâche
	// d'arrière-plan ne peut pas tenir un WebSocket ouvert. Limite calibrée
	// large : un livreur dépose normalement un lot toutes les ~15 s, mais
	// rattrape parfois plusieurs lots d'affilée au retour du réseau.
	livreursGroup.Post("/me/positions",
		middleware.RolesRequis(models.RoleLivreur),
		limite("positions", 120),
		deps.DeposerPositions,
	)

	coursesGroup := api.Group("/courses")
	coursesGroup.Post("/", middleware.RolesRequis(models.RoleCompagnie, models.RoleDestinataire), deps.CreerCourse)
	coursesGroup.Get("/", middleware.RolesRequis(models.RoleCompagnie), deps.ListerCourses)
	// déclaré avant /:id, sinon "mes-courses" serait capturé comme identifiant
	coursesGroup.Get("/mes-courses", middleware.RolesRequis(models.RoleLivreur, models.RoleDestinataire), deps.ListerMesCourses)
	coursesGroup.Get("/:id", deps.ObtenirCourse)
	coursesGroup.Get("/:id/masquage", middleware.RolesRequis(models.RoleLivreur, models.RoleDestinataire), deps.ObtenirSessionMasquage)
	coursesGroup.Patch("/:id/assigner", middleware.RolesRequis(models.RoleCompagnie), deps.AssignerCourse)
	// Cycle de vie côté compagnie (`handlers/cycle_de_vie.go`). Le livreur, lui,
	// déclare un échec par PATCH /:id/statut ; il n'annule ni ne se retire.
	coursesGroup.Post("/:id/annuler", middleware.RolesRequis(models.RoleCompagnie), deps.AnnulerCourseCompagnie)
	coursesGroup.Post("/:id/echec", middleware.RolesRequis(models.RoleCompagnie), deps.DeclarerEchecCompagnie)
	coursesGroup.Post("/:id/retirer-livreur", middleware.RolesRequis(models.RoleCompagnie), deps.RetirerLivreur)
	coursesGroup.Patch("/:id/statut", middleware.RolesRequis(models.RoleLivreur), deps.MettreAJourStatutCourse)
	// Le reçu de la compagnie porte le nom du livreur ; celui du partenaire
	// non — la garantie de masquage vaut aussi sur papier.
	coursesGroup.Get("/:id/recu", middleware.RolesRequis(models.RoleCompagnie), deps.RecuCourse)
	coursesGroup.Get("/:id/paiement", middleware.RolesRequis(models.RoleCompagnie), deps.ObtenirPaiementCourse)
	coursesGroup.Post("/:id/lien-partage", middleware.RolesRequis(models.RoleCompagnie), deps.GenererLienRecuCourse)
	coursesGroup.Get("/:id/trajet", middleware.RolesRequis(models.RoleCompagnie), deps.TrajetCourse)

	// Preuve de livraison. Le dépôt est réservé au livreur assigné ; la lecture
	// est ouverte aux quatre parties de la course, chacune vérifiée en base par
	// le handler — d'où l'absence de RolesRequis ici.
	//
	// Limite propre : une preuve part avec une image, et l'app rejoue sa file
	// après une coupure. La limite du dépôt de positions serait trop serrée,
	// celle du login absurde.
	coursesGroup.Post("/:id/preuve",
		middleware.RolesRequis(models.RoleLivreur),
		limite("preuve", 30),
		deps.DeposerPreuve,
	)
	coursesGroup.Get("/:id/preuve", deps.LirePreuve)
	coursesGroup.Get("/:id/preuve/media", deps.LireMediaPreuve)
	// Poids constaté au retrait. Le handler vérifie que la course appartient à
	// la compagnie, ou qu'elle est assignée au livreur appelant.
	coursesGroup.Patch("/:id/poids",
		middleware.RolesRequis(models.RoleCompagnie, models.RoleLivreur),
		deps.CorrigerPoids,
	)

	// --- Partenaires et collaborateurs ---
	//
	// Deux entrées pour les mêmes actions, selon qui agit : la compagnie passe
	// par /partenaires/:id/... et désigne l'entreprise, le partenaire par
	// /mon-partenaire/... et n'a pas à connaître son propre identifiant. Le
	// rattachement est revérifié en base dans les deux cas.
	partenairesGroup := api.Group("/partenaires", middleware.RolesRequis(models.RoleCompagnie))
	partenairesGroup.Post("/", deps.CreerPartenaire)
	partenairesGroup.Get("/", deps.ListerPartenaires)
	partenairesGroup.Patch("/:id", deps.MajPartenaire)
	partenairesGroup.Get("/:id/collaborateurs", deps.ListerCollaborateurs)
	partenairesGroup.Post("/:id/collaborateurs", deps.InviterCollaborateur)
	partenairesGroup.Patch("/:id/collaborateurs/:collaborateurId", deps.MajCollaborateur)
	partenairesGroup.Delete("/:id/invitations/:invitationId", deps.AnnulerInvitation)
	// Prix au kilo propre à un partenaire (rattachement revérifié par
	// partenaireVise).
	partenairesGroup.Get("/:id/tarif", deps.ObtenirTarifPartenaire)
	partenairesGroup.Post("/:id/tarif", deps.PublierTarifPartenaire)

	// Le collaborateur lit la fiche de son entreprise mais ne gère pas ses
	// comptes : c'est la seule chose qui le distingue du compte partenaire.
	api.Get("/mon-partenaire",
		middleware.RolesRequis(models.RolePartenaire, models.RoleCollaborateur),
		deps.MonPartenaire,
	)

	// Lecture ouverte au collaborateur : il doit pouvoir constater ce que son
	// entreprise a reglé. L'ecriture reste au compte principal — un
	// collaborateur qui couperait les notifications rendrait ses collegues
	// sourds sans qu'ils l'aient demande.
	api.Get("/mon-partenaire/notifications",
		middleware.RolesRequis(models.RolePartenaire, models.RoleCollaborateur),
		deps.ListerPreferencesNotification,
	)

	monPartenaire := api.Group("/mon-partenaire", middleware.RolesRequis(models.RolePartenaire))
	monPartenaire.Patch("/notifications", deps.MajPreferenceNotification)
	monPartenaire.Get("/collaborateurs", deps.ListerCollaborateurs)
	monPartenaire.Post("/collaborateurs", deps.InviterCollaborateur)
	monPartenaire.Patch("/collaborateurs/:collaborateurId", deps.MajCollaborateur)
	monPartenaire.Delete("/invitations/:invitationId", deps.AnnulerInvitation)

	// --- Commande en autonomie ---
	//
	// Groupe distinct de /courses : ce que voit un partenaire de sa commande
	// n'est pas ce que voit la compagnie, et mélanger les deux dans un même
	// handler ferait dépendre le contenu d'un `switch` sur le rôle — la porte
	// ouverte à une fuite le jour où un cas manque.
	commandes := api.Group("/commandes",
		middleware.RolesRequis(models.RolePartenaire, models.RoleCollaborateur))
	commandes.Post("/", deps.CreerCoursePartenaire)
	commandes.Get("/", deps.ListerCoursesPartenaire)
	// déclarés avant /:id, sinon "carnet" ou "estimation" seraient capturés
	// comme identifiant
	commandes.Get("/carnet", deps.CarnetDestinataires)
	commandes.Get("/estimation", deps.EstimerCommande)
	commandes.Get("/:id", deps.ObtenirCoursePartenaire)
	commandes.Get("/:id/recu", deps.RecuCommande)
	commandes.Post("/:id/lien-partage", deps.GenererLienRecuCommande)
	commandes.Get("/:id/trajet", deps.TrajetCommande)
	commandes.Get("/:id/paiement", deps.ObtenirPaiementCommande)
	commandes.Post("/:id/paiement", limite("paiement-initiation", 20), deps.InitierPaiementCommande)
	commandes.Post("/:id/annuler", deps.AnnulerCoursePartenaire)

	// La file des commandes entrantes vit sous /dashboard et non à la racine :
	// `Group("/commandes")` filtre par **préfixe de chaîne**, pas par segment,
	// et capturerait donc aussi « /commandes-entrantes » — que son middleware
	// réserverait alors aux partenaires, refusant la compagnie chez elle.

	// --- Notifications ---
	//
	// Ouvert à tous les rôles authentifiés : le livreur en a besoin en premier,
	// mais un partenaire voudra suivre ses commandes de la même façon.
	api.Post("/notifications/jeton", deps.EnregistrerJetonPush)
	api.Delete("/notifications/jeton", deps.OublierJetonPush)

	dashboardGroup := api.Group("/dashboard", middleware.RolesRequis(models.RoleCompagnie))
	dashboardGroup.Get("/commandes-entrantes", deps.CommandesEntrantes)
	dashboardGroup.Get("/stats", deps.StatsDashboard)
	dashboardGroup.Get("/config-tarifaire", deps.ObtenirConfigTarifaire)
	// Barème de livraison de la compagnie (ce que paie le partenaire), à ne
	// pas confondre avec config-tarifaire (ce que la compagnie paie à Toolé).
	dashboardGroup.Get("/bareme", deps.ObtenirBareme)
	dashboardGroup.Post("/bareme", deps.PublierBareme)
	dashboardGroup.Post("/bareme/apercu", deps.ApercuBareme)
	dashboardGroup.Get("/statistiques", deps.Statistiques)
	dashboardGroup.Get("/statistiques/export", deps.ExporterStatistiques)
	// Ouverture et code du lien public de commande pour les particuliers.
	dashboardGroup.Get("/commande-publique", deps.ObtenirCommandePublique)
	dashboardGroup.Patch("/commande-publique", deps.MajCommandePublique)

	api.Get("/destinataires/recherche", middleware.RolesRequis(models.RoleCompagnie), deps.RechercherDestinataireParTelephone)

	// Canal masqué : réservé aux deux extrémités de la course. La compagnie
	// elle-même n'y a pas accès — elle gère la course, pas la conversation.
	api.Get("/masquage/:sessionId/messages",
		middleware.RolesRequis(models.RoleLivreur, models.RoleDestinataire),
		deps.ListerMessagesMasques,
	)

	// --- Tracking temps réel (WebSocket, rate limitée sur le handshake) ---
	wsLimiter := limite("ws", 30)

	upgradeSeulement := func(c *fiber.Ctx) error {
		if websocket.IsWebSocketUpgrade(c) {
			return c.Next()
		}
		return fiber.ErrUpgradeRequired
	}

	app.Get("/ws/livreur/position",
		wsLimiter,
		middleware.AuthRequisWS(cfg.JWTSecret),
		upgradeSeulement,
		websocket.New(deps.LivreurPositionWS),
	)

	app.Get("/ws/courses/:id/position",
		wsLimiter,
		middleware.AuthRequisWS(cfg.JWTSecret),
		upgradeSeulement,
		websocket.New(deps.CoursePositionWS),
	)

	app.Get("/ws/compagnie/flotte",
		wsLimiter,
		middleware.AuthRequisWS(cfg.JWTSecret),
		upgradeSeulement,
		websocket.New(deps.FlotteWS),
	)

	// Le partenaire suit ses commandes en direct. Complete le rafraichissement
	// a 20 s plutot que de le remplacer : sur un reseau qui vacille, la socket
	// tombe et c'est le sondage qui rattrape.
	app.Get("/ws/partenaire/evenements",
		wsLimiter,
		middleware.AuthRequisWS(cfg.JWTSecret),
		upgradeSeulement,
		websocket.New(deps.EvenementsPartenaireWS),
	)

	app.Get("/ws/masquage/:sessionId",
		wsLimiter,
		middleware.AuthRequisWS(cfg.JWTSecret),
		upgradeSeulement,
		websocket.New(deps.MasquageWS),
	)

	// --- Reçu partagé (public, sans authentification) ---
	//
	// Le destinataire n'a pas de compte : ce que la garantie de masquage exige
	// ici, aucun rôle ne peut la faire respecter, donc le handler applique
	// systématiquement la même restriction que le reçu du partenaire.
	// Limite large mais présente : la protection tient à l'entropie du jeton
	// (256 bits), pas à ce plafond, qui n'est qu'une hygiène de base contre le
	// bourrinage.
	lienPartageLimiter := limite("lien-partage", 60)
	app.Get("/r/:jeton", lienPartageLimiter, deps.RecuPartage)
	app.Get("/r/:jeton/preuve/media", lienPartageLimiter, deps.MediaPreuvePartage)

	// --- Suivi en direct par lien (public, même jeton que le reçu) ---
	//
	// Lu par la page `/suivi/:jeton` d'app-client. La lecture JSON est déclarée
	// plus haut, avant le groupe `/api` authentifié (voir là-bas).
	app.Get("/ws/public/suivi/:jeton",
		wsLimiter,
		deps.JetonSuiviValide,
		upgradeSeulement,
		websocket.New(deps.SuiviPublicWS),
	)

	// Deux points de contrôle, aux conséquences distinctes :
	//   /health       interroge Postgres et Redis → sonde de *readiness*
	//   /health/live  répond tant que le processus tourne → sonde de *liveness*
	// Les confondre ferait redémarrer le service quand la base tombe, ce qui
	// ne répare rien et ajoute une panne à la panne.
	app.Get("/health", deps.Sante)
	app.Get("/health/live", deps.Vivant)

	// Ménage des sessions expirées. Lancé en arrière-plan : `auth.Purger` était
	// écrit et n'était appelé nulle part, donc `sessions_refresh` grossissait
	// indéfiniment. Le contexte permet de couper la boucle à l'arrêt.
	ctxFond, arreterFond := context.WithCancel(context.Background())
	defer arreterFond()
	go auth.PurgerPeriodiquement(
		ctxFond, pool,
		time.Duration(cfg.PurgeIntervalleH)*time.Hour,
		log.Default(),
	)

	// Rétention des traces de position : ~7 000 lignes par livreur et par jour,
	// sans purge la base grossit sans fin. Même intervalle que la purge des
	// sessions — deux ménages, un seul réglage.
	go tracking.PurgerTracesPeriodiquement(
		ctxFond, pool,
		time.Duration(cfg.TracesRetentionJours)*24*time.Hour,
		time.Duration(cfg.PurgeIntervalleH)*time.Hour,
		log.Default(),
	)

	// Rapprochement des paiements ouverts : rattrape toute notification
	// perdue. Ne tourne pas sans agrégateur.
	go paiements.RapprocherPeriodiquement(
		ctxFond, pool, deps.Paiements,
		time.Duration(cfg.PaiementRapprochementS)*time.Second,
		time.Duration(cfg.PaiementExpirationMin)*time.Minute,
		log.Default(),
	)

	log.Fatal(app.Listen(":" + cfg.Port))
}

// choisirAgregateur traduit PAIEMENT_AGREGATEUR. Aucun agrégateur n'est encore
// branché : le choix commercial n'est pas fait, et le format de notification de
// chacun se lit dans sa documentation de marchand. Une valeur inconnue arrête
// le démarrage — un serveur qui croirait encaisser sans rien encaisser serait
// pire qu'un serveur qui refuse de démarrer.
func choisirAgregateur(nom string) paiements.Agregateur {
	switch nom {
	case "":
		return paiements.NonConfigure{}
	default:
		log.Fatalf("PAIEMENT_AGREGATEUR=%q : agrégateur inconnu (aucun n'est encore branché)", nom)
		return nil
	}
}
