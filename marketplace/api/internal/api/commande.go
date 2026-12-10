package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"toole-marketplace/internal/commandes"
	"toole-marketplace/internal/livraison"
	"toole-marketplace/internal/securite"
)

// Statuts d'une commande Toolé. Avant transmission, ils sont à Toolé ;
// ensuite, ce sont ceux de la course de livraison, recopiés tels quels.
const (
	StatutRecue     = "recue"      // enregistrée, course de livraison pas encore créée
	StatutAVerifier = "a_verifier" // le service de livraison a refusé la course : un humain regarde
)

func terminal(statut string) bool {
	return statut == "livree" || statut == "annulee" || statut == "echec_livraison"
}

// suiviEnDirect : le service de livraison ne relaie la position que pendant ces statuts.
func suiviEnDirect(statut string) bool {
	return statut == "assignee" || statut == "recuperee" || statut == "en_route"
}

type demandePanier struct {
	Lignes     []commandes.LignePanier `json:"lignes"`
	QuartierID *uuid.UUID              `json:"quartier_id"`
	Latitude   *float64                `json:"latitude"`
	Longitude  *float64                `json:"longitude"`
}

type boutiqueRetrait struct {
	Nom string
	livraison.Point
}

// preparer valide le panier, lit les prix en base, demande les frais à
// la livraison et rend les totaux. C'est le seul chemin vers un total : le devis
// et la commande l'empruntent tous deux.
func (s *Serveur) preparer(ctx context.Context, d demandePanier) (commandes.Totaux, error) {
	var vide commandes.Totaux
	if len(d.Lignes) == 0 || len(d.Lignes) > 2*commandes.LignesMax {
		return vide, fiber.NewError(fiber.StatusBadRequest, "panier invalide")
	}
	ids := make([]uuid.UUID, 0, len(d.Lignes))
	for _, l := range d.Lignes {
		ids = append(ids, l.ArticleID)
	}
	rows, err := s.DB.Query(ctx, `
		SELECT a.id, a.boutique_id, a.nom, a.prix, a.disponible, b.active
		FROM articles a JOIN boutiques b ON b.id = a.boutique_id
		WHERE a.id = ANY($1)`, ids)
	if err != nil {
		return vide, err
	}
	articles := map[uuid.UUID]commandes.ArticleTarif{}
	for rows.Next() {
		var a commandes.ArticleTarif
		if err := rows.Scan(&a.ID, &a.BoutiqueID, &a.Nom, &a.Prix, &a.Disponible, &a.BoutiqueActive); err != nil {
			rows.Close()
			return vide, err
		}
		articles[a.ID] = a
	}
	rows.Close()

	// Premier passage sans frais : valide le panier et désigne la boutique,
	// avant de déranger le service de livraison.
	t, err := commandes.Calculer(d.Lignes, articles, 0)
	if err != nil {
		return vide, erreurPanier(err)
	}

	var b livraison.Point
	err = s.DB.QueryRow(ctx, `SELECT adresse, latitude, longitude FROM boutiques WHERE id = $1`,
		t.BoutiqueID).Scan(&b.Adresse, &b.Lat, &b.Lon)
	if err != nil {
		return vide, err
	}

	var arrivee livraison.Point
	switch {
	case d.Latitude != nil && d.Longitude != nil:
		if *d.Latitude < -90 || *d.Latitude > 90 || *d.Longitude < -180 || *d.Longitude > 180 {
			return vide, fiber.NewError(fiber.StatusBadRequest, "position invalide")
		}
		arrivee.Lat, arrivee.Lon = d.Latitude, d.Longitude
	case d.QuartierID != nil:
		var lat, lon float64
		err := s.DB.QueryRow(ctx, `SELECT latitude, longitude FROM quartiers WHERE id = $1 AND actif`,
			*d.QuartierID).Scan(&lat, &lon)
		if errors.Is(err, pgx.ErrNoRows) {
			return vide, fiber.NewError(fiber.StatusBadRequest, "quartier inconnu")
		}
		if err != nil {
			return vide, err
		}
		arrivee.Lat, arrivee.Lon = &lat, &lon
	default:
		return vide, fiber.NewError(fiber.StatusBadRequest,
			"choisissez votre quartier ou partagez votre position")
	}

	est, err := s.Livraison.Estimer(ctx, b, arrivee)
	if err != nil {
		log.Printf("estimation de livraison indisponible : %v", err)
		return vide, fiber.NewError(fiber.StatusServiceUnavailable,
			"le prix de la livraison est momentanément indisponible, réessayez dans un instant")
	}
	if !est.Disponible || est.Prix == nil {
		raison := "la livraison n'est pas disponible pour cette adresse"
		if est.Raison != "" {
			raison = est.Raison
		}
		return vide, fiber.NewError(fiber.StatusUnprocessableEntity, raison)
	}

	t, err = commandes.Calculer(d.Lignes, articles, *est.Prix)
	if err != nil {
		return vide, erreurPanier(err)
	}
	return t, nil
}

func erreurPanier(err error) error {
	var ep *commandes.ErreurPanier
	if errors.As(err, &ep) {
		return fiber.NewError(fiber.StatusUnprocessableEntity, ep.Message)
	}
	return err
}

// Devis : les totaux tels que le serveur les calculera — ce que l'écran du
// panier affiche avant la validation.
func (s *Serveur) Devis(c *fiber.Ctx) error {
	var d demandePanier
	if err := c.BodyParser(&d); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "requête invalide")
	}
	t, err := s.preparer(c.Context(), d)
	if err != nil {
		return err
	}
	return c.JSON(t)
}

type demandeCommande struct {
	demandePanier
	Nom          string `json:"nom"`
	Telephone    string `json:"telephone"`
	Adresse      string `json:"adresse"`
	Repere       string `json:"repere"`
	Note         string `json:"note"`
	TotalAttendu *int   `json:"total_attendu"`
	// Champ piège : invisible pour un humain, rempli par les robots qui
	// complètent tous les champs d'un formulaire.
	SiteWeb string `json:"site_web"`
}

// texte nettoie un champ libre (espaces, caractères de contrôle) et en
// borne la longueur en caractères, pas en octets : « Ouédraogo » compte 9.
func texte(s string, min, max int, champ string) (string, error) {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\n' {
			return -1
		}
		return r
	}, s))
	n := utf8.RuneCountInString(s)
	if n < min {
		return "", fiber.NewError(fiber.StatusBadRequest, champ+" manquant ou trop court")
	}
	if n > max {
		return "", fiber.NewError(fiber.StatusBadRequest, champ+" trop long")
	}
	return s, nil
}

func (s *Serveur) Commander(c *fiber.Ctx) error {
	var d demandeCommande
	if err := c.BodyParser(&d); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "requête invalide")
	}
	if d.SiteWeb != "" {
		return fiber.NewError(fiber.StatusBadRequest, "requête invalide")
	}
	var err error
	if d.Nom, err = texte(d.Nom, 2, 120, "nom"); err != nil {
		return err
	}
	if d.Adresse, err = texte(d.Adresse, 3, 300, "adresse"); err != nil {
		return err
	}
	if d.Repere, err = texte(d.Repere, 0, 300, "point de repère"); err != nil {
		return err
	}
	if d.Note, err = texte(d.Note, 0, 500, "note"); err != nil {
		return err
	}
	tel, err := securite.NormaliserTelephone(d.Telephone)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	empreinte := s.Coffre.Empreinte(tel)

	// Anti-spam par numéro, en plus de la limite par IP.
	if !s.compter(c.Context(), "tel:"+empreinte, 5, time.Hour) {
		return fiber.NewError(fiber.StatusTooManyRequests,
			"trop de commandes pour ce numéro, réessayez plus tard")
	}

	ctx := c.Context()
	t, err := s.preparer(ctx, d.demandePanier)
	if err != nil {
		return err
	}
	// L'acheteur a validé un total : s'il a changé entre-temps (prix modifié,
	// barème de livraison republié), on le lui dit au lieu de facturer en silence.
	if d.TotalAttendu != nil && *d.TotalAttendu != t.Total {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{
			"error":  "le total a changé, vérifiez-le avant de confirmer",
			"totaux": t,
		})
	}

	chiffre, err := s.Coffre.Chiffrer(tel)
	if err != nil {
		return err
	}
	jeton, err := securite.JetonAleatoire(16)
	if err != nil {
		return err
	}

	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var n int64
	if err := tx.QueryRow(ctx,
		`UPDATE compteurs SET valeur = valeur + 1 WHERE nom = 'commandes' RETURNING valeur`).Scan(&n); err != nil {
		return err
	}
	code := "TL-" + strconv.FormatInt(n, 10)
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO commandes (code, jeton_suivi, boutique_id, acheteur_nom, telephone_hash,
			telephone_chiffre, adresse, repere, quartier_id, latitude, longitude, note,
			sous_total, frais_livraison, total)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15) RETURNING id`,
		code, jeton, t.BoutiqueID, d.Nom, empreinte, chiffre, d.Adresse, d.Repere, d.QuartierID,
		d.Latitude, d.Longitude, d.Note, t.SousTotal, t.FraisLivraison, t.Total).Scan(&id)
	if err != nil {
		return err
	}
	for _, l := range t.Lignes {
		if _, err := tx.Exec(ctx, `
			INSERT INTO lignes_commande (commande_id, article_id, nom, prix_unitaire, quantite)
			VALUES ($1,$2,$3,$4,$5)`, id, l.ArticleID, l.Nom, l.PrixUnitaire, l.Quantite); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	// La commande est enregistrée : elle ne sera pas perdue même si la livraison ne
	// répond pas maintenant. La boucle de fond la retransmettra.
	tctx, annuler := context.WithTimeout(context.Background(), 15*time.Second)
	defer annuler()
	statut := StatutRecue
	if err := s.Transmettre(tctx, id); err == nil {
		_ = s.DB.QueryRow(tctx, `SELECT statut FROM commandes WHERE id = $1`, id).Scan(&statut)
	}

	log.Printf("commande %s créée (%d lignes)", code, len(t.Lignes)) // aucune donnée personnelle
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"code": code, "jeton_suivi": jeton, "statut": statut, "totaux": t,
	})
}

// Transmettre crée la course de livraison d'une commande qui n'en a pas encore.
//
// Le verrou FOR UPDATE SKIP LOCKED est tenu pendant l'appel à la livraison : la
// requête de l'acheteur et la boucle de fond ne peuvent pas transmettre la
// même commande deux fois — deux courses pour un colis enverraient deux
// livreurs.
func (s *Serveur) Transmettre(ctx context.Context, id uuid.UUID) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var (
		code, nom, adresse, repere, note string
		chiffre                          []byte
		lat, lon, qlat, qlon             *float64
		quartier                         *string
		total, nbArticles                int
		b                                boutiqueRetrait
	)
	err = tx.QueryRow(ctx, `
		SELECT c.code, c.acheteur_nom, c.telephone_chiffre, c.adresse, c.repere, c.note,
		       c.latitude, c.longitude, q.latitude, q.longitude, q.nom, c.total,
		       (SELECT COALESCE(sum(quantite), 0)::int FROM lignes_commande WHERE commande_id = c.id),
		       b.nom, b.adresse, b.repere, b.latitude, b.longitude
		FROM commandes c
		JOIN boutiques b ON b.id = c.boutique_id
		LEFT JOIN quartiers q ON q.id = c.quartier_id
		WHERE c.id = $1 AND c.course_id IS NULL AND c.statut = 'recue'
		FOR UPDATE OF c SKIP LOCKED`, id).
		Scan(&code, &nom, &chiffre, &adresse, &repere, &note, &lat, &lon, &qlat, &qlon, &quartier,
			&total, &nbArticles, &b.Nom, &b.Adresse, &b.Repere, &b.Lat, &b.Lon)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // déjà transmise, ou en cours ailleurs
	}
	if err != nil {
		return err
	}
	tel, err := s.Coffre.Dechiffrer(chiffre)
	if err != nil {
		return err
	}

	arrivee := livraison.Point{Adresse: adresse, Repere: repere, Lat: lat, Lon: lon}
	if quartier != nil {
		arrivee.Adresse = adresse + ", " + *quartier
		if lat == nil {
			arrivee.Lat, arrivee.Lon = qlat, qlon
		}
	}
	depart := b.Point
	depart.Adresse = b.Nom + " — " + b.Adresse

	pluriel := ""
	if nbArticles > 1 {
		pluriel = "s"
	}
	course, err := s.Livraison.CreerCourse(ctx, livraison.DemandeCourse{
		DestinataireNom:       nom,
		DestinataireTelephone: tel,
		Depart:                depart,
		Arrivee:               arrivee,
		// Qui encaisse et comment l'argent revient à la boutique n'est pas
		// encore tranché : on dit le montant et le mode, sans plus.
		Description: fmt.Sprintf("Commande Toolé %s · %d article%s · Montant de la commande : %s FCFA, paiement à la livraison",
			code, nbArticles, pluriel, FormaterFCFA(total)),
		Instructions: note,
	})
	if err != nil {
		statut := StatutRecue
		message := "service de livraison injoignable"
		var ef *livraison.ErreurLivraison
		if errors.As(err, &ef) {
			message = fmt.Sprintf("le service de livraison a répondu %d : %s", ef.Statut, ef.Message)
		}
		if livraison.Definitive(err) {
			statut = StatutAVerifier // rejouer ne changerait rien
		}
		_, _ = tx.Exec(ctx, `UPDATE commandes SET transmission_essais = transmission_essais + 1,
			transmission_erreur = $2, statut = $3, updated_at = now() WHERE id = $1`, id, message, statut)
		_ = tx.Commit(ctx)
		log.Printf("commande %s : transmission au service de livraison échouée : %v", code, err)
		return err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE commandes SET course_id = $2, course_numero = $3, course_statut = $4,
			statut = $4, transmission_erreur = NULL, transmission_essais = transmission_essais + 1,
			updated_at = now()
		WHERE id = $1`, id, course.ID, course.Numero, course.Statut); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	// Le lien de suivi de la livraison est un plus : son absence n'invalide rien.
	if lien, err := s.Livraison.LienSuivi(ctx, course.ID); err == nil && lien != "" {
		_, _ = s.DB.Exec(ctx, `UPDATE commandes SET url_suivi_direct = $2 WHERE id = $1`, id, lien)
	}
	return nil
}

// synchroniser recopie le statut de la course de livraison.
func (s *Serveur) synchroniser(ctx context.Context, id uuid.UUID, courseID string) error {
	co, err := s.Livraison.LireCourse(ctx, courseID)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(ctx, `UPDATE commandes SET course_statut = $2, statut = $2, updated_at = now()
		WHERE id = $1`, id, co.Statut)
	return err
}

// Boucle : retransmet les commandes en souffrance et rafraîchit les statuts
// des commandes en cours. 30 s : assez pour un suivi lisible, assez lent
// pour ne pas charger le service de livraison.
func (s *Serveur) Boucle(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		s.Passe(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Passe : un tour de la boucle (exporté pour les tests).
func (s *Serveur) Passe(ctx context.Context) {
	for _, p := range s.lireIDs(ctx, `SELECT id, '' FROM commandes
		WHERE course_id IS NULL AND statut = 'recue' AND transmission_essais < 20
		  AND created_at > now() - interval '2 days'
		ORDER BY created_at LIMIT 10`) {
		c, annuler := context.WithTimeout(ctx, 15*time.Second)
		_ = s.Transmettre(c, p.id)
		annuler()
	}
	for _, p := range s.lireIDs(ctx, `SELECT id, course_id::text FROM commandes
		WHERE course_id IS NOT NULL
		  AND statut NOT IN ('livree', 'annulee', 'echec_livraison')
		  AND updated_at < now() - interval '20 seconds'
		ORDER BY updated_at LIMIT 30`) {
		c, annuler := context.WithTimeout(ctx, 10*time.Second)
		if err := s.synchroniser(c, p.id, p.course); err != nil {
			log.Printf("synchronisation d'une commande échouée : %v", err)
		}
		annuler()
	}
}

type paire struct {
	id     uuid.UUID
	course string
}

func (s *Serveur) lireIDs(ctx context.Context, sql string) []paire {
	rows, err := s.DB.Query(ctx, sql)
	if err != nil {
		log.Printf("boucle : %v", err)
		return nil
	}
	defer rows.Close()
	var out []paire
	for rows.Next() {
		var p paire
		if rows.Scan(&p.id, &p.course) == nil {
			out = append(out, p)
		}
	}
	return out
}

type ligneVue struct {
	Nom          string `json:"nom"`
	PrixUnitaire int    `json:"prix_unitaire"`
	Quantite     int    `json:"quantite"`
}

type vueSuivi struct {
	Code            string     `json:"code"`
	Statut          string     `json:"statut"`
	Boutique        string     `json:"boutique"`
	Quartier        *string    `json:"quartier,omitempty"`
	Lignes          []ligneVue `json:"lignes"`
	SousTotal       int        `json:"sous_total"`
	Frais           int        `json:"frais_livraison"`
	Total           int        `json:"total"`
	Paiement        string     `json:"paiement"`
	NumeroLivraison *string    `json:"numero_livraison,omitempty"`
	URLSuiviDirect  *string    `json:"url_suivi_direct,omitempty"`
	CreeLe          time.Time  `json:"cree_le"`
}

// Suivi : la page de l'acheteur, sans compte. Le lien se transfère (WhatsApp) :
// on n'y met ni nom, ni téléphone, ni adresse — seulement ce qui sert à
// attendre son colis.
func (s *Serveur) Suivi(c *fiber.Ctx) error {
	jeton := c.Params("jeton")
	if len(jeton) < 16 || len(jeton) > 40 {
		return fiber.NewError(fiber.StatusNotFound, "commande introuvable")
	}
	ctx := c.Context()
	var (
		id       uuid.UUID
		v        vueSuivi
		courseID *string
		majIlYA  float64
	)
	err := s.DB.QueryRow(ctx, `
		SELECT c.id, c.code, c.statut, b.nom, q.nom, c.sous_total, c.frais_livraison, c.total,
		       c.course_numero, c.url_suivi_direct, c.course_id::text, c.created_at,
		       extract(epoch FROM now() - c.updated_at)::float8
		FROM commandes c JOIN boutiques b ON b.id = c.boutique_id
		LEFT JOIN quartiers q ON q.id = c.quartier_id
		WHERE c.jeton_suivi = $1`, jeton).
		Scan(&id, &v.Code, &v.Statut, &v.Boutique, &v.Quartier, &v.SousTotal, &v.Frais, &v.Total,
			&v.NumeroLivraison, &v.URLSuiviDirect, &courseID, &v.CreeLe, &majIlYA)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "commande introuvable")
	}
	if err != nil {
		return err
	}

	// Rafraîchit à la demande si le dernier relevé a plus de 20 s, sans
	// faire attendre l'acheteur plus de 4 s si la livraison traîne.
	if courseID != nil && !terminal(v.Statut) && majIlYA > 20 {
		sctx, annuler := context.WithTimeout(context.Background(), 4*time.Second)
		if s.synchroniser(sctx, id, *courseID) == nil {
			_ = s.DB.QueryRow(sctx, `SELECT statut FROM commandes WHERE id = $1`, id).Scan(&v.Statut)
		}
		annuler()
	}
	if !suiviEnDirect(v.Statut) {
		v.URLSuiviDirect = nil
	}

	rows, err := s.DB.Query(ctx, `SELECT nom, prix_unitaire, quantite FROM lignes_commande
		WHERE commande_id = $1 ORDER BY nom`, id)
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
	v.Paiement = "à la livraison"
	c.Set("Cache-Control", "no-store")
	return c.JSON(v)
}

// RetrouverCommande : code + numéro, les deux ensemble. Le code seul est
// séquentiel (TL-1042, TL-1043…) et se devinerait.
func (s *Serveur) RetrouverCommande(c *fiber.Ctx) error {
	var d struct {
		Code      string `json:"code"`
		Telephone string `json:"telephone"`
	}
	if err := c.BodyParser(&d); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "requête invalide")
	}
	code := strings.ToUpper(strings.TrimSpace(d.Code))
	if !strings.HasPrefix(code, "TL-") {
		code = "TL-" + code
	}
	tel, err := securite.NormaliserTelephone(d.Telephone)
	if err != nil || len(code) > 20 {
		return fiber.NewError(fiber.StatusNotFound, "aucune commande ne correspond")
	}
	var jeton string
	err = s.DB.QueryRow(c.Context(),
		`SELECT jeton_suivi FROM commandes WHERE code = $1 AND telephone_hash = $2`,
		code, s.Coffre.Empreinte(tel)).Scan(&jeton)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "aucune commande ne correspond")
	}
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"jeton_suivi": jeton})
}

// FormaterFCFA : 12500 → « 12 500 », espace fine insécable comme à l'écran.
func FormaterFCFA(n int) string {
	s := strconv.Itoa(n)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteRune(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}
