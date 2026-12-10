package handlers

import (
	"context"
	"encoding/json"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/websocket/v2"
	"github.com/google/uuid"

	"toole-backend/internal/middleware"
	"toole-backend/internal/models"
	"toole-backend/internal/tracking"
)

type positionEntrante struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	// Horodatage de capture GPS (ISO 8601). Optionnel : absent pour un envoi
	// temps réel, renseigné quand l'app rejoue des positions mises en cache
	// pendant une coupure réseau.
	Horodatage *time.Time `json:"horodatage,omitempty"`
}

// LivreurPositionWS — le livreur pousse sa position GPS toutes les 3-5s.
func (d *Deps) LivreurPositionWS(conn *websocket.Conn) {
	defer conn.Close()

	claims, ok := conn.Locals("claims").(*middleware.Claims)
	if !ok || claims.Role != models.RoleLivreur || claims.LivreurID == nil || claims.CompagnieID == nil {
		_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "rôle non autorisé"))
		return
	}

	ctx := context.Background()
	ttl := time.Duration(d.Config.PositionTTLSecondes) * time.Second

	for {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			return
		}

		var payload positionEntrante
		if err := json.Unmarshal(msg, &payload); err != nil {
			continue
		}

		var horodatage time.Time
		if payload.Horodatage != nil {
			horodatage = *payload.Horodatage
		}

		if err := tracking.EnregistrerPosition(ctx, d.Redis, d.DB, ttl, *claims.LivreurID, *claims.CompagnieID, payload.Latitude, payload.Longitude, horodatage); err != nil {
			continue
		}
	}
}

type lotPositionsBody struct {
	Positions []positionEntrante `json:"positions"`
}

// Plafond par requête : borne la charge d'un rattrapage après une longue
// coupure réseau, sans empêcher un lot normal de passer.
const maxPositionsParLot = 200

// DeposerPositions (livreur) — dépôt par lots des positions GPS.
//
// Complète le WebSocket plutôt que de le remplacer : l'app mobile suit la
// position via une tâche Android d'arrière-plan, réveillée par lots, qui ne
// peut pas maintenir une socket ouverte de façon fiable. Le dépôt groupé est
// aussi plus économe en données qu'un envoi par position.
func (d *Deps) DeposerPositions(c *fiber.Ctx) error {
	claims := middleware.ClaimsDe(c)
	if claims.LivreurID == nil || claims.CompagnieID == nil {
		return fiber.NewError(fiber.StatusForbidden, "compte non rattaché à un livreur")
	}

	var body lotPositionsBody
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "corps de requête invalide")
	}
	if len(body.Positions) == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "aucune position transmise")
	}
	if len(body.Positions) > maxPositionsParLot {
		return fiber.NewError(fiber.StatusRequestEntityTooLarge, "lot de positions trop volumineux")
	}

	ctx := c.Context()
	ttl := time.Duration(d.Config.PositionTTLSecondes) * time.Second

	// Les positions arrivent dans l'ordre de capture. « traitées » et non
	// « enregistrées » : une position rejouée plus ancienne que la dernière
	// connue est bien diffusée aux abonnés, mais volontairement pas persistée.
	traitees := 0
	for _, p := range body.Positions {
		var horodatage time.Time
		if p.Horodatage != nil {
			horodatage = *p.Horodatage
		}
		if err := tracking.EnregistrerPosition(ctx, d.Redis, d.DB, ttl,
			*claims.LivreurID, *claims.CompagnieID, p.Latitude, p.Longitude, horodatage); err != nil {
			// Une position en échec ne doit pas faire perdre tout le lot.
			continue
		}
		traitees++
	}

	if traitees == 0 {
		return fiber.NewError(fiber.StatusInternalServerError, "aucune position n'a pu être traitée")
	}

	return c.JSON(fiber.Map{"traitees": traitees, "recues": len(body.Positions)})
}

// positionAnonyme est ce que reçoit quiconque suit une course sans avoir à
// savoir *qui* la porte : le point, l'heure de capture, rien d'autre.
//
// Le canal Redis transporte le `livreur_id` — la compagnie en a besoin pour sa
// vue flotte. Le relayer tel quel au destinataire ou au partenaire romprait la
// garantie centrale du produit, qui veut qu'ils ne connaissent jamais
// l'identifiant de leur livreur. D'où ce ré-encodage, au seul endroit où la
// frontière se franchit.
type positionAnonyme struct {
	Latitude   float64   `json:"latitude"`
	Longitude  float64   `json:"longitude"`
	Horodatage time.Time `json:"horodatage"`
}

func anonymiserPosition(payload []byte) ([]byte, bool) {
	var recu struct {
		Latitude   float64   `json:"latitude"`
		Longitude  float64   `json:"longitude"`
		Horodatage time.Time `json:"horodatage"`
	}
	if err := json.Unmarshal(payload, &recu); err != nil {
		// Message illisible : mieux vaut ne rien transmettre que transmettre
		// un contenu dont on ne sait pas ce qu'il porte.
		return nil, false
	}
	sortie, err := json.Marshal(positionAnonyme(recu))
	if err != nil {
		return nil, false
	}
	return sortie, true
}

// CoursePositionWS — le destinataire, le partenaire ou la compagnie s'abonne à
// la position live du livreur assigné.
func (d *Deps) CoursePositionWS(conn *websocket.Conn) {
	defer conn.Close()

	claims, ok := conn.Locals("claims").(*middleware.Claims)
	if !ok {
		return
	}

	courseID, err := uuid.Parse(conn.Params("id"))
	if err != nil {
		return
	}

	ctx := context.Background()

	var compagnieID, destinataireID uuid.UUID
	var livreurID, partenaireID *uuid.UUID
	var statut models.StatutCourse
	err = d.DB.QueryRow(ctx,
		`SELECT compagnie_id, destinataire_id, livreur_id, partenaire_id, statut FROM courses WHERE id = $1`,
		courseID,
	).Scan(&compagnieID, &destinataireID, &livreurID, &partenaireID, &statut)
	if err != nil {
		return
	}

	// Le canal relayé est celui du *livreur*, pas de la course : il continue
	// d'émettre après la livraison, pendant ses courses suivantes et jusque chez
	// lui. Seule une course en cours ouvre donc le suivi — sans ce contrôle, un
	// destinataire gardait la position de son livreur indéfiniment.
	if !suiviOuvert(statut) {
		return
	}

	// `autorise` part à faux et le switch n'a pas de défaut permissif : un rôle
	// ajouté plus tard sans y penser sera refusé, pas admis par inadvertance.
	autorise := false
	// Seule la compagnie a le droit de savoir *qui* porte le colis. Pour tous
	// les autres, la position est anonymisée avant d'être relayée.
	anonymiser := true

	switch claims.Role {
	case models.RoleCompagnie:
		autorise = claims.CompagnieID != nil && *claims.CompagnieID == compagnieID
		anonymiser = false
	case models.RoleDestinataire:
		autorise = claims.DestinataireID != nil && *claims.DestinataireID == destinataireID
	case models.RoleLivreur:
		autorise = claims.LivreurID != nil && livreurID != nil && *claims.LivreurID == *livreurID
		// Le livreur suit sa propre position : rien à lui cacher.
		anonymiser = false
	case models.RolePartenaire, models.RoleCollaborateur:
		// Celui qui a commandé suit son colis. Il ne voit pas plus que le
		// destinataire : où en est la livraison, pas qui la fait.
		autorise = claims.PartenaireID != nil && partenaireID != nil &&
			*claims.PartenaireID == *partenaireID
	}
	if !autorise || livreurID == nil {
		return
	}

	d.relayerPositionCourse(conn, courseID, *livreurID, anonymiser)
}

// relayerPositionCourse relaie la position du livreur d'une course jusqu'à la
// fermeture de la socket ou la fin de la course. Partagé par le suivi
// authentifié et le suivi public par lien (`SuiviPublicWS`) : le contrôle de
// fin de course et l'anonymisation ne doivent exister qu'en un seul endroit.
func (d *Deps) relayerPositionCourse(conn *websocket.Conn, courseID, livreurID uuid.UUID, anonymiser bool) {
	subCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Lecture attendue avant le retour : quand la course se termine, le relais
	// s'arrête alors qu'elle est encore bloquée sur la socket (ws_fermeture.go).
	defer surveillerFermeture(conn, cancel)()

	// La course peut se terminer pendant que la socket est ouverte : le statut
	// est relu à intervalle régulier, et le relais coupé dès qu'elle est livrée
	// ou annulée. Au pire, quelques secondes de positions passent après la
	// remise — le livreur est alors encore devant la porte.
	go func() {
		ticker := time.NewTicker(intervalleControleSuivi)
		defer ticker.Stop()
		for {
			select {
			case <-subCtx.Done():
				return
			case <-ticker.C:
				if !d.courseEncoreSuivie(subCtx, courseID, livreurID) {
					cancel()
					return
				}
			}
		}
	}()

	_ = tracking.SouscrirePositionCourse(subCtx, d.Redis, livreurID, func(payload []byte) {
		sortie := payload
		if anonymiser {
			propre, ok := anonymiserPosition(payload)
			if !ok {
				return
			}
			sortie = propre
		}
		if err := conn.WriteMessage(websocket.TextMessage, sortie); err != nil {
			cancel()
		}
	})
}

// intervalleControleSuivi borne le temps pendant lequel une course terminée
// continue de recevoir des positions. Une variable et non une constante : les
// tests la raccourcissent.
var intervalleControleSuivi = 10 * time.Second

// suiviOuvert dit si une course dans ce statut peut être suivie en direct.
// Avant l'assignation il n'y a personne à suivre ; après la livraison ou
// l'annulation, la position du livreur ne concerne plus le destinataire.
func suiviOuvert(statut models.StatutCourse) bool {
	switch statut {
	case models.CourseAssignee, models.CourseRecuperee, models.CourseEnRoute:
		return true
	}
	return false
}

// courseEncoreSuivie relit la course : toujours en cours, et toujours portée
// par le même livreur. Une erreur de lecture coupe le suivi — dans le doute, on
// cesse de diffuser une position plutôt que de continuer à l'aveugle.
func (d *Deps) courseEncoreSuivie(ctx context.Context, courseID, livreurID uuid.UUID) bool {
	var statut models.StatutCourse
	var livreurActuel *uuid.UUID
	if err := d.DB.QueryRow(ctx,
		`SELECT statut, livreur_id FROM courses WHERE id = $1`, courseID,
	).Scan(&statut, &livreurActuel); err != nil {
		return false
	}
	return suiviOuvert(statut) && livreurActuel != nil && *livreurActuel == livreurID
}

// FlotteWS — la compagnie suit en direct la position de tous ses livreurs.
func (d *Deps) FlotteWS(conn *websocket.Conn) {
	defer conn.Close()

	claims, ok := conn.Locals("claims").(*middleware.Claims)
	if !ok || claims.Role != models.RoleCompagnie || claims.CompagnieID == nil {
		_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "rôle non autorisé"))
		return
	}

	subCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// La compagnie n'envoie rien : cette lecture ne sert qu'à détecter la
	// fermeture de l'onglet pour libérer l'abonnement Redis. Elle est attendue
	// avant le retour (voir ws_fermeture.go).
	defer surveillerFermeture(conn, cancel)()

	_ = tracking.SouscrireFlotteCompagnie(subCtx, d.Redis, *claims.CompagnieID, func(payload []byte) {
		if err := conn.WriteMessage(websocket.TextMessage, payload); err != nil {
			cancel()
		}
	})
}
