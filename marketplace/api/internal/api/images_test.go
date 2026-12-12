package api

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"testing"
)

// Les photos vivent en base (migration 0002) : le disque de l'hébergeur
// s'efface à chaque déploiement. Ce test suit une photo de l'envoi à la
// suppression, en passant par la route publique qui la sert.
func TestImages_EnvoyeeServieDepuisLaBasePuisSupprimee(t *testing.T) {
	e := preparerEnv(t)
	jeton := e.connecterAdmin()

	img := image.NewRGBA(image.Rect(0, 0, 1600, 900))
	for x := 0; x < 1600; x++ {
		img.Set(x, x%900, color.RGBA{200, 80, 20, 255})
	}
	var png_ bytes.Buffer
	_ = png.Encode(&png_, img)

	var corps bytes.Buffer
	w := multipart.NewWriter(&corps)
	f, _ := w.CreateFormFile("fichier", "../../photo.png")
	_, _ = f.Write(png_.Bytes())
	_ = w.Close()
	req := httptest.NewRequest("POST", "/api/admin/articles/"+e.pagne.String()+"/photos", &corps)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+jeton)
	resp, err := e.app.Test(req, 20000)
	if err != nil {
		t.Fatal(err)
	}
	brut, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 201 {
		t.Fatalf("envoi : %d %s", resp.StatusCode, brut)
	}

	var fichier string
	if err := e.s.DB.QueryRow(req.Context(), `SELECT fichier FROM photos_articles WHERE article_id = $1`, e.pagne).Scan(&fichier); err != nil {
		t.Fatal(err)
	}
	for _, suffixe := range []string{".jpg", "_v.jpg"} {
		r, _ := e.app.Test(httptest.NewRequest("GET", "/uploads/"+fichier+suffixe, nil))
		b, _ := io.ReadAll(r.Body)
		if r.StatusCode != 200 || r.Header.Get("Content-Type") != "image/jpeg" {
			t.Fatalf("%s : %d %q", suffixe, r.StatusCode, r.Header.Get("Content-Type"))
		}
		cfg, format, err := image.DecodeConfig(bytes.NewReader(b))
		if err != nil || format != "jpeg" {
			t.Fatalf("%s : pas un JPEG (%v)", suffixe, err)
		}
		// Ré-encodée et réduite, jamais recopiée telle quelle.
		if cfg.Width > 1024 {
			t.Fatalf("%s : %d px de large", suffixe, cfg.Width)
		}
	}

	// Un nom forgé ne sort jamais de la table, ni ne la lit en entier.
	for _, chemin := range []string{"/uploads/..%2F..%2Fgo.mod", "/uploads/x.png", "/uploads/%25.jpg"} {
		r, _ := e.app.Test(httptest.NewRequest("GET", chemin, nil))
		if r.StatusCode != 404 {
			t.Fatalf("%s : %d, attendu 404", chemin, r.StatusCode)
		}
	}

	var pid string
	_ = e.s.DB.QueryRow(req.Context(), `SELECT id FROM photos_articles WHERE article_id = $1`, e.pagne).Scan(&pid)
	if code, _, brut := e.appel("DELETE", "/api/admin/photos/"+pid, jeton, nil); code != 204 {
		t.Fatalf("suppression : %d %s", code, brut)
	}
	var reste int
	_ = e.s.DB.QueryRow(req.Context(), `SELECT count(*) FROM images`).Scan(&reste)
	if reste != 0 {
		t.Fatalf("%d image(s) restée(s) en base après suppression", reste)
	}
	r, _ := e.app.Test(httptest.NewRequest("GET", "/uploads/"+fichier+".jpg", nil))
	if r.StatusCode != 404 {
		t.Fatalf("image supprimée encore servie : %d", r.StatusCode)
	}
}
