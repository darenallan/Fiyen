package middleware

import (
	"context"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/redis/go-redis/v9"
)

// CleClient identifie l'appelant pour le rate limiting.
//
// Derrière un proxy (Render), l'adresse de la connexion est celle du proxy :
// la prendre telle quelle ferait partager **un seul** compteur à tous les
// utilisateurs, et dix connexions par minute suffiraient à bloquer la
// plateforme entière.
//
// On lit alors `X-Forwarded-For`, mais son entrée la plus à **droite** : c'est
// celle qu'ajoute le proxy de confiance. Les entrées de gauche viennent du
// client lui-même, qui pourrait en inventer une nouvelle à chaque requête pour
// échapper à la limite.
//
// `confianceProxy` doit rester faux quand l'API est exposée directement : un
// en-tête que personne ne réécrit est entièrement entre les mains du client.
func CleClient(confianceProxy bool) func(*fiber.Ctx) string {
	return func(c *fiber.Ctx) string {
		if confianceProxy {
			if ip := derniereAdresse(c.Get(fiber.HeaderXForwardedFor)); ip != "" {
				return ip
			}
		}
		return c.IP()
	}
}

// derniereAdresse rend la dernière adresse IP valide d'un X-Forwarded-For, ou
// une chaîne vide s'il n'y en a pas.
func derniereAdresse(entete string) string {
	morceaux := strings.Split(entete, ",")
	for i := len(morceaux) - 1; i >= 0; i-- {
		candidat := strings.TrimSpace(morceaux[i])
		if net.ParseIP(candidat) != nil {
			return candidat
		}
	}
	return ""
}

// delaiRedisLimite borne chaque aller-retour du limiteur. Au-delà, le
// limiteur considère le compteur comme vide : une lenteur de Redis ne doit pas
// ralentir toutes les requêtes de l'API.
const delaiRedisLimite = 300 * time.Millisecond

// StockageRedis porte les compteurs du rate limiting dans Redis.
//
// En mémoire, chaque instance a ses propres compteurs : avec N instances, la
// limite réelle est N fois celle annoncée. Redis la rend commune.
//
// Si Redis ne répond pas, le limiteur de Fiber traite l'erreur comme un
// compteur vide : on laisse passer plutôt que de bloquer tout le monde.
type StockageRedis struct {
	client  *redis.Client
	prefixe string
}

// NouveauStockageRedis crée un stockage dont toutes les clés commencent par
// `prefixe`. Chaque limiteur doit avoir le sien : sinon la limite du login et
// celle du renouvellement se partageraient un même compteur par adresse.
func NouveauStockageRedis(client *redis.Client, prefixe string) *StockageRedis {
	return &StockageRedis{client: client, prefixe: "limite:" + prefixe + ":"}
}

func (s *StockageRedis) contexte() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), delaiRedisLimite)
}

func (s *StockageRedis) Get(cle string) ([]byte, error) {
	ctx, annuler := s.contexte()
	defer annuler()
	val, err := s.client.Get(ctx, s.prefixe+cle).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	return val, err
}

func (s *StockageRedis) Set(cle string, val []byte, exp time.Duration) error {
	if cle == "" || len(val) == 0 {
		return nil
	}
	ctx, annuler := s.contexte()
	defer annuler()
	return s.client.Set(ctx, s.prefixe+cle, val, exp).Err()
}

func (s *StockageRedis) Delete(cle string) error {
	ctx, annuler := s.contexte()
	defer annuler()
	return s.client.Del(ctx, s.prefixe+cle).Err()
}

// Reset supprime les compteurs de ce limiteur seulement, jamais le reste de
// la base Redis (positions, présence, canaux).
func (s *StockageRedis) Reset() error {
	ctx := context.Background()
	iter := s.client.Scan(ctx, 0, s.prefixe+"*", 500).Iterator()
	for iter.Next(ctx) {
		if err := s.client.Del(ctx, iter.Val()).Err(); err != nil {
			return err
		}
	}
	return iter.Err()
}

// Close ne ferme pas le client : il est partagé avec le reste de l'API.
func (s *StockageRedis) Close() error { return nil }

// Limite construit un limiteur de `max` requêtes par minute, compté par
// appelant et partagé entre instances.
func Limite(client *redis.Client, confianceProxy bool, nom string, max int) fiber.Handler {
	return limiter.New(limiter.Config{
		Max:          max,
		Expiration:   time.Minute,
		KeyGenerator: CleClient(confianceProxy),
		Storage:      NouveauStockageRedis(client, nom),
	})
}
