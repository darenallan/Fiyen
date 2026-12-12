// Package images reçoit une photo envoyée par l'admin et la rend sûre et
// légère pour un téléphone d'entrée de gamme sur réseau mobile.
//
// Chaque image est **décodée puis ré-encodée** — jamais recopiée telle
// quelle. Le ré-encodage :
//   - retire les métadonnées EXIF, dont la position GPS de la prise de vue
//     (souvent le domicile du commerçant) ;
//   - neutralise un fichier polyglotte (une image qui serait aussi du HTML
//     ou du script) : il ne reste que des pixels ;
//   - ramène une photo de 4 Mo à ~80 Ko.
//
// Le nom du fichier est aléatoire : celui de l'envoi n'est jamais utilisé
// (traversée de chemin, collisions, informations personnelles).
//
// Les fichiers vivent dans la table `images`, pas sur le disque : celui d'un
// service Render est effacé à chaque déploiement (migration 0002).
package images

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png" // décodage
	"os"
	"path/filepath"
	"regexp"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // décodage seulement

	"toole-marketplace/internal/securite"
)

const (
	TailleMax    = 6 << 20 // 6 Mo à l'envoi : les photos de téléphone récentes dépassent 3 Mo
	PixelsMax    = 40_000_000
	CoteGrand    = 1024
	CoteVignette = 400
	Qualite      = 74
)

var (
	ErrTropLourde = errors.New("image trop lourde (6 Mo au plus)")
	ErrFormat     = errors.New("format refusé : JPEG, PNG ou WebP uniquement")
	ErrDimensions = errors.New("image trop grande")
)

// Base : ce que pgxpool.Pool et pgx.Tx offrent tous deux.
type Base interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// NomValide : la forme exacte d'un fichier servi, contrôlée avant toute
// lecture (et par la base, via la contrainte de la table).
var NomValide = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}\.jpg$`)

var ErrIntrouvable = errors.New("image introuvable")

// Enregistrer décode `donnees`, range `<nom>.jpg` (1024 px) et
// `<nom>_v.jpg` (vignette 400 px) en base, et rend `<nom>`.
func Enregistrer(ctx context.Context, base Base, donnees []byte) (string, error) {
	if len(donnees) > TailleMax {
		return "", ErrTropLourde
	}
	// Le type est lu dans les octets, jamais dans l'en-tête de la requête
	// ni dans l'extension : l'un et l'autre sont choisis par l'appelant.
	cfg, format, err := image.DecodeConfig(bytes.NewReader(donnees))
	if err != nil || (format != "jpeg" && format != "png" && format != "webp") {
		return "", ErrFormat
	}
	// Garde contre la « bombe de décompression » : un PNG de 50 Ko peut
	// annoncer 30 000 × 30 000 pixels et réclamer des Go de mémoire.
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > PixelsMax {
		return "", ErrDimensions
	}
	src, _, err := image.Decode(bytes.NewReader(donnees))
	if err != nil {
		return "", ErrFormat
	}

	nom, err := securite.JetonAleatoire(12)
	if err != nil {
		return "", err
	}
	for _, v := range []struct {
		suffixe string
		cote    int
	}{{"", CoteGrand}, {"_v", CoteVignette}} {
		b, err := encoder(redimensionner(src, v.cote))
		if err != nil {
			return "", err
		}
		if _, err := base.Exec(ctx, `INSERT INTO images (fichier, octets) VALUES ($1, $2)`,
			nom+v.suffixe+".jpg", b); err != nil {
			return "", err
		}
	}
	return nom, nil
}

// Supprimer retire les deux tailles. Une erreur est ignorée : une image
// orpheline coûte un peu de place, pas une incohérence.
func Supprimer(ctx context.Context, base Base, nom string) {
	if nom == "" {
		return
	}
	_, _ = base.Exec(ctx, `DELETE FROM images WHERE fichier IN ($1, $2)`, nom+".jpg", nom+"_v.jpg")
}

// Lire rend les octets d'un fichier servi sous /uploads/.
func Lire(ctx context.Context, base Base, fichier string) ([]byte, error) {
	if !NomValide.MatchString(fichier) {
		return nil, ErrIntrouvable
	}
	var b []byte
	err := base.QueryRow(ctx, `SELECT octets FROM images WHERE fichier = $1`, fichier).Scan(&b)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrIntrouvable
	}
	return b, err
}

// ImporterDossier reprend en base les fichiers d'un ancien dossier uploads/
// (avant la migration 0002). Idempotent : un fichier déjà présent est laissé.
// Rien n'est ré-encodé : ces fichiers l'ont été à leur arrivée.
func ImporterDossier(ctx context.Context, base Base, dossier string) (int, error) {
	entrees, err := os.ReadDir(dossier)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range entrees {
		if e.IsDir() || !NomValide.MatchString(e.Name()) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dossier, e.Name()))
		if err != nil || len(b) == 0 {
			continue
		}
		tag, err := base.Exec(ctx, `INSERT INTO images (fichier, octets) VALUES ($1, $2) ON CONFLICT DO NOTHING`, e.Name(), b)
		if err != nil {
			return n, err
		}
		n += int(tag.RowsAffected())
	}
	return n, nil
}

func redimensionner(src image.Image, cote int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > cote || h > cote {
		if w >= h {
			h, w = h*cote/w, cote
		} else {
			w, h = w*cote/h, cote
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, max(w, 1), max(h, 1)))
	// Fond blanc d'abord : la transparence d'un PNG deviendrait du noir en JPEG.
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	return dst
}

func encoder(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: Qualite})
	return buf.Bytes(), err
}
