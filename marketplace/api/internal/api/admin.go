package api

import (
	"errors"
	"io"
	"log"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"toole-marketplace/internal/images"
	"toole-marketplace/internal/securite"
)

type compte struct {
	ID         uuid.UUID  `json:"id"`
	Nom        string     `json:"nom"`
	Role       string     `json:"role"`
	BoutiqueID *uuid.UUID `json:"boutique_id,omitempty"`
}

func compteDe(c *fiber.Ctx) compte { return c.Locals("compte").(compte) }

// sessionRequise : jeton opaque en Bearer (et non en cookie) — l'APK
// Capacitor et le site n'ont pas la même origine que l'API, et un cookie
// tiers y serait bloqué. Le jeton n'est stocké que haché.
func (s *Serveur) sessionRequise(c *fiber.Ctx) error {
	jeton, ok := strings.CutPrefix(c.Get("Authorization"), "Bearer ")
	if !ok || len(jeton) < 20 || len(jeton) > 100 {
		return fiber.NewError(fiber.StatusUnauthorized, "connexion requise")
	}
	var co compte
	err := s.DB.QueryRow(c.Context(), `
		SELECT c.id, c.nom, c.role, c.boutique_id
		FROM sessions s JOIN comptes c ON c.id = s.compte_id
		WHERE s.jeton_hash = $1 AND s.expire_le > now()`, securite.HashJeton(jeton)).
		Scan(&co.ID, &co.Nom, &co.Role, &co.BoutiqueID)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusUnauthorized, "session expirée, reconnectez-vous")
	}
	if err != nil {
		return err
	}
	c.Locals("compte", co)
	c.Locals("jeton", jeton)
	return c.Next()
}

// roleRequis : en V1 seul « admin » entre. Le rôle « boutique » existe dans
// le modèle ; l'ouvrir demandera de filtrer chaque requête par boutique_id.
func (s *Serveur) roleRequis(role string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if compteDe(c).Role != role {
			return fiber.NewError(fiber.StatusForbidden, "accès réservé")
		}
		return c.Next()
	}
}

// Empreinte bcrypt factice : comparée quand l'identifiant est inconnu, pour
// que le temps de réponse ne dise pas si le compte existe.
var empreinteFactice, _ = bcrypt.GenerateFromPassword([]byte("toole-factice"), bcrypt.DefaultCost)

func (s *Serveur) Connexion(c *fiber.Ctx) error {
	var d struct {
		Identifiant string `json:"identifiant"`
		MotDePasse  string `json:"mot_de_passe"`
	}
	if err := c.BodyParser(&d); err != nil || len(d.Identifiant) > 80 || len(d.MotDePasse) > 128 {
		return fiber.NewError(fiber.StatusBadRequest, "requête invalide")
	}
	var id uuid.UUID
	var nom, role, empreinte string
	err := s.DB.QueryRow(c.Context(),
		`SELECT id, nom, role, mot_de_passe FROM comptes WHERE identifiant = $1`,
		strings.ToLower(strings.TrimSpace(d.Identifiant))).Scan(&id, &nom, &role, &empreinte)
	if errors.Is(err, pgx.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword(empreinteFactice, []byte(d.MotDePasse))
		return fiber.NewError(fiber.StatusUnauthorized, "identifiant ou mot de passe incorrect")
	}
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(empreinte), []byte(d.MotDePasse)) != nil {
		return fiber.NewError(fiber.StatusUnauthorized, "identifiant ou mot de passe incorrect")
	}
	jeton, err := securite.JetonAleatoire(32)
	if err != nil {
		return err
	}
	expire := time.Now().Add(s.DureeSession)
	if _, err := s.DB.Exec(c.Context(),
		`INSERT INTO sessions (jeton_hash, compte_id, expire_le) VALUES ($1, $2, $3)`,
		securite.HashJeton(jeton), id, expire); err != nil {
		return err
	}
	_, _ = s.DB.Exec(c.Context(), `DELETE FROM sessions WHERE expire_le < now() - interval '1 day'`)
	return c.JSON(fiber.Map{"jeton": jeton, "nom": nom, "role": role, "expire_le": expire})
}

func (s *Serveur) Deconnexion(c *fiber.Ctx) error {
	_, err := s.DB.Exec(c.Context(), `DELETE FROM sessions WHERE jeton_hash = $1`,
		securite.HashJeton(c.Locals("jeton").(string)))
	if err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *Serveur) Moi(c *fiber.Ctx) error { return c.JSON(compteDe(c)) }

// ---------- Boutiques ----------

type corpsBoutique struct {
	Nom         string   `json:"nom"`
	Description string   `json:"description"`
	Adresse     string   `json:"adresse"`
	Repere      string   `json:"repere"`
	Latitude    *float64 `json:"latitude"`
	Longitude   *float64 `json:"longitude"`
	Zone        string   `json:"zone"`
	Active      *bool    `json:"active"`
}

func (b *corpsBoutique) valider() error {
	var err error
	if b.Nom, err = texte(b.Nom, 1, 80, "nom"); err != nil {
		return err
	}
	if b.Description, err = texte(b.Description, 0, 600, "description"); err != nil {
		return err
	}
	if b.Adresse, err = texte(b.Adresse, 1, 300, "adresse"); err != nil {
		return err
	}
	if b.Repere, err = texte(b.Repere, 0, 300, "repère"); err != nil {
		return err
	}
	if b.Zone, err = texte(b.Zone, 0, 80, "zone"); err != nil {
		return err
	}
	if (b.Latitude == nil) != (b.Longitude == nil) {
		return fiber.NewError(fiber.StatusBadRequest, "latitude et longitude vont ensemble")
	}
	if b.Latitude != nil && (*b.Latitude < -90 || *b.Latitude > 90 || *b.Longitude < -180 || *b.Longitude > 180) {
		return fiber.NewError(fiber.StatusBadRequest, "position invalide")
	}
	if b.Active == nil {
		t := true
		b.Active = &t
	}
	return nil
}

type boutiqueAdmin struct {
	ID          uuid.UUID `json:"id"`
	Nom         string    `json:"nom"`
	Description string    `json:"description"`
	Logo        *string   `json:"logo,omitempty"`
	Adresse     string    `json:"adresse"`
	Repere      string    `json:"repere"`
	Latitude    *float64  `json:"latitude"`
	Longitude   *float64  `json:"longitude"`
	Zone        string    `json:"zone"`
	Active      bool      `json:"active"`
	NbArticles  int       `json:"nb_articles"`
}

func (s *Serveur) AdminListerBoutiques(c *fiber.Ctx) error {
	rows, err := s.DB.Query(c.Context(), `
		SELECT b.id, b.nom, b.description, b.logo, b.adresse, b.repere, b.latitude, b.longitude,
		       b.zone, b.active, (SELECT count(*) FROM articles a WHERE a.boutique_id = b.id)
		FROM boutiques b ORDER BY b.nom`)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []boutiqueAdmin{}
	for rows.Next() {
		var b boutiqueAdmin
		if err := rows.Scan(&b.ID, &b.Nom, &b.Description, &b.Logo, &b.Adresse, &b.Repere,
			&b.Latitude, &b.Longitude, &b.Zone, &b.Active, &b.NbArticles); err != nil {
			return err
		}
		b.Logo = urlImage(b.Logo, true)
		out = append(out, b)
	}
	return c.JSON(out)
}

func (s *Serveur) AdminCreerBoutique(c *fiber.Ctx) error {
	var b corpsBoutique
	if err := c.BodyParser(&b); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "requête invalide")
	}
	if err := b.valider(); err != nil {
		return err
	}
	var id uuid.UUID
	err := s.DB.QueryRow(c.Context(), `
		INSERT INTO boutiques (nom, description, adresse, repere, latitude, longitude, zone, active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
		b.Nom, b.Description, b.Adresse, b.Repere, b.Latitude, b.Longitude, b.Zone, *b.Active).Scan(&id)
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id})
}

func (s *Serveur) AdminModifierBoutique(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	var b corpsBoutique
	if err := c.BodyParser(&b); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "requête invalide")
	}
	if err := b.valider(); err != nil {
		return err
	}
	tag, err := s.DB.Exec(c.Context(), `
		UPDATE boutiques SET nom=$2, description=$3, adresse=$4, repere=$5, latitude=$6,
			longitude=$7, zone=$8, active=$9, updated_at=now() WHERE id=$1`,
		id, b.Nom, b.Description, b.Adresse, b.Repere, b.Latitude, b.Longitude, b.Zone, *b.Active)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusNotFound, "boutique introuvable")
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// lireImage lit le champ multipart « fichier » en bornant la taille avant
// de tout charger en mémoire.
func lireImage(c *fiber.Ctx) ([]byte, error) {
	fh, err := c.FormFile("fichier")
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "fichier manquant")
	}
	if fh.Size > images.TailleMax {
		return nil, fiber.NewError(fiber.StatusRequestEntityTooLarge, images.ErrTropLourde.Error())
	}
	f, err := fh.Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, images.TailleMax+1))
}

func (s *Serveur) enregistrerImage(c *fiber.Ctx) (string, error) {
	donnees, err := lireImage(c)
	if err != nil {
		return "", err
	}
	nom, err := images.Enregistrer(c.Context(), s.DB, donnees)
	switch {
	case errors.Is(err, images.ErrTropLourde):
		return "", fiber.NewError(fiber.StatusRequestEntityTooLarge, err.Error())
	case errors.Is(err, images.ErrFormat), errors.Is(err, images.ErrDimensions):
		return "", fiber.NewError(fiber.StatusUnsupportedMediaType, err.Error())
	}
	return nom, err
}

func (s *Serveur) AdminLogo(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	var ancien *string
	err = s.DB.QueryRow(c.Context(), `SELECT logo FROM boutiques WHERE id = $1`, id).Scan(&ancien)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "boutique introuvable")
	}
	if err != nil {
		return err
	}
	nom, err := s.enregistrerImage(c)
	if err != nil {
		return err
	}
	if _, err := s.DB.Exec(c.Context(),
		`UPDATE boutiques SET logo = $2, updated_at = now() WHERE id = $1`, id, nom); err != nil {
		images.Supprimer(c.Context(), s.DB, nom)
		return err
	}
	if ancien != nil {
		images.Supprimer(c.Context(), s.DB, *ancien)
	}
	return c.JSON(fiber.Map{"logo": urlImage(&nom, true)})
}

// ---------- Articles ----------

type corpsArticle struct {
	BoutiqueID  uuid.UUID `json:"boutique_id"`
	Nom         string    `json:"nom"`
	Description string    `json:"description"`
	Prix        int       `json:"prix"`
	Disponible  *bool     `json:"disponible"`
}

func (a *corpsArticle) valider() error {
	var err error
	if a.Nom, err = texte(a.Nom, 1, 120, "nom"); err != nil {
		return err
	}
	if a.Description, err = texte(a.Description, 0, 1000, "description"); err != nil {
		return err
	}
	if a.Prix <= 0 || a.Prix > 10_000_000 {
		return fiber.NewError(fiber.StatusBadRequest, "prix entre 1 et 10 000 000 FCFA")
	}
	if a.Disponible == nil {
		t := true
		a.Disponible = &t
	}
	return nil
}

type photo struct {
	ID  uuid.UUID `json:"id"`
	URL string    `json:"url"`
}

type articleAdmin struct {
	ID          uuid.UUID `json:"id"`
	Nom         string    `json:"nom"`
	Description string    `json:"description"`
	Prix        int       `json:"prix"`
	Disponible  bool      `json:"disponible"`
	Photos      []photo   `json:"photos"`
}

func (s *Serveur) AdminListerArticles(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(c.Context(), `
		SELECT a.id, a.nom, a.description, a.prix, a.disponible, p.id, p.fichier
		FROM articles a LEFT JOIN photos_articles p ON p.article_id = a.id
		WHERE a.boutique_id = $1 ORDER BY a.nom, a.id, p.ordre, p.created_at`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []*articleAdmin{}
	index := map[uuid.UUID]*articleAdmin{}
	for rows.Next() {
		var a articleAdmin
		var pid *uuid.UUID
		var fichier *string
		if err := rows.Scan(&a.ID, &a.Nom, &a.Description, &a.Prix, &a.Disponible, &pid, &fichier); err != nil {
			return err
		}
		cur, ok := index[a.ID]
		if !ok {
			a.Photos = []photo{}
			cur = &a
			index[a.ID] = cur
			out = append(out, cur)
		}
		if pid != nil {
			cur.Photos = append(cur.Photos, photo{ID: *pid, URL: *urlImage(fichier, true)})
		}
	}
	return c.JSON(out)
}

func (s *Serveur) AdminCreerArticle(c *fiber.Ctx) error {
	var a corpsArticle
	if err := c.BodyParser(&a); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "requête invalide")
	}
	if err := a.valider(); err != nil {
		return err
	}
	var id uuid.UUID
	err := s.DB.QueryRow(c.Context(), `
		INSERT INTO articles (boutique_id, nom, description, prix, disponible)
		SELECT id, $2, $3, $4, $5 FROM boutiques WHERE id = $1 RETURNING id`,
		a.BoutiqueID, a.Nom, a.Description, a.Prix, *a.Disponible).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusBadRequest, "boutique inconnue")
	}
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id})
}

func (s *Serveur) AdminModifierArticle(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	var a corpsArticle
	if err := c.BodyParser(&a); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "requête invalide")
	}
	if err := a.valider(); err != nil {
		return err
	}
	// Un prix changé ici ne touche pas les commandes passées : leurs lignes
	// ont recopié le prix du moment.
	tag, err := s.DB.Exec(c.Context(), `
		UPDATE articles SET nom=$2, description=$3, prix=$4, disponible=$5, updated_at=now()
		WHERE id=$1`, id, a.Nom, a.Description, a.Prix, *a.Disponible)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusNotFound, "article introuvable")
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *Serveur) AdminSupprimerArticle(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	var deja bool
	if err := s.DB.QueryRow(c.Context(),
		`SELECT EXISTS (SELECT 1 FROM lignes_commande WHERE article_id = $1)`, id).Scan(&deja); err != nil {
		return err
	}
	if deja {
		return fiber.NewError(fiber.StatusConflict,
			"cet article figure dans des commandes : rendez-le indisponible plutôt que de le supprimer")
	}
	rows, err := s.DB.Query(c.Context(),
		`DELETE FROM photos_articles WHERE article_id = $1 RETURNING fichier`, id)
	if err != nil {
		return err
	}
	var fichiers []string
	for rows.Next() {
		var f string
		if rows.Scan(&f) == nil {
			fichiers = append(fichiers, f)
		}
	}
	rows.Close()
	if _, err := s.DB.Exec(c.Context(), `DELETE FROM articles WHERE id = $1`, id); err != nil {
		return err
	}
	for _, f := range fichiers {
		images.Supprimer(c.Context(), s.DB, f)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

const PhotosMax = 6

func (s *Serveur) AdminAjouterPhoto(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	var n int
	var existe bool
	if err := s.DB.QueryRow(c.Context(), `
		SELECT EXISTS (SELECT 1 FROM articles WHERE id = $1),
		       (SELECT count(*) FROM photos_articles WHERE article_id = $1)`, id).Scan(&existe, &n); err != nil {
		return err
	}
	if !existe {
		return fiber.NewError(fiber.StatusNotFound, "article introuvable")
	}
	if n >= PhotosMax {
		return fiber.NewError(fiber.StatusConflict, "6 photos au plus par article")
	}
	nom, err := s.enregistrerImage(c)
	if err != nil {
		return err
	}
	var pid uuid.UUID
	if err := s.DB.QueryRow(c.Context(),
		`INSERT INTO photos_articles (article_id, fichier, ordre) VALUES ($1, $2, $3) RETURNING id`,
		id, nom, n).Scan(&pid); err != nil {
		images.Supprimer(c.Context(), s.DB, nom)
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(photo{ID: pid, URL: *urlImage(&nom, true)})
}

func (s *Serveur) AdminSupprimerPhoto(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	var f string
	err = s.DB.QueryRow(c.Context(), `DELETE FROM photos_articles WHERE id = $1 RETURNING fichier`, id).Scan(&f)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "photo introuvable")
	}
	if err != nil {
		return err
	}
	images.Supprimer(c.Context(), s.DB, f)
	return c.SendStatus(fiber.StatusNoContent)
}

// ---------- Commandes ----------

func (s *Serveur) AdminListerCommandes(c *fiber.Ctx) error {
	statut := c.Query("statut")
	rows, err := s.DB.Query(c.Context(), `
		SELECT c.id, c.code, c.statut, b.nom, c.acheteur_nom, q.nom, c.total, c.created_at,
		       c.course_numero, c.transmission_erreur
		FROM commandes c JOIN boutiques b ON b.id = c.boutique_id
		LEFT JOIN quartiers q ON q.id = c.quartier_id
		WHERE ($1 = '' OR c.statut = $1)
		ORDER BY c.created_at DESC LIMIT 200`, statut)
	if err != nil {
		return err
	}
	defer rows.Close()
	type ligne struct {
		ID           uuid.UUID `json:"id"`
		Code         string    `json:"code"`
		Statut       string    `json:"statut"`
		Boutique     string    `json:"boutique"`
		Acheteur     string    `json:"acheteur"`
		Quartier     *string   `json:"quartier,omitempty"`
		Total        int       `json:"total"`
		CreeLe       time.Time `json:"cree_le"`
		NumeroCourse *string   `json:"numero_course,omitempty"`
		Erreur       *string   `json:"erreur_transmission,omitempty"`
	}
	out := []ligne{}
	for rows.Next() {
		var l ligne
		if err := rows.Scan(&l.ID, &l.Code, &l.Statut, &l.Boutique, &l.Acheteur, &l.Quartier,
			&l.Total, &l.CreeLe, &l.NumeroCourse, &l.Erreur); err != nil {
			return err
		}
		out = append(out, l)
	}
	c.Set("Cache-Control", "no-store")
	return c.JSON(out)
}

func (s *Serveur) AdminObtenirCommande(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	var v struct {
		ID           uuid.UUID  `json:"id"`
		Code         string     `json:"code"`
		Statut       string     `json:"statut"`
		Boutique     string     `json:"boutique"`
		Acheteur     string     `json:"acheteur"`
		Telephone    string     `json:"telephone"`
		Adresse      string     `json:"adresse"`
		Repere       string     `json:"repere"`
		Quartier     *string    `json:"quartier,omitempty"`
		Latitude     *float64   `json:"latitude,omitempty"`
		Longitude    *float64   `json:"longitude,omitempty"`
		Note         string     `json:"note"`
		SousTotal    int        `json:"sous_total"`
		Frais        int        `json:"frais_livraison"`
		Total        int        `json:"total"`
		NumeroCourse *string    `json:"numero_course,omitempty"`
		Erreur       *string    `json:"erreur_transmission,omitempty"`
		JetonSuivi   string     `json:"jeton_suivi"`
		CreeLe       time.Time  `json:"cree_le"`
		Lignes       []ligneVue `json:"lignes"`
	}
	var chiffre []byte
	err = s.DB.QueryRow(c.Context(), `
		SELECT c.id, c.code, c.statut, b.nom, c.acheteur_nom, c.telephone_chiffre, c.adresse,
		       c.repere, q.nom, c.latitude, c.longitude, c.note, c.sous_total, c.frais_livraison,
		       c.total, c.course_numero, c.transmission_erreur, c.jeton_suivi, c.created_at
		FROM commandes c JOIN boutiques b ON b.id = c.boutique_id
		LEFT JOIN quartiers q ON q.id = c.quartier_id WHERE c.id = $1`, id).
		Scan(&v.ID, &v.Code, &v.Statut, &v.Boutique, &v.Acheteur, &chiffre, &v.Adresse, &v.Repere,
			&v.Quartier, &v.Latitude, &v.Longitude, &v.Note, &v.SousTotal, &v.Frais, &v.Total,
			&v.NumeroCourse, &v.Erreur, &v.JetonSuivi, &v.CreeLe)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "commande introuvable")
	}
	if err != nil {
		return err
	}
	// L'admin rappelle l'acheteur (rupture, adresse floue) : c'est le seul
	// endroit où le numéro est déchiffré pour un écran.
	if v.Telephone, err = s.Coffre.Dechiffrer(chiffre); err != nil {
		log.Printf("commande %s : numéro illisible", v.Code)
		v.Telephone = ""
	}
	rows, err := s.DB.Query(c.Context(),
		`SELECT nom, prix_unitaire, quantite FROM lignes_commande WHERE commande_id = $1 ORDER BY nom`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	v.Lignes = []ligneVue{}
	for rows.Next() {
		var l ligneVue
		if err := rows.Scan(&l.Nom, &l.PrixUnitaire, &l.Quantite); err != nil {
			return err
		}
		v.Lignes = append(v.Lignes, l)
	}
	c.Set("Cache-Control", "no-store")
	return c.JSON(v)
}

// AdminTransmettre relance la création de la course de livraison, y compris pour
// une commande mise « à vérifier » après un refus.
func (s *Serveur) AdminTransmettre(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	if _, err := s.DB.Exec(c.Context(), `UPDATE commandes SET statut = 'recue'
		WHERE id = $1 AND statut = 'a_verifier' AND course_id IS NULL`, id); err != nil {
		return err
	}
	if err := s.Transmettre(c.Context(), id); err != nil {
		return fiber.NewError(fiber.StatusBadGateway, "le service de livraison n'a pas accepté la course : "+err.Error())
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// AdminAnnuler : avant transmission, l'annulation est locale ; après, elle
// passe par la livraison, qui ne l'accepte que tant qu'aucun livreur n'est assigné.
func (s *Serveur) AdminAnnuler(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	var courseID *string
	var statut string
	err = s.DB.QueryRow(c.Context(),
		`SELECT course_id::text, statut FROM commandes WHERE id = $1`, id).Scan(&courseID, &statut)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "commande introuvable")
	}
	if err != nil {
		return err
	}
	if terminal(statut) {
		return fiber.NewError(fiber.StatusConflict, "commande déjà close")
	}
	if courseID == nil {
		if _, err := s.DB.Exec(c.Context(), `UPDATE commandes SET statut = 'annulee', updated_at = now()
			WHERE id = $1 AND course_id IS NULL`, id); err != nil {
			return err
		}
		return c.SendStatus(fiber.StatusNoContent)
	}
	if err := s.Livraison.Annuler(c.Context(), *courseID); err != nil {
		return fiber.NewError(fiber.StatusConflict,
			"un livreur a déjà pris la course : l'annulation se fait auprès de la compagnie de livraison")
	}
	_ = s.synchroniser(c.Context(), id, *courseID)
	return c.SendStatus(fiber.StatusNoContent)
}

// ---------- Quartiers ----------

type corpsQuartier struct {
	Nom       string  `json:"nom"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Actif     *bool   `json:"actif"`
}

func (q *corpsQuartier) valider() error {
	var err error
	if q.Nom, err = texte(q.Nom, 1, 80, "nom"); err != nil {
		return err
	}
	if q.Latitude < -90 || q.Latitude > 90 || q.Longitude < -180 || q.Longitude > 180 ||
		(q.Latitude == 0 && q.Longitude == 0) {
		return fiber.NewError(fiber.StatusBadRequest, "position invalide")
	}
	if q.Actif == nil {
		t := true
		q.Actif = &t
	}
	return nil
}

func (s *Serveur) AdminListerQuartiers(c *fiber.Ctx) error {
	rows, err := s.DB.Query(c.Context(),
		`SELECT id, nom, latitude, longitude, actif FROM quartiers ORDER BY nom`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type q struct {
		ID        uuid.UUID `json:"id"`
		Nom       string    `json:"nom"`
		Latitude  float64   `json:"latitude"`
		Longitude float64   `json:"longitude"`
		Actif     bool      `json:"actif"`
	}
	out := []q{}
	for rows.Next() {
		var x q
		if err := rows.Scan(&x.ID, &x.Nom, &x.Latitude, &x.Longitude, &x.Actif); err != nil {
			return err
		}
		out = append(out, x)
	}
	return c.JSON(out)
}

func (s *Serveur) AdminCreerQuartier(c *fiber.Ctx) error {
	var q corpsQuartier
	if err := c.BodyParser(&q); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "requête invalide")
	}
	if err := q.valider(); err != nil {
		return err
	}
	var id uuid.UUID
	err := s.DB.QueryRow(c.Context(), `INSERT INTO quartiers (nom, latitude, longitude, actif)
		VALUES ($1,$2,$3,$4) ON CONFLICT (nom) DO NOTHING RETURNING id`,
		q.Nom, q.Latitude, q.Longitude, *q.Actif).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusConflict, "ce quartier existe déjà")
	}
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id})
}

func (s *Serveur) AdminModifierQuartier(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	var q corpsQuartier
	if err := c.BodyParser(&q); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "requête invalide")
	}
	if err := q.valider(); err != nil {
		return err
	}
	tag, err := s.DB.Exec(c.Context(), `UPDATE quartiers SET nom=$2, latitude=$3, longitude=$4, actif=$5
		WHERE id=$1`, id, q.Nom, q.Latitude, q.Longitude, *q.Actif)
	if err != nil {
		return fiber.NewError(fiber.StatusConflict, "ce nom de quartier est déjà pris")
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusNotFound, "quartier introuvable")
	}
	return c.SendStatus(fiber.StatusNoContent)
}
