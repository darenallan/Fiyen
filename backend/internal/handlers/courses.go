package handlers

import (
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"toole-backend/internal/middleware"
	"toole-backend/internal/models"
)

type creerCourseBody struct {
	DestinataireID *uuid.UUID `json:"destinataire_id,omitempty"` // requis si créé par une compagnie
	AdresseDepart  string     `json:"adresse_depart"`
	AdresseArrivee string     `json:"adresse_arrivee"`
}

// CreerCourse (compagnie ou destinataire) — statut initial en_attente.
func (d *Deps) CreerCourse(c *fiber.Ctx) error {
	claims := middleware.ClaimsDe(c)
	var body creerCourseBody
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "corps de requête invalide")
	}
	if body.AdresseDepart == "" || body.AdresseArrivee == "" {
		return fiber.NewError(fiber.StatusBadRequest, "adresse_depart et adresse_arrivee requis")
	}

	var compagnieID, destinataireID uuid.UUID
	switch claims.Role {
	case models.RoleDestinataire:
		return fiber.NewError(fiber.StatusBadRequest, "la création via compte destinataire nécessite de préciser la compagnie — utilisez l'endpoint compagnie pour le MVP")
	case models.RoleCompagnie:
		compagnieID = *claims.CompagnieID
		if body.DestinataireID == nil {
			return fiber.NewError(fiber.StatusBadRequest, "destinataire_id requis")
		}
		destinataireID = *body.DestinataireID
	default:
		return fiber.NewError(fiber.StatusForbidden, "rôle non autorisé à créer une course")
	}

	// Transaction : l'attribution du numéro incrémente un compteur porté par la
	// compagnie. Hors transaction, un échec d'insertion laisserait un trou dans
	// la suite, et l'opérateur se demanderait où est passée la course FY-1043.
	ctx := c.Context()
	tx, err := d.DB.Begin(ctx)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}
	defer tx.Rollback(ctx)

	numero, err := attribuerNumero(ctx, tx, compagnieID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "attribution du numéro échouée")
	}

	var courseID uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO courses (compagnie_id, destinataire_id, numero, adresse_depart, adresse_arrivee)
		VALUES ($1, $2, $3, $4, $5) RETURNING id
	`, compagnieID, destinataireID, numero, body.AdresseDepart, body.AdresseArrivee).Scan(&courseID); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "création course échouée")
	}

	journaliser(ctx, tx, courseID, EvtJournalCreee, claims, nil)

	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"id":     courseID,
		"numero": FormaterNumero(numero),
		"statut": models.CourseEnAttente,
	})
}

type assignerCourseBody struct {
	LivreurID uuid.UUID `json:"livreur_id"`
}

// AssignerCourse (compagnie) — assigne un livreur dispo de la même compagnie,
// ouvre la session de masquage numéro pour la durée de la course.
func (d *Deps) AssignerCourse(c *fiber.Ctx) error {
	claims := middleware.ClaimsDe(c)
	courseID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "identifiant de course invalide")
	}

	var body assignerCourseBody
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "corps de requête invalide")
	}

	ctx := c.Context()
	tx, err := d.DB.Begin(ctx)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}
	defer tx.Rollback(ctx)

	var statutActuel models.StatutCourse
	var courseCompagnieID uuid.UUID
	var ancienLivreur *uuid.UUID
	var numero int
	var adresseArrivee string
	// Le numéro et l'adresse sont lus ici plutôt que relus après coup : ils
	// servent à la notification, et une seconde requête pourrait tomber sur
	// une course modifiée entre-temps.
	err = tx.QueryRow(ctx,
		`SELECT statut, compagnie_id, livreur_id, numero, COALESCE(adresse_arrivee, '')
		 FROM courses WHERE id = $1 FOR UPDATE`, courseID).
		Scan(&statutActuel, &courseCompagnieID, &ancienLivreur, &numero, &adresseArrivee)
	if err == pgx.ErrNoRows {
		return fiber.NewError(fiber.StatusNotFound, "course introuvable")
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}
	if courseCompagnieID != *claims.CompagnieID {
		return fiber.NewError(fiber.StatusForbidden, "cette course n'appartient pas à votre compagnie")
	}
	// Réassignation : une course encore « assignée » (colis pas récupéré)
	// change de livreur en une seule opération. Après la récupération, le
	// colis est entre les mains du premier : le changer à l'écran ne le
	// ferait pas changer de mains.
	reassignation := statutActuel == models.CourseAssignee
	if !reassignation && !models.TransitionValide(statutActuel, models.CourseAssignee) {
		return fiber.NewError(fiber.StatusConflict, messageTransitionRefusee(statutActuel, models.CourseAssignee))
	}
	if reassignation && ancienLivreur != nil && *ancienLivreur == body.LivreurID {
		return fiber.NewError(fiber.StatusConflict, "la course est déjà assignée à ce livreur")
	}

	var livreurStatut models.StatutLivreur
	var livreurCompagnieID uuid.UUID
	err = tx.QueryRow(ctx, `SELECT statut, compagnie_id FROM livreurs WHERE id = $1 FOR UPDATE`, body.LivreurID).
		Scan(&livreurStatut, &livreurCompagnieID)
	if err == pgx.ErrNoRows {
		return fiber.NewError(fiber.StatusNotFound, "livreur introuvable")
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}
	if livreurCompagnieID != *claims.CompagnieID {
		return fiber.NewError(fiber.StatusForbidden, "ce livreur n'appartient pas à votre compagnie")
	}
	if livreurStatut != models.LivreurDispo {
		return fiber.NewError(fiber.StatusConflict, "livreur non disponible")
	}

	if reassignation {
		// L'ancien livreur redevient disponible. Sa messagerie est close ici
		// et rouverte plus bas pour le nouveau : l'accès se lit sur
		// `courses.livreur_id`, l'ancien n'y a donc plus droit.
		if err := libererLivreur(ctx, tx, courseID, ancienLivreur); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(ctx,
		`UPDATE courses SET livreur_id = $1, statut = $2, updated_at = now() WHERE id = $3`,
		body.LivreurID, models.CourseAssignee, courseID,
	); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "assignation échouée")
	}

	// Le livreur est noté dans les détails : sans lui, le journal dirait qu'une
	// assignation a eu lieu sans dire à qui, ce qui n'aide personne.
	details := map[string]string{"livreur_id": body.LivreurID.String()}
	if reassignation && ancienLivreur != nil {
		details["remplace"] = ancienLivreur.String()
	}
	journaliser(ctx, tx, courseID, EvtJournalAssignee, claims, details)

	if _, err := tx.Exec(ctx,
		`UPDATE livreurs SET statut = $1 WHERE id = $2`,
		models.LivreurEnCourse, body.LivreurID,
	); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "mise à jour livreur échouée")
	}

	expireAt := time.Now().Add(time.Duration(d.Config.MasquageDureeHeures) * time.Hour)
	if _, err := tx.Exec(ctx,
		// Une course peut être assignée plusieurs fois (retrait, réassignation) :
		// la session, unique par course, est rouverte plutôt que dupliquée.
		`INSERT INTO sessions_masquage (course_id, expire_at) VALUES ($1, $2)
		 ON CONFLICT (course_id) DO UPDATE SET expire_at = EXCLUDED.expire_at`,
		courseID, expireAt,
	); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "création session masquage échouée")
	}

	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}

	// Après le commit seulement : notifier une assignation qui échouerait
	// ensuite enverrait le livreur vers une course qui n'existe pas.
	d.notifierLivreurAssignation(body.LivreurID, courseID, numero, adresseArrivee)
	if reassignation && ancienLivreur != nil {
		d.notifierLivreurRetrait(*ancienLivreur, courseID, numero,
			"Course "+FormaterNumero(numero)+" retirée", "La compagnie a confié cette course à quelqu'un d'autre.")
	}
	d.publierEvenementCourse(courseID, models.CourseAssignee)

	return c.JSON(fiber.Map{"statut": models.CourseAssignee, "livreur_id": body.LivreurID})
}

type majStatutCourseBody struct {
	Statut models.StatutCourse `json:"statut"`
	// Motif : exigé pour un échec de livraison, ignoré sinon.
	Motif string `json:"motif"`
}

// MettreAJourStatutCourse (livreur assigné) — fait avancer la course dans le workflow.
func (d *Deps) MettreAJourStatutCourse(c *fiber.Ctx) error {
	claims := middleware.ClaimsDe(c)
	courseID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "identifiant de course invalide")
	}
	if claims.LivreurID == nil {
		return fiber.NewError(fiber.StatusForbidden, "compte non rattaché à un livreur")
	}

	var body majStatutCourseBody
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "corps de requête invalide")
	}

	ctx := c.Context()
	tx, err := d.DB.Begin(ctx)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}
	defer tx.Rollback(ctx)

	var statutActuel models.StatutCourse
	var livreurAssigne *uuid.UUID
	err = tx.QueryRow(ctx, `SELECT statut, livreur_id FROM courses WHERE id = $1 FOR UPDATE`, courseID).
		Scan(&statutActuel, &livreurAssigne)
	if err == pgx.ErrNoRows {
		return fiber.NewError(fiber.StatusNotFound, "course introuvable")
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}
	if livreurAssigne == nil || *livreurAssigne != *claims.LivreurID {
		return fiber.NewError(fiber.StatusForbidden, "cette course ne vous est pas assignée")
	}
	if body.Statut == models.CourseAnnulee {
		return fiber.NewError(fiber.StatusForbidden,
			"un livreur ne peut pas annuler une course : signalez le problème à votre compagnie")
	}
	if !models.TransitionPourRole(models.RoleLivreur, statutActuel, body.Statut) {
		return fiber.NewError(fiber.StatusConflict, "transition de statut invalide depuis "+string(statutActuel))
	}

	// Échec constaté sur place : mêmes effets que lorsque la compagnie le
	// déclare (motif, livreur libéré, messagerie close).
	if body.Statut == models.CourseEchec {
		motif, err := lireMotif(body.Motif)
		if err != nil {
			return err
		}
		cv := courseVerrouillee{statut: statutActuel, livreurID: livreurAssigne}
		if err := cloturerSansLivraison(ctx, tx, courseID, cv, models.CourseEchec, motif, claims); err != nil {
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
		}
		d.publierEvenementCourse(courseID, models.CourseEchec)
		return c.JSON(fiber.Map{"statut": models.CourseEchec, "motif_cloture": motif})
	}

	if _, err := tx.Exec(ctx,
		`UPDATE courses SET statut = $1, updated_at = now() WHERE id = $2`,
		body.Statut, courseID,
	); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "mise à jour échouée")
	}

	journaliser(ctx, tx, courseID, string(body.Statut), claims, nil)

	if body.Statut == models.CourseLivree || body.Statut == models.CourseAnnulee {
		if _, err := tx.Exec(ctx,
			`UPDATE livreurs SET statut = $1 WHERE id = $2`,
			models.LivreurDispo, claims.LivreurID,
		); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "mise à jour livreur échouée")
		}
		if _, err := tx.Exec(ctx,
			`UPDATE sessions_masquage SET expire_at = now() WHERE course_id = $1`,
			courseID,
		); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "clôture session masquage échouée")
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}

	// Apres le commit : annoncer un statut qui n'aurait pas ete enregistre
	// ferait afficher au partenaire une etape qui n'a pas eu lieu.
	d.publierEvenementCourse(courseID, body.Statut)

	return c.JSON(fiber.Map{"statut": body.Statut})
}

// ObtenirCourse — accessible à la compagnie propriétaire, au destinataire, ou au livreur assigné.
func (d *Deps) ObtenirCourse(c *fiber.Ctx) error {
	claims := middleware.ClaimsDe(c)
	courseID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "identifiant de course invalide")
	}

	var course models.Course
	err = d.DB.QueryRow(c.Context(), `
		SELECT id, compagnie_id, destinataire_id, livreur_id, statut, adresse_depart, adresse_arrivee, created_at, updated_at
		FROM courses WHERE id = $1
	`, courseID).Scan(&course.ID, &course.CompagnieID, &course.DestinataireID, &course.LivreurID,
		&course.Statut, &course.AdresseDepart, &course.AdresseArrivee, &course.CreatedAt, &course.UpdatedAt)
	if err == pgx.ErrNoRows {
		return fiber.NewError(fiber.StatusNotFound, "course introuvable")
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}

	autorise := false
	switch claims.Role {
	case models.RoleCompagnie:
		autorise = claims.CompagnieID != nil && *claims.CompagnieID == course.CompagnieID
	case models.RoleDestinataire:
		autorise = claims.DestinataireID != nil && *claims.DestinataireID == course.DestinataireID
	case models.RoleLivreur:
		autorise = claims.LivreurID != nil && course.LivreurID != nil && *claims.LivreurID == *course.LivreurID
	}
	if !autorise {
		return fiber.NewError(fiber.StatusForbidden, "accès refusé à cette course")
	}

	return c.JSON(course)
}

// ListerCourses (compagnie) — filtrable par statut via ?statut=.
func (d *Deps) ListerCourses(c *fiber.Ctx) error {
	claims := middleware.ClaimsDe(c)
	statutFiltre := c.Query("statut")

	var rows pgx.Rows
	var err error
	if statutFiltre != "" {
		rows, err = d.DB.Query(c.Context(), `
			SELECT id, compagnie_id, destinataire_id, livreur_id, statut, adresse_depart, adresse_arrivee, motif_cloture, created_at, updated_at
			FROM courses WHERE compagnie_id = $1 AND statut = $2 ORDER BY created_at DESC
		`, claims.CompagnieID, statutFiltre)
	} else {
		rows, err = d.DB.Query(c.Context(), `
			SELECT id, compagnie_id, destinataire_id, livreur_id, statut, adresse_depart, adresse_arrivee, motif_cloture, created_at, updated_at
			FROM courses WHERE compagnie_id = $1 ORDER BY created_at DESC
		`, claims.CompagnieID)
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "requête échouée")
	}
	defer rows.Close()

	var resultats []models.Course
	for rows.Next() {
		var course models.Course
		if err := rows.Scan(&course.ID, &course.CompagnieID, &course.DestinataireID, &course.LivreurID,
			&course.Statut, &course.AdresseDepart, &course.AdresseArrivee, &course.MotifCloture,
			&course.CreatedAt, &course.UpdatedAt); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "lecture échouée")
		}
		resultats = append(resultats, course)
	}

	return c.JSON(resultats)
}

// ListerMesCourses (livreur ou client) — les courses qui le concernent : celles
// qui lui sont assignées pour un livreur, celles qu'il a commandées pour un
// client. Par défaut seules les courses actives (non terminées) sont renvoyées,
// pour limiter la donnée transférée sur des réseaux mobiles instables ;
// ?toutes=1 lève le filtre.
func (d *Deps) ListerMesCourses(c *fiber.Ctx) error {
	claims := middleware.ClaimsDe(c)

	var colonne string
	var identifiant *uuid.UUID
	switch {
	case claims.LivreurID != nil:
		colonne, identifiant = "livreur_id", claims.LivreurID
	case claims.DestinataireID != nil:
		colonne, identifiant = "destinataire_id", claims.DestinataireID
	default:
		return fiber.NewError(fiber.StatusForbidden, "compte sans course rattachée")
	}

	// colonne ne vient pas de l'utilisateur : c'est l'une des deux constantes
	// ci-dessus, choisies d'après le rôle porté par le JWT.
	requete := `
		SELECT id, compagnie_id, destinataire_id, livreur_id, statut, adresse_depart, adresse_arrivee, created_at, updated_at
		FROM courses WHERE ` + colonne + ` = $1
	`
	if c.Query("toutes") != "1" {
		requete += ` AND statut NOT IN ('livree', 'annulee', 'echec_livraison')`
	}
	requete += ` ORDER BY created_at DESC`

	rows, err := d.DB.Query(c.Context(), requete, identifiant)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "requête échouée")
	}
	defer rows.Close()

	var resultats []models.Course
	for rows.Next() {
		var course models.Course
		if err := rows.Scan(&course.ID, &course.CompagnieID, &course.DestinataireID, &course.LivreurID,
			&course.Statut, &course.AdresseDepart, &course.AdresseArrivee, &course.CreatedAt, &course.UpdatedAt); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "lecture échouée")
		}
		resultats = append(resultats, course)
	}

	return c.JSON(resultats)
}
