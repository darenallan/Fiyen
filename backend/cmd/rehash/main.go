// Command rehash convertit les hashes de téléphone hérités au hash avec secret.
//
// Avant J2, `telephone_hash` valait SHA-256(saisie brute), sans secret : avec
// 10⁸ numéros burkinabè possibles, on le renverse en parcourant tout l'espace.
// C'est précisément l'attaque que le hash avec secret (util.HashTelephone,
// préfixe `v2:`) empêche — et c'est elle qu'on mène ici, une fois, sur nos
// propres données, pour retrouver chaque numéro et le réécrire.
//
// À lancer **avant** de démarrer la nouvelle version de l'API, avec le même
// CLE_TELEPHONE qu'elle :
//
//	go run ./cmd/rehash -simuler   # compte ce qui serait converti, n'écrit rien
//	go run ./cmd/rehash            # convertit
//
// Ce qui n'est pas retrouvé (numéro étranger, saisie à une forme inattendue)
// est signalé et laissé tel quel ; un compte dans ce cas est converti à sa
// prochaine connexion (handlers.migrerHashHerite).
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"fiyen-backend/internal/util"
)

// tables portant un `telephone_hash`. Liste fermée : le nom est concaténé dans
// la requête.
var tables = []string{"utilisateurs", "destinataires", "livreurs", "partenaires", "invitations_collaborateurs"}

// espaceNumeros : tous les numéros burkinabè à 8 chiffres.
const espaceNumeros = 100_000_000

func main() {
	simuler := flag.Bool("simuler", false, "compter sans rien écrire")
	flag.Parse()
	_ = godotenv.Load()

	url := os.Getenv("DATABASE_URL")
	if url == "" {
		log.Fatal("DATABASE_URL manquant")
	}
	if err := util.ConfigurerTelephoneHex(os.Getenv("CLE_TELEPHONE")); err != nil {
		log.Fatalf("CLE_TELEPHONE : %v", err)
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		log.Fatalf("connexion : %v", err)
	}
	defer pool.Close()

	herites, err := lireHashsHerites(ctx, pool)
	if err != nil {
		log.Fatalf("lecture : %v", err)
	}
	if len(herites) == 0 {
		fmt.Println("Aucun hash hérité : rien à convertir.")
		return
	}
	fmt.Printf("%d hash(es) hérité(s) distinct(s). Parcours des %d numéros…\n", len(herites), espaceNumeros)

	debut := time.Now()
	retrouves := Retrouver(herites, 0, espaceNumeros, runtime.NumCPU())
	fmt.Printf("%d retrouvé(s) en %s.\n", len(retrouves), time.Since(debut).Round(time.Second))

	if err := convertir(ctx, pool, retrouves, *simuler); err != nil {
		log.Fatalf("conversion : %v", err)
	}

	if manquants := len(herites) - len(retrouves); manquants > 0 {
		fmt.Printf("%d hash(es) non retrouvé(s) (numéro étranger ou saisie inhabituelle) : laissés tels quels.\n"+
			"Les comptes concernés seront convertis à leur prochaine connexion.\n", manquants)
	}
}

func lireHashsHerites(ctx context.Context, pool *pgxpool.Pool) (map[[32]byte]struct{}, error) {
	herites := map[[32]byte]struct{}{}
	for _, table := range tables {
		rows, err := pool.Query(ctx, `SELECT DISTINCT telephone_hash FROM `+table+
			` WHERE telephone_hash IS NOT NULL AND telephone_hash NOT LIKE $1`, util.PrefixeHash+"%")
		if err != nil {
			return nil, fmt.Errorf("%s : %w", table, err)
		}
		for rows.Next() {
			var h string
			if err := rows.Scan(&h); err != nil {
				rows.Close()
				return nil, err
			}
			var cle [32]byte
			if b, err := hex.DecodeString(h); err == nil && len(b) == 32 {
				copy(cle[:], b)
				herites[cle] = struct{}{}
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return herites, nil
}

// Retrouver parcourt les numéros [debut, fin) sous les formes de saisie que
// l'ancien code a pu hacher, et rend, pour chaque hash hérité retrouvé, le
// numéro normalisé correspondant.
func Retrouver(cibles map[[32]byte]struct{}, debut, fin, travailleurs int) map[[32]byte]string {
	var (
		verrou    sync.Mutex
		retrouves = map[[32]byte]string{}
		attente   sync.WaitGroup
	)
	if travailleurs < 1 {
		travailleurs = 1
	}
	tranche := (fin - debut + travailleurs - 1) / travailleurs

	for w := 0; w < travailleurs; w++ {
		a, b := debut+w*tranche, min(debut+(w+1)*tranche, fin)
		if a >= b {
			continue
		}
		attente.Add(1)
		go func(a, b int) {
			defer attente.Done()
			// Deux mémoires tampons réécrites en place : « 00226dddddddd »,
			// dont « 226dddddddd » et « dddddddd » sont des sous-tranches, et
			// « +226dddddddd ». Aucune allocation par numéro.
			long := []byte("0022600000000")
			plus := []byte("+22600000000")
			formes := [][]byte{plus, long[5:], long[2:], long}
			for n := a; n < b; n++ {
				x := n
				for i := 7; i >= 0; i-- {
					c := byte('0' + x%10)
					long[5+i], plus[4+i] = c, c
					x /= 10
				}
				for _, forme := range formes {
					h := sha256.Sum256(forme)
					if _, ok := cibles[h]; ok {
						verrou.Lock()
						retrouves[h] = string(plus)
						verrou.Unlock()
					}
				}
			}
		}(a, b)
	}
	attente.Wait()
	return retrouves
}

func convertir(ctx context.Context, pool *pgxpool.Pool, retrouves map[[32]byte]string, simuler bool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	for _, table := range tables {
		convertis, conflits := 0, 0
		for ancien, numero := range retrouves {
			// Un point de sauvegarde par ligne : un conflit (le nouveau hash
			// existe déjà) n'annule pas le reste de la conversion.
			sp, err := tx.Begin(ctx)
			if err != nil {
				return err
			}
			tag, err := sp.Exec(ctx, `UPDATE `+table+` SET telephone_hash = $1 WHERE telephone_hash = $2`,
				util.HashTelephone(numero), hex.EncodeToString(ancien[:]))
			var pgErr *pgconn.PgError
			switch {
			case errors.As(err, &pgErr) && pgErr.Code == "23505":
				conflits++
				_ = sp.Rollback(ctx)
				continue
			case err != nil:
				return fmt.Errorf("%s : %w", table, err)
			}
			if err := sp.Commit(ctx); err != nil {
				return err
			}
			convertis += int(tag.RowsAffected())
		}
		fmt.Printf("  %-28s %d ligne(s) convertie(s)", table, convertis)
		if conflits > 0 {
			fmt.Printf(", %d conflit(s) laissé(s) en l'état", conflits)
		}
		fmt.Println()
	}

	if simuler {
		fmt.Println("Simulation : rien n'a été écrit.")
		return nil
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	fmt.Println("Conversion enregistrée.")
	return nil
}
