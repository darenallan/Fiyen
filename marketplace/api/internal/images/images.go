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
package images

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png" // décodage
	"os"
	"path/filepath"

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

// Enregistrer décode `donnees`, écrit `<nom>.jpg` (1024 px) et
// `<nom>_v.jpg` (vignette 400 px) dans `dossier`, et rend `<nom>`.
func Enregistrer(dossier string, donnees []byte) (string, error) {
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
	if err := os.MkdirAll(dossier, 0o755); err != nil {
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
		if err := os.WriteFile(filepath.Join(dossier, nom+v.suffixe+".jpg"), b, 0o644); err != nil {
			return "", err
		}
	}
	return nom, nil
}

// Supprimer retire les deux tailles. Une erreur est ignorée : un fichier
// orphelin coûte un peu de disque, pas une incohérence.
func Supprimer(dossier, nom string) {
	if nom == "" || filepath.Base(nom) != nom {
		return
	}
	_ = os.Remove(filepath.Join(dossier, nom+".jpg"))
	_ = os.Remove(filepath.Join(dossier, nom+"_v.jpg"))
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
