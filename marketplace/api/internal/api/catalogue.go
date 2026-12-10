package api

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Toutes les requêtes sont paramétrées ($1…) : aucune valeur venue du
// client n'est concaténée dans du SQL.

type BoutiqueResume struct {
	ID          uuid.UUID `json:"id"`
	Nom         string    `json:"nom"`
	Description string    `json:"description"`
	Logo        *string   `json:"logo,omitempty"`
	Zone        string    `json:"zone"`
	NbArticles  int       `json:"nb_articles"`
}

type ArticleResume struct {
	ID         uuid.UUID `json:"id"`
	BoutiqueID uuid.UUID `json:"boutique_id"`
	Nom        string    `json:"nom"`
	Prix       int       `json:"prix"`
	Disponible bool      `json:"disponible"`
	Vignette   *string   `json:"vignette,omitempty"`
}

func idParam(c *fiber.Ctx, nom string) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Params(nom))
	if err != nil {
		return id, fiber.NewError(fiber.StatusNotFound, "introuvable")
	}
	return id, nil
}

// urlImage : chemin relatif, préfixé côté front par l'adresse de l'API —
// la même réponse sert au site et à l'APK.
func urlImage(nom *string, vignette bool) *string {
	if nom == nil || *nom == "" {
		return nil
	}
	suffixe := ".jpg"
	if vignette {
		suffixe = "_v.jpg"
	}
	u := "/uploads/" + *nom + suffixe
	return &u
}

func (s *Serveur) ListerBoutiques(c *fiber.Ctx) error {
	rows, err := s.DB.Query(c.Context(), `
		SELECT b.id, b.nom, b.description, b.logo, b.zone,
		       (SELECT count(*) FROM articles a WHERE a.boutique_id = b.id AND a.disponible)
		FROM boutiques b WHERE b.active ORDER BY b.nom`)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []BoutiqueResume{}
	for rows.Next() {
		var b BoutiqueResume
		if err := rows.Scan(&b.ID, &b.Nom, &b.Description, &b.Logo, &b.Zone, &b.NbArticles); err != nil {
			return err
		}
		b.Logo = urlImage(b.Logo, true)
		out = append(out, b)
	}
	c.Set("Cache-Control", "public, max-age=30")
	return c.JSON(out)
}

// requeteArticles : première photo en vignette, articles disponibles d'abord.
const requeteArticles = `
	SELECT a.id, a.boutique_id, a.nom, a.prix, a.disponible,
	       (SELECT p.fichier FROM photos_articles p WHERE p.article_id = a.id
	        ORDER BY p.ordre, p.created_at LIMIT 1)
	FROM articles a`

func scannerArticles(rows pgx.Rows) ([]ArticleResume, error) {
	defer rows.Close()
	out := []ArticleResume{}
	for rows.Next() {
		var a ArticleResume
		if err := rows.Scan(&a.ID, &a.BoutiqueID, &a.Nom, &a.Prix, &a.Disponible, &a.Vignette); err != nil {
			return nil, err
		}
		a.Vignette = urlImage(a.Vignette, true)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Serveur) ObtenirBoutique(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	var b BoutiqueResume
	err = s.DB.QueryRow(c.Context(), `
		SELECT id, nom, description, logo, zone FROM boutiques WHERE id = $1 AND active`, id).
		Scan(&b.ID, &b.Nom, &b.Description, &b.Logo, &b.Zone)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "boutique introuvable")
	}
	if err != nil {
		return err
	}
	b.Logo = urlImage(b.Logo, false)
	rows, err := s.DB.Query(c.Context(),
		requeteArticles+` WHERE a.boutique_id = $1 ORDER BY a.disponible DESC, a.nom`, id)
	if err != nil {
		return err
	}
	articles, err := scannerArticles(rows)
	if err != nil {
		return err
	}
	b.NbArticles = len(articles)
	c.Set("Cache-Control", "public, max-age=30")
	return c.JSON(fiber.Map{"boutique": b, "articles": articles})
}

func (s *Serveur) ObtenirArticle(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	var a struct {
		ID          uuid.UUID `json:"id"`
		Nom         string    `json:"nom"`
		Description string    `json:"description"`
		Prix        int       `json:"prix"`
		Disponible  bool      `json:"disponible"`
		Photos      []string  `json:"photos"`
		Boutique    struct {
			ID  uuid.UUID `json:"id"`
			Nom string    `json:"nom"`
		} `json:"boutique"`
	}
	// Une boutique désactivée retire aussi ses articles du catalogue.
	err = s.DB.QueryRow(c.Context(), `
		SELECT a.id, a.nom, a.description, a.prix, a.disponible, b.id, b.nom
		FROM articles a JOIN boutiques b ON b.id = a.boutique_id
		WHERE a.id = $1 AND b.active`, id).
		Scan(&a.ID, &a.Nom, &a.Description, &a.Prix, &a.Disponible, &a.Boutique.ID, &a.Boutique.Nom)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "article introuvable")
	}
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(c.Context(),
		`SELECT fichier FROM photos_articles WHERE article_id = $1 ORDER BY ordre, created_at`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	a.Photos = []string{}
	for rows.Next() {
		var f string
		if err := rows.Scan(&f); err != nil {
			return err
		}
		a.Photos = append(a.Photos, *urlImage(&f, false))
	}
	c.Set("Cache-Control", "public, max-age=30")
	return c.JSON(a)
}

// echapperLike neutralise % et _ : sans cela, « % » renverrait tout le
// catalogue, et « ____… » ferait travailler la base pour rien.
func echapperLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

func (s *Serveur) Rechercher(c *fiber.Ctx) error {
	q := strings.TrimSpace(c.Query("q"))
	n := utf8.RuneCountInString(q)
	if n < 2 || n > 60 {
		return fiber.NewError(fiber.StatusBadRequest, "recherche de 2 à 60 caractères")
	}
	motif := "%" + echapperLike(q) + "%"
	rows, err := s.DB.Query(c.Context(), requeteArticles+`
		JOIN boutiques b ON b.id = a.boutique_id
		WHERE b.active AND (a.nom ILIKE $1 ESCAPE '\' OR a.description ILIKE $1 ESCAPE '\'
		                    OR b.nom ILIKE $1 ESCAPE '\')
		ORDER BY a.disponible DESC, a.nom LIMIT 40`, motif)
	if err != nil {
		return err
	}
	articles, err := scannerArticles(rows)
	if err != nil {
		return err
	}
	return c.JSON(articles)
}

func (s *Serveur) ListerQuartiers(c *fiber.Ctx) error {
	rows, err := s.DB.Query(c.Context(),
		`SELECT id, nom FROM quartiers WHERE actif ORDER BY nom`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type q struct {
		ID  uuid.UUID `json:"id"`
		Nom string    `json:"nom"`
	}
	out := []q{}
	for rows.Next() {
		var x q
		if err := rows.Scan(&x.ID, &x.Nom); err != nil {
			return err
		}
		out = append(out, x)
	}
	c.Set("Cache-Control", "public, max-age=300")
	return c.JSON(out)
}
