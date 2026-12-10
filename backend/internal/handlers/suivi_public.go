package handlers

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/websocket/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"toole-backend/internal/models"
)

// Suivi en direct par lien, sans compte.
//
// Le destinataire d'une commande partenaire n'a pas de compte, et ne peut pas
// toujours en créer un (son numéro est déjà connu, la vérification par SMS
// n'existe pas). Il reçoit donc un lien, comme chez Glovo : `/suivi/:jeton`
// dans app-client, qui lit ces deux routes publiques.
//
// Le jeton est celui du reçu partagé (`liens_partages_recu`) : même audience,
// même portée. Ce qu'il ouvre ici est **plus étroit que le reçu** — ni nom du
// destinataire, ni adresse de retrait, ni description du colis, ni auteurs du
// journal : un message WhatsApp se transfère, et ce lien peut finir chez
// quelqu'un d'autre que le destinataire. Ne reste que ce qui sert à attendre
// son colis.

// EtapeSuivi est une ligne du journal réduite à ce qu'un inconnu peut lire :
// quoi, et quand. Jamais qui — `auteur_nom` nommerait l'opérateur, voire le
// livreur quand c'est lui qui fait avancer la course.
type EtapeSuivi struct {
	Type       string    `json:"type"`
	Horodatage time.Time `json:"horodatage"`
}

type PointSuivi struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type SuiviPublic struct {
	Numero         string              `json:"numero"`
	Statut         models.StatutCourse `json:"statut"`
	CompagnieNom   string              `json:"compagnie_nom"`
	AdresseArrivee string              `json:"adresse_arrivee"`
	RepereArrivee  *string             `json:"repere_arrivee,omitempty"`
	// PointArrivee est absent quand la commande n'a pas d'épingle — l'adresse
	// en texte libre reste la règle à Ouagadougou.
	PointArrivee *PointSuivi `json:"point_arrivee,omitempty"`
	// EnDirect dit si la socket a quelque chose à relayer. Faux avant
	// l'assignation et après la remise : le front n'ouvre alors pas de socket.
	EnDirect bool `json:"en_direct"`
	// Position est la dernière connue du livreur, pour ne pas montrer une
	// carte vide en attendant le prochain envoi. Seulement si EnDirect.
	Position *positionAnonyme `json:"position,omitempty"`
	Etapes   []EtapeSuivi     `json:"etapes"`
}

// ObtenirSuiviPublic (public) — état de la course derrière un lien de suivi.
func (d *Deps) ObtenirSuiviPublic(c *fiber.Ctx) error {
	courseID, err := d.courseDuJetonPartage(c.Context(), c.Params("jeton"))
	if err != nil {
		return err
	}

	var (
		s         SuiviPublic
		numero    int
		livreurID *uuid.UUID
		lat, lon  *float64
	)
	err = d.DB.QueryRow(c.Context(), `
		SELECT co.numero, co.statut, comp.nom,
		       co.adresse_arrivee, co.repere_arrivee,
		       ST_Y(co.point_arrivee::geometry), ST_X(co.point_arrivee::geometry),
		       co.livreur_id
		FROM courses co
		JOIN compagnies comp ON comp.id = co.compagnie_id
		WHERE co.id = $1
	`, courseID).Scan(&numero, &s.Statut, &s.CompagnieNom,
		&s.AdresseArrivee, &s.RepereArrivee, &lat, &lon, &livreurID)
	if err == pgx.ErrNoRows {
		return fiber.NewError(fiber.StatusNotFound, "lien introuvable ou expiré")
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "lecture du suivi échouée")
	}
	s.Numero = FormaterNumero(numero)
	if lat != nil && lon != nil {
		s.PointArrivee = &PointSuivi{Latitude: *lat, Longitude: *lon}
	}

	s.EnDirect = suiviOuvert(s.Statut) && livreurID != nil
	if s.EnDirect {
		var p positionAnonyme
		err := d.DB.QueryRow(c.Context(), `
			SELECT ST_Y(position::geometry), ST_X(position::geometry), updated_at
			FROM positions_livreurs WHERE livreur_id = $1
		`, *livreurID).Scan(&p.Latitude, &p.Longitude, &p.Horodatage)
		if err == nil {
			s.Position = &p
		} else if err != pgx.ErrNoRows {
			return fiber.NewError(fiber.StatusInternalServerError, "lecture de la position échouée")
		}
	}

	journal, err := d.LireJournal(c.Context(), courseID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "lecture du journal échouée")
	}
	s.Etapes = make([]EtapeSuivi, 0, len(journal))
	for _, e := range journal {
		// Seules les étapes de la course : un évènement ajouté plus tard au
		// journal (note interne, changement de poids…) n'apparaît pas ici par
		// défaut, il faudra le décider.
		if _, ok := libellesEtapes[e.Type]; ok {
			s.Etapes = append(s.Etapes, EtapeSuivi{Type: e.Type, Horodatage: e.Horodatage})
		}
	}

	// Une page de suivi se recharge : aucune copie intermédiaire ne doit
	// servir un statut périmé, ni garder une position.
	c.Set(fiber.HeaderCacheControl, "no-store")
	return c.JSON(s)
}

// JetonSuiviValide (middleware, avant l'upgrade WebSocket) — résout le jeton
// en course. Le faire avant l'upgrade rend un vrai 404 à un jeton inconnu,
// plutôt qu'une socket ouverte puis refermée sans explication.
func (d *Deps) JetonSuiviValide(c *fiber.Ctx) error {
	courseID, err := d.courseDuJetonPartage(c.Context(), c.Params("jeton"))
	if err != nil {
		return err
	}
	c.Locals("course_id", courseID)
	return c.Next()
}

// SuiviPublicWS (public) — position du livreur, toujours anonymisée : celui
// qui tient ce lien n'est pas authentifié, il est donc traité au plus étroit.
func (d *Deps) SuiviPublicWS(conn *websocket.Conn) {
	defer conn.Close()

	courseID, ok := conn.Locals("course_id").(uuid.UUID)
	if !ok {
		return
	}

	var statut models.StatutCourse
	var livreurID *uuid.UUID
	if err := d.DB.QueryRow(context.Background(),
		`SELECT statut, livreur_id FROM courses WHERE id = $1`, courseID,
	).Scan(&statut, &livreurID); err != nil {
		return
	}
	if !suiviOuvert(statut) || livreurID == nil {
		_ = conn.WriteMessage(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseNormalClosure, "suivi fermé"))
		return
	}

	d.relayerPositionCourse(conn, courseID, *livreurID, true)
}
