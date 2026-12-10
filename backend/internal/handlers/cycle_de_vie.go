package handlers

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"toole-backend/internal/middleware"
	"toole-backend/internal/models"
)

// Cycle de vie côté compagnie : annuler, déclarer un échec, retirer le
// livreur. Avant ces routes, une course assignée à un livreur tombé malade
// restait bloquée, et la compagnie — celle qui tranche — n'avait aucun levier.
//
// Qui peut quoi est décidé à un seul endroit, `models.TransitionPourRole`.
// Les handlers ne font que l'appliquer et en tirer les conséquences : libérer
// le livreur, fermer la messagerie, journaliser, prévenir.

// longueurMaxMotif borne un motif saisi à la main. Assez pour une phrase
// d'explication, pas pour un roman collé par erreur.
const longueurMaxMotif = 300

type motifBody struct {
	Motif string `json:"motif"`
}

// lireMotif rend le motif nettoyé, ou l'erreur à renvoyer. Un motif est
// **exigé** : une annulation ou un échec sans raison ne dit rien au partenaire
// qui attend son colis, ni à l'opérateur qui relira la course demain.
func lireMotif(brut string) (string, error) {
	motif := strings.TrimSpace(brut)
	if motif == "" {
		return "", fiber.NewError(fiber.StatusBadRequest, "un motif est requis")
	}
	if utf8.RuneCountInString(motif) > longueurMaxMotif {
		return "", fiber.NewError(fiber.StatusBadRequest, "motif trop long (300 caractères au plus)")
	}
	return motif, nil
}

// courseVerrouillee est l'état lu sous verrou au début de chaque action.
type courseVerrouillee struct {
	statut    models.StatutCourse
	livreurID *uuid.UUID
	numero    int
}

// verrouillerCourseCompagnie lit la course `FOR UPDATE` et vérifie qu'elle
// appartient à la compagnie du jeton. Une course d'une autre compagnie rend le
// même 404 qu'une course inexistante : rien à apprendre en devinant.
func verrouillerCourseCompagnie(ctx context.Context, tx pgx.Tx, courseID, compagnieID uuid.UUID) (courseVerrouillee, error) {
	var cv courseVerrouillee
	err := tx.QueryRow(ctx, `
		SELECT statut, livreur_id, numero FROM courses
		WHERE id = $1 AND compagnie_id = $2 FOR UPDATE
	`, courseID, compagnieID).Scan(&cv.statut, &cv.livreurID, &cv.numero)
	if err == pgx.ErrNoRows {
		return cv, fiber.NewError(fiber.StatusNotFound, "course introuvable")
	}
	if err != nil {
		return cv, fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}
	return cv, nil
}

// libererLivreur rend le livreur disponible et ferme la messagerie de la
// course. Appelée à chaque fois qu'un livreur quitte une course, quelle qu'en
// soit la raison : un livreur resté « en course » ne recevrait plus jamais
// d'assignation, et une messagerie restée ouverte le relierait encore au
// destinataire.
func libererLivreur(ctx context.Context, tx pgx.Tx, courseID uuid.UUID, livreurID *uuid.UUID) error {
	if livreurID != nil {
		if _, err := tx.Exec(ctx,
			`UPDATE livreurs SET statut = $1 WHERE id = $2 AND statut = $3`,
			models.LivreurDispo, *livreurID, models.LivreurEnCourse,
		); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "mise à jour livreur échouée")
		}
	}
	if _, err := tx.Exec(ctx,
		`UPDATE sessions_masquage SET expire_at = now() WHERE course_id = $1 AND expire_at > now()`,
		courseID,
	); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "clôture session masquage échouée")
	}
	return nil
}

// cloturerSansLivraison passe la course à `annulee` ou `echec_livraison`, avec
// son motif. Partagé par la compagnie et par le livreur (échec constaté sur
// place) : la clôture doit avoir les mêmes effets quel que soit l'auteur.
func cloturerSansLivraison(
	ctx context.Context, tx pgx.Tx, courseID uuid.UUID, cv courseVerrouillee,
	vers models.StatutCourse, motif string, claims *middleware.Claims,
) error {
	if _, err := tx.Exec(ctx,
		`UPDATE courses SET statut = $1, motif_cloture = $2, updated_at = now() WHERE id = $3`,
		vers, motif, courseID,
	); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "mise à jour échouée")
	}
	journaliser(ctx, tx, courseID, string(vers), claims, map[string]string{"motif": motif})
	return libererLivreur(ctx, tx, courseID, cv.livreurID)
}

// actionCompagnie factorise le squelette commun : jeton compagnie, motif,
// verrou, contrôle de transition, transaction. `appliquer` ne fait que ce qui
// est propre à l'action.
func (d *Deps) actionCompagnie(
	c *fiber.Ctx, vers models.StatutCourse, motifExige bool,
	appliquer func(ctx context.Context, tx pgx.Tx, courseID uuid.UUID, cv courseVerrouillee, motif string) error,
) (uuid.UUID, courseVerrouillee, string, error) {
	claims := middleware.ClaimsDe(c)
	if claims.Role != models.RoleCompagnie || claims.CompagnieID == nil {
		return uuid.Nil, courseVerrouillee{}, "", fiber.NewError(fiber.StatusForbidden, "compte compagnie requis")
	}
	courseID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return uuid.Nil, courseVerrouillee{}, "", fiber.NewError(fiber.StatusBadRequest, "identifiant de course invalide")
	}

	var body motifBody
	// Un corps absent est accepté quand le motif est facultatif.
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&body); err != nil {
			return uuid.Nil, courseVerrouillee{}, "", fiber.NewError(fiber.StatusBadRequest, "corps de requête invalide")
		}
	}
	motif := strings.TrimSpace(body.Motif)
	if motifExige {
		if motif, err = lireMotif(body.Motif); err != nil {
			return uuid.Nil, courseVerrouillee{}, "", err
		}
	} else if utf8.RuneCountInString(motif) > longueurMaxMotif {
		return uuid.Nil, courseVerrouillee{}, "", fiber.NewError(fiber.StatusBadRequest, "motif trop long (300 caractères au plus)")
	}

	ctx := c.Context()
	tx, err := d.DB.Begin(ctx)
	if err != nil {
		return uuid.Nil, courseVerrouillee{}, "", fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}
	defer tx.Rollback(ctx)

	cv, err := verrouillerCourseCompagnie(ctx, tx, courseID, *claims.CompagnieID)
	if err != nil {
		return uuid.Nil, cv, "", err
	}
	if !models.TransitionPourRole(models.RoleCompagnie, cv.statut, vers) {
		return uuid.Nil, cv, "", fiber.NewError(fiber.StatusConflict, messageTransitionRefusee(cv.statut, vers))
	}
	if err := appliquer(ctx, tx, courseID, cv, motif); err != nil {
		return uuid.Nil, cv, "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, cv, "", fiber.NewError(fiber.StatusInternalServerError, "erreur interne")
	}
	return courseID, cv, motif, nil
}

// messageTransitionRefusee dit pourquoi, dans les mots de l'opérateur. « Transition
// invalide » ne lui apprend pas quoi faire à la place.
func messageTransitionRefusee(de, vers models.StatutCourse) string {
	switch {
	case de.EstTerminal():
		return "cette course est déjà close (" + string(de) + ")"
	case vers == models.CourseAnnulee && de == models.CourseEnRoute:
		return "le livreur est en route vers le destinataire : déclarez un échec si la remise est impossible"
	case vers == models.CourseEnAttente && de != models.CourseAssignee:
		return "le livreur a déjà le colis : on ne peut plus le retirer, annulez ou déclarez un échec"
	case vers == models.CourseEchec:
		return "un échec ne se déclare qu'une fois le colis récupéré"
	}
	return "action impossible depuis le statut " + string(de)
}

// AnnulerCourseCompagnie — POST /api/courses/:id/annuler {motif}.
// Possible jusqu'à la récupération incluse ; une fois en route, c'est un échec
// qu'on constate, pas une annulation qu'on décide.
func (d *Deps) AnnulerCourseCompagnie(c *fiber.Ctx) error {
	claims := middleware.ClaimsDe(c)
	courseID, cv, motif, err := d.actionCompagnie(c, models.CourseAnnulee, true,
		func(ctx context.Context, tx pgx.Tx, id uuid.UUID, cv courseVerrouillee, motif string) error {
			return cloturerSansLivraison(ctx, tx, id, cv, models.CourseAnnulee, motif, claims)
		})
	if err != nil {
		return err
	}
	d.publierEvenementCourse(courseID, models.CourseAnnulee)
	if cv.livreurID != nil {
		d.notifierLivreurRetrait(*cv.livreurID, courseID, cv.numero, "Course "+FormaterNumero(cv.numero)+" annulée", motif)
	}
	return c.JSON(fiber.Map{"statut": models.CourseAnnulee, "motif_cloture": motif})
}

// DeclarerEchecCompagnie — POST /api/courses/:id/echec {motif}. Le livreur
// appelle souvent l'opérateur plutôt que de toucher son téléphone : la
// compagnie doit pouvoir enregistrer l'échec pour lui.
func (d *Deps) DeclarerEchecCompagnie(c *fiber.Ctx) error {
	claims := middleware.ClaimsDe(c)
	courseID, _, motif, err := d.actionCompagnie(c, models.CourseEchec, true,
		func(ctx context.Context, tx pgx.Tx, id uuid.UUID, cv courseVerrouillee, motif string) error {
			return cloturerSansLivraison(ctx, tx, id, cv, models.CourseEchec, motif, claims)
		})
	if err != nil {
		return err
	}
	d.publierEvenementCourse(courseID, models.CourseEchec)
	return c.JSON(fiber.Map{"statut": models.CourseEchec, "motif_cloture": motif})
}

// RetirerLivreur — POST /api/courses/:id/retirer-livreur {motif?}. La course
// revient dans la file (`en_attente`), le livreur redevient disponible. Seulement
// avant la récupération : après, le colis est entre ses mains, et le « retirer »
// sur l'écran ne le ferait pas revenir.
func (d *Deps) RetirerLivreur(c *fiber.Ctx) error {
	claims := middleware.ClaimsDe(c)
	courseID, cv, _, err := d.actionCompagnie(c, models.CourseEnAttente, false,
		func(ctx context.Context, tx pgx.Tx, id uuid.UUID, cv courseVerrouillee, motif string) error {
			if _, err := tx.Exec(ctx,
				`UPDATE courses SET statut = $1, livreur_id = NULL, updated_at = now() WHERE id = $2`,
				models.CourseEnAttente, id,
			); err != nil {
				return fiber.NewError(fiber.StatusInternalServerError, "mise à jour échouée")
			}
			details := map[string]string{}
			if cv.livreurID != nil {
				// Le journal garde *qui* a été retiré : la course, elle, ne
				// porte plus que le livreur courant.
				details["livreur_id"] = cv.livreurID.String()
			}
			if motif != "" {
				details["motif"] = motif
			}
			journaliser(ctx, tx, id, EvtJournalLivreurRetire, claims, details)
			return libererLivreur(ctx, tx, id, cv.livreurID)
		})
	if err != nil {
		return err
	}
	d.publierEvenementCourse(courseID, models.CourseEnAttente)
	if cv.livreurID != nil {
		d.notifierLivreurRetrait(*cv.livreurID, courseID, cv.numero,
			"Course "+FormaterNumero(cv.numero)+" retirée", "La compagnie a confié cette course à quelqu'un d'autre.")
	}
	return c.JSON(fiber.Map{"statut": models.CourseEnAttente})
}
