package paiements

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// EvtJournalPaiementRecu est le type inscrit au journal de la course quand un
// paiement aboutit. Le journal dit ainsi *quand* la course a été réglée, au
// même titre qu'il dit quand elle a été livrée.
const EvtJournalPaiementRecu = "paiement_recu"

// ErrReferenceInconnue : la référence ne correspond à aucun paiement émis ici.
var ErrReferenceInconnue = errors.New("référence de paiement inconnue")

// ErrRapprochementConcurrent : une autre instance rapproche déjà.
var ErrRapprochementConcurrent = errors.New("rapprochement déjà en cours sur une autre instance")

// cleVerrouRapprochement : verrou consultatif propre à cette tâche, distinct
// de ceux des purges (sessions, traces).
const cleVerrouRapprochement int64 = 8_140_927

// Rapprocher consulte l'agrégateur au sujet d'une référence et applique sa
// réponse. Idempotent : appelé deux fois, par la notification et par le
// rapprochement périodique, il ne fait le travail qu'une fois.
//
// `expirerApres` : un paiement encore sans issue au-delà de ce délai passe en
// `expire`. Zéro désactive l'expiration.
func Rapprocher(ctx context.Context, pool *pgxpool.Pool, ag Agregateur, reference string, expirerApres time.Duration) (Statut, error) {
	// Lecture préalable : on ne dérange pas l'agrégateur pour une référence
	// qu'on n'a pas émise, ni pour une issue déjà définitive.
	var statut Statut
	err := pool.QueryRow(ctx, `SELECT statut FROM paiements WHERE reference = $1`, reference).Scan(&statut)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrReferenceInconnue
	}
	if err != nil {
		return "", err
	}
	if statut != EnAttente && statut != Expire {
		return statut, nil
	}

	// Hors transaction : c'est un appel réseau, et il ne doit pas tenir un
	// verrou de ligne pendant que l'agrégateur prend son temps.
	etat, err := ag.Consulter(ctx, reference)
	if err != nil {
		return statut, fmt.Errorf("consultation de %s: %w", reference, err)
	}
	return appliquer(ctx, pool, reference, etat, expirerApres)
}

func appliquer(ctx context.Context, pool *pgxpool.Pool, reference string, etat Etat, expirerApres time.Duration) (Statut, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	var (
		id, courseID uuid.UUID
		statut       Statut
		montant      int
		devise       string
		creeLe       time.Time
	)
	// FOR UPDATE : la notification et le rapprochement périodique peuvent
	// arriver ensemble ; le second relit l'issue posée par le premier.
	err = tx.QueryRow(ctx, `
		SELECT id, course_id, statut, montant, devise, created_at
		FROM paiements WHERE reference = $1 FOR UPDATE
	`, reference).Scan(&id, &courseID, &statut, &montant, &devise, &creeLe)
	if err != nil {
		return "", err
	}
	if statut != EnAttente && statut != Expire {
		return statut, nil
	}

	nouveau := statut
	var motif string

	switch etat.Statut {
	case Reussi:
		nouveau = Reussi
		switch {
		case etat.Montant != montant || !strings.EqualFold(etat.Devise, devise):
			// L'argent est encaissé, mais pas celui qu'on attendait. Ni
			// « réglé » (il manque peut-être de l'argent) ni « échoué » (il y
			// en a) : un humain doit regarder.
			nouveau = Anomalie
			motif = fmt.Sprintf("encaissé %d %s, attendu %d %s",
				etat.Montant, etat.Devise, montant, devise)
		default:
			var dejaRegle bool
			if err := tx.QueryRow(ctx, `
				SELECT EXISTS (SELECT 1 FROM paiements
				               WHERE course_id = $1 AND statut = 'reussi' AND id <> $2)
			`, courseID, id).Scan(&dejaRegle); err != nil {
				return "", err
			}
			if dejaRegle {
				// Une tentative expirée confirmée en retard, alors qu'une
				// suivante a déjà abouti : le client a payé deux fois.
				nouveau = Anomalie
				motif = "second paiement réussi pour cette course : à rembourser"
			}
		}

		if _, err := tx.Exec(ctx, `
			UPDATE paiements
			SET statut = $2, operateur = NULLIF($3, ''), reference_operateur = NULLIF($4, ''),
			    motif = NULLIF($5, ''), issue_le = now()
			WHERE id = $1
		`, id, nouveau, etat.Operateur, etat.ReferenceOperateur, motif); err != nil {
			return "", err
		}
		if nouveau == Reussi {
			// Auteur nul : c'est le système qui constate, pas un utilisateur.
			if _, err := tx.Exec(ctx, `
				INSERT INTO evenements_course (course_id, type, details)
				VALUES ($1, $2, jsonb_build_object('reference', $3::text))
			`, courseID, EvtJournalPaiementRecu, reference); err != nil {
				return "", err
			}
		}

	case Echoue:
		nouveau = Echoue
		if _, err := tx.Exec(ctx, `
			UPDATE paiements SET statut = 'echoue', motif = NULLIF($2, ''), issue_le = now()
			WHERE id = $1
		`, id, etat.Motif); err != nil {
			return "", err
		}

	default:
		// Toujours en cours chez l'agrégateur.
		if statut == EnAttente && expirerApres > 0 && time.Since(creeLe) > expirerApres {
			nouveau = Expire
			if _, err := tx.Exec(ctx, `
				UPDATE paiements SET statut = 'expire', motif = $2 WHERE id = $1
			`, id, fmt.Sprintf("sans issue après %s", expirerApres.Round(time.Minute))); err != nil {
				return "", err
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return nouveau, nil
}

// RapprocherEnAttente consulte les paiements restés ouverts. C'est le filet
// sous la notification : celle-ci peut se perdre (réseau, panne, format de
// signature mal compris), et sans ce passage un paiement encaissé resterait
// « en attente » pour toujours.
//
// Une minute de grâce laisse la notification arriver la première. Les
// tentatives expirées ne sont pas reconsultées ici : une confirmation tardive
// les rattrape par la notification, et les reconsulter toutes les deux
// minutes pendant une journée coûterait des appels pour presque rien.
func RapprocherEnAttente(ctx context.Context, pool *pgxpool.Pool, ag Agregateur, expirerApres time.Duration) (traites int, err error) {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Release()

	var obtenu bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, cleVerrouRapprochement).Scan(&obtenu); err != nil {
		return 0, err
	}
	if !obtenu {
		return 0, ErrRapprochementConcurrent
	}
	defer func() {
		liberation, annuler := context.WithTimeout(context.Background(), 5*time.Second)
		defer annuler()
		_, _ = conn.Exec(liberation, `SELECT pg_advisory_unlock($1)`, cleVerrouRapprochement)
	}()

	lignes, err := conn.Query(ctx, `
		SELECT reference FROM paiements
		WHERE statut = 'en_attente' AND created_at < now() - interval '1 minute'
		ORDER BY created_at
		LIMIT 200
	`)
	if err != nil {
		return 0, err
	}
	references, err := pgx.CollectRows(lignes, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}

	var premiereErreur error
	for _, ref := range references {
		if _, err := Rapprocher(ctx, pool, ag, ref, expirerApres); err != nil {
			// Une référence en échec ne bloque pas les autres : elle sera
			// retentée au passage suivant.
			if premiereErreur == nil {
				premiereErreur = err
			}
			continue
		}
		traites++
	}
	return traites, premiereErreur
}

// RapprocherPeriodiquement lance RapprocherEnAttente au démarrage puis à
// chaque intervalle, jusqu'à l'annulation du contexte.
func RapprocherPeriodiquement(ctx context.Context, pool *pgxpool.Pool, ag Agregateur, intervalle, expirerApres time.Duration, journal *log.Logger) {
	if !EstConfigure(ag) {
		journal.Println("paiements : aucun agrégateur configuré, rapprochement désactivé")
		return
	}
	if intervalle <= 0 {
		intervalle = 2 * time.Minute
	}

	passage := func() {
		ctxPassage, annuler := context.WithTimeout(ctx, 5*time.Minute)
		defer annuler()
		traites, err := RapprocherEnAttente(ctxPassage, pool, ag, expirerApres)
		switch {
		case errors.Is(err, ErrRapprochementConcurrent), errors.Is(err, context.Canceled):
		case err != nil:
			journal.Printf("paiements : rapprochement partiel (%d traité(s)) : %v", traites, err)
		}
	}

	passage()
	ticker := time.NewTicker(intervalle)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			passage()
		}
	}
}
