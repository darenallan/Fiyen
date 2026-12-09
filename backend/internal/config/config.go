package config

import (
	"fmt"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	Port              string
	DatabaseURL       string
	RedisAddr         string
	RedisPassword     string
	JWTSecret         string
	JWTDureeMinutes   int
	RefreshDureeJours int
	PurgeIntervalleH  int
	// TracesRetentionJours borne l'âge des positions conservées (voir
	// tracking.PurgerTraces). Une valeur <= 0 est refusée plus loin : elle
	// viderait la table.
	TracesRetentionJours int
	PositionTTLSecondes  int
	MasquageDureeHeures  int
	CORSOrigins          string
	// ExpoJetonAcces n'est nécessaire que si la sécurité push est activée sur
	// le tableau de bord EAS. Vide par défaut : Expo accepte les envois sans
	// authentification tant qu'elle ne l'est pas.
	ExpoJetonAcces string
	// URLPublique préfixe les liens de reçu partagés (voir
	// handlers.GenererLienRecu) : c'est cette adresse qui doit être jointe
	// depuis un téléphone quelconque, donc jamais localhost en production.
	URLPublique string
	// URLSuivi préfixe le lien de suivi en direct envoyé au destinataire
	// (`/suivi/:jeton`). C'est l'adresse d'app-client, pas celle de l'API :
	// la page a besoin de la carte Leaflet, que la page HTML du reçu n'embarque
	// volontairement pas.
	URLSuivi string
	// ProxyDeConfiance : l'API est derrière un proxy (Render) qui ajoute
	// l'adresse du client à X-Forwarded-For. À laisser faux quand l'API est
	// exposée directement — voir middleware.CleClient.
	ProxyDeConfiance bool
	// CleTelephone (64 caractères hex) : secret dont dérivent la clé de hachage
	// et la clé de chiffrement des numéros (voir util.ConfigurerTelephone).
	// La perdre rend introuvables tous les comptes : la sauvegarder hors du
	// serveur, comme la base.
	CleTelephone string
	// PaiementAgregateur nomme l'agrégateur mobile money branché. Vide : aucun,
	// et toute demande de paiement est refusée explicitement (voir le paquet
	// paiements). Une valeur inconnue empêche le démarrage.
	PaiementAgregateur string
	// PaiementExpirationMin : une page de paiement restée sans issue au-delà
	// passe en « expiré », ce qui permet d'en ouvrir une nouvelle.
	PaiementExpirationMin int
	// PaiementRapprochementS : intervalle de consultation des paiements
	// ouverts, filet sous les notifications perdues.
	PaiementRapprochementS int
	// URLEspacePartenaire : où l'agrégateur renvoie le payeur après paiement.
	URLEspacePartenaire string
}

// secretExemple est la valeur de .env.example. Elle est publique : un serveur
// qui la garde accepte des jetons forgés par n'importe qui.
const secretExemple = "changez-moi-en-production"

// longueurMinSecret : 32 octets, la taille de la sortie de HMAC-SHA256. En
// dessous, la clé devient la partie la plus faible de la signature.
const longueurMinSecret = 32

// ValiderSecretJWT refuse un secret trop court ou resté à la valeur d'exemple.
func ValiderSecretJWT(s string) error {
	if s == secretExemple {
		return fmt.Errorf("JWT_SECRET vaut encore la valeur d'exemple : générer un secret avec `openssl rand -hex 32`")
	}
	if len(s) < longueurMinSecret {
		return fmt.Errorf("JWT_SECRET trop court (%d caractères, %d minimum) : générer un secret avec `openssl rand -hex 32`",
			len(s), longueurMinSecret)
	}
	return nil
}

func Load() *Config {
	_ = godotenv.Load()

	// Refus au démarrage plutôt qu'en production silencieuse : avec un secret
	// faible, tout le contrôle d'accès repose sur un mot de passe devinable.
	if err := ValiderSecretJWT(mustEnv("JWT_SECRET")); err != nil {
		panic(err.Error())
	}

	return &Config{
		ProxyDeConfiance: os.Getenv("PROXY_DE_CONFIANCE") == "1",
		CleTelephone:     mustEnv("CLE_TELEPHONE"),
		Port:             getEnv("PORT", "8080"),
		DatabaseURL:      mustEnv("DATABASE_URL"),
		RedisAddr:        getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword:    getEnv("REDIS_PASSWORD", ""),
		JWTSecret:        mustEnv("JWT_SECRET"),
		JWTDureeMinutes:  getEnvInt("JWT_DUREE_MINUTES", 30),
		// 30 jours : un livreur qui travaille tous les jours ne ressaisit jamais
		// son mot de passe, et une session oubliée finit quand même par mourir.
		RefreshDureeJours: getEnvInt("REFRESH_DUREE_JOURS", 30),
		// La purge supprime des lignes vieilles de plus de 30 jours : une fois
		// par jour suffit largement, et un passage a lieu au démarrage.
		PurgeIntervalleH:     getEnvInt("PURGE_INTERVALLE_HEURES", 24),
		TracesRetentionJours: getEnvInt("TRACES_RETENTION_JOURS", 90),
		PositionTTLSecondes:  getEnvInt("POSITION_TTL_SECONDES", 30),
		MasquageDureeHeures:  getEnvInt("MASQUAGE_DUREE_HEURES", 4),
		CORSOrigins:          getEnv("CORS_ORIGINS", "http://localhost:5173,http://localhost:5174"),
		ExpoJetonAcces:       getEnv("EXPO_ACCESS_TOKEN", ""),
		// Le repli suppose l'API elle-même exposée sur cette adresse : c'est
		// elle qui rend la page HTML du reçu partagé (voir main.go), il n'y a
		// pas de front séparé à viser.
		URLPublique: getEnv("URL_PUBLIQUE", "http://localhost:8090"),
		URLSuivi:    getEnv("URL_SUIVI", "http://localhost:5176"),

		PaiementAgregateur:     getEnv("PAIEMENT_AGREGATEUR", ""),
		PaiementExpirationMin:  getEnvInt("PAIEMENT_EXPIRATION_MINUTES", 30),
		PaiementRapprochementS: getEnvInt("PAIEMENT_RAPPROCHEMENT_SECONDES", 120),
		URLEspacePartenaire:    getEnv("URL_ESPACE_PARTENAIRE", "http://localhost:5177"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		panic("variable d'environnement requise manquante: " + key)
	}
	return v
}

func getEnvInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}
