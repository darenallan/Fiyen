package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"fiyen-backend/internal/config"
	"fiyen-backend/internal/testdb"
	"fiyen-backend/internal/util"
)

// Ces tests suivent un numéro de la saisie jusqu'à la base : normalisé, haché
// avec le secret, chiffré — et jamais sous une forme qu'une fuite de la base
// suffirait à renverser.

func TestInscription_NumeroSaisiAvecEspacesStockeNormaliseEtChiffre(t *testing.T) {
	pool := testdb.Ouvrir(t)
	ctx := context.Background()
	deps := &Deps{DB: pool, Config: &config.Config{JWTSecret: "secret-de-test", JWTDureeMinutes: 30, RefreshDureeJours: 30}}

	normalise := testdb.TelephoneAleatoire() // +2267XXXXXXX
	saisie := normalise[4:6] + " " + normalise[6:8] + " " + normalise[8:10] + " " + normalise[10:]
	attendu := util.HashTelephone(normalise)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM utilisateurs WHERE telephone_hash = $1`, attendu)
		_, _ = pool.Exec(context.Background(), `DELETE FROM destinataires WHERE telephone_hash = $1`, attendu)
	})

	if code := inscrire(t, appInscription(deps), saisie); code != fiber.StatusCreated {
		t.Fatalf("inscription avec %q : %d", saisie, code)
	}

	var chiffre []byte
	if err := pool.QueryRow(ctx,
		`SELECT telephone_chiffre FROM destinataires WHERE telephone_hash = $1`, attendu,
	).Scan(&chiffre); err != nil {
		t.Fatalf("la saisie avec espaces n'a pas été hachée comme sa forme normalisée : %v", err)
	}
	if len(chiffre) == 0 {
		t.Fatal("le numéro n'a pas été conservé chiffré : la plateforme ne pourra jamais joindre ce destinataire")
	}
	if strings.Contains(string(chiffre), normalise[4:]) {
		t.Fatal("le numéro apparaît en clair dans la colonne chiffrée")
	}
	if clair, err := util.DechiffrerTelephone(chiffre); err != nil || clair != normalise {
		t.Errorf("déchiffrement = %q, %v ; attendu %q", clair, err, normalise)
	}

	// Une seconde inscription, écrite autrement, désigne la même personne.
	if code := inscrire(t, appInscription(deps), normalise); code != fiber.StatusConflict {
		t.Errorf("le même numéro écrit autrement a ouvert un second compte (%d)", code)
	}
}

func TestInscription_NumeroInvalideRefuse(t *testing.T) {
	pool := testdb.Ouvrir(t)
	deps := &Deps{DB: pool, Config: &config.Config{JWTSecret: "secret-de-test", JWTDureeMinutes: 30, RefreshDureeJours: 30}}
	if code := inscrire(t, appInscription(deps), "pas un numéro"); code != fiber.StatusBadRequest {
		t.Errorf("un numéro invalide doit être refusé (400), reçu %d", code)
	}
}

func TestMigrerHashHerite_ConvertitLeCompteEtSaFiche(t *testing.T) {
	pool := testdb.Ouvrir(t)
	jeu := testdb.CreerJeu(t, pool, time.Now().Add(time.Hour))
	ctx := context.Background()
	deps := &Deps{DB: pool}

	// Un compte d'avant J2 : son hash est un SHA-256 nu de la saisie.
	normalise := testdb.TelephoneAleatoire()
	somme := sha256.Sum256([]byte(normalise))
	ancien := hex.EncodeToString(somme[:])
	if _, err := pool.Exec(ctx, `UPDATE destinataires SET telephone_hash = $1 WHERE id = $2`, ancien, jeu.DestinataireID); err != nil {
		t.Fatalf("préparation: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO utilisateurs (role, telephone_hash, mot_de_passe_hash, destinataire_id)
		VALUES ('destinataire', $1, 'x', $2)`, ancien, jeu.DestinataireID); err != nil {
		t.Fatalf("préparation: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM utilisateurs WHERE destinataire_id = $1`, jeu.DestinataireID)
	})

	nouveau := util.HashTelephone(normalise)
	if err := deps.migrerHashHerite(ctx, normalise, normalise, nouveau); err != nil {
		t.Fatalf("migration: %v", err)
	}

	var hUtil, hDest string
	_ = pool.QueryRow(ctx, `SELECT telephone_hash FROM utilisateurs WHERE destinataire_id = $1`, jeu.DestinataireID).Scan(&hUtil)
	_ = pool.QueryRow(ctx, `SELECT telephone_hash FROM destinataires WHERE id = $1`, jeu.DestinataireID).Scan(&hDest)
	if hUtil != nouveau {
		t.Errorf("le compte garde son ancien hash (%q)", hUtil)
	}
	if hDest != nouveau {
		t.Errorf("la fiche destinataire garde son ancien hash (%q) : le compte et sa fiche ne se retrouveraient plus", hDest)
	}
}
