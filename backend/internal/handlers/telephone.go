package handlers

import (
	"context"
	"errors"
	"log"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"toole-backend/internal/util"
)

// hacherTelephone normalise et hache un numéro saisi. Un numéro mal formé
// est refusé (400) plutôt que haché tel quel : sinon « 70 00 10 00 » et
// « +22670001000 » ouvriraient deux comptes pour une même personne.
func hacherTelephone(brut string) (normalise, hash string, err error) {
	normalise, hash, err = util.PreparerTelephone(brut)
	if err != nil {
		return "", "", fiber.NewError(fiber.StatusBadRequest,
			"numéro de téléphone invalide (8 chiffres, ou +226 suivi de 8 chiffres)")
	}
	return normalise, hash, nil
}

// migrerHashHerite convertit, au moment d'une connexion, un compte créé avant
// le passage au hash avec secret.
//
// cmd/rehash convertit toute la base en une passe ; ceci ne rattrape que ce
// qu'il aurait manqué (une saisie à la forme inattendue, un compte créé entre
// la passe et le déploiement). Le compte et la fiche qui lui est rattachée
// (livreur, destinataire, partenaire) passent ensemble au nouveau hash.
//
// Un conflit — le nouveau hash existe déjà — n'empêche pas la connexion : il
// est journalisé, et la ligne garde l'ancien hash. Mieux vaut un compte non
// converti qu'un utilisateur bloqué à la porte.
//
// À retirer avec util.HashsHerites, quand plus aucune ligne n'a de hash sans
// préfixe `v2:`.
func (d *Deps) migrerHashHerite(ctx context.Context, brut, normalise, nouveau string) error {
	herites := util.HashsHerites(brut, normalise)

	tx, err := d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
		UPDATE utilisateurs SET telephone_hash = $1
		WHERE telephone_hash = ANY($2)
		RETURNING livreur_id, destinataire_id, partenaire_id`, nouveau, herites)
	if err != nil {
		return conflitTolere(err)
	}
	type rattache struct{ livreur, destinataire, partenaire *uuid.UUID }
	var liens []rattache
	for rows.Next() {
		var r rattache
		if err := rows.Scan(&r.livreur, &r.destinataire, &r.partenaire); err != nil {
			rows.Close()
			return err
		}
		liens = append(liens, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return conflitTolere(err)
	}
	if len(liens) == 0 {
		return nil
	}

	for _, l := range liens {
		for table, id := range map[string]*uuid.UUID{
			"livreurs": l.livreur, "destinataires": l.destinataire, "partenaires": l.partenaire,
		} {
			if id == nil {
				continue
			}
			// `table` vient de la liste ci-dessus, jamais de l'appelant.
			if _, err := tx.Exec(ctx,
				`UPDATE `+table+` SET telephone_hash = $1 WHERE id = $2 AND telephone_hash = ANY($3)`,
				nouveau, *id, herites); err != nil {
				return conflitTolere(err)
			}
		}
	}
	return tx.Commit(ctx)
}

// conflitTolere transforme une violation d'unicité en succès silencieux
// (journalisé) : voir migrerHashHerite.
func conflitTolere(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		log.Printf("migration de hash téléphone : conflit ignoré (%s)", pgErr.ConstraintName)
		return nil
	}
	return err
}
