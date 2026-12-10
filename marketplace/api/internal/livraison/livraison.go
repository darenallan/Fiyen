// Package livraison est le pont vers la plateforme de livraison.
//
// Toolé y est un **compte partenaire** de la compagnie qui livre : chaque
// commande devient une course par POST /api/commandes, exactement comme si
// un employé de la boutique l'avait saisie dans l'espace partenaire. Toolé
// hérite ainsi, sans les réécrire, du numéro FY-…, de l'assignation, du
// suivi GPS, du masquage du numéro et du lien de suivi public.
//
// Le prix de la livraison vient aussi du service de livraison (GET /api/commandes/estimation) :
// Toolé ne stocke aucun tarif, pour que les deux applications affichent
// toujours le même prix.
package livraison

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

// Point : une adresse verbale, un repère, et un point GPS facultatif.
type Point struct {
	Adresse string
	Repere  string
	Lat     *float64
	Lon     *float64
}

type Estimation struct {
	Disponible bool     `json:"disponible"`
	Prix       *int     `json:"prix,omitempty"`
	Devise     string   `json:"devise,omitempty"`
	DistanceKm *float64 `json:"distance_km,omitempty"`
	Raison     string   `json:"raison,omitempty"`
}

type DemandeCourse struct {
	DestinataireNom       string
	DestinataireTelephone string
	Depart, Arrivee       Point
	Description           string
	Instructions          string
}

type Course struct {
	ID         string `json:"id"`
	Numero     string `json:"numero"`
	Statut     string `json:"statut"`
	PrixEstime *int   `json:"prix_estime,omitempty"`
}

// Livraison est ce dont Toolé a besoin du service de livraison — et rien de plus.
type Livraison interface {
	Estimer(ctx context.Context, depart, arrivee Point) (Estimation, error)
	CreerCourse(ctx context.Context, d DemandeCourse) (Course, error)
	LireCourse(ctx context.Context, id string) (Course, error)
	LienSuivi(ctx context.Context, id string) (string, error)
	// Annuler n'aboutit que tant que la course est en_attente (règle de la livraison :
	// une fois un livreur assigné, c'est la compagnie qui tranche).
	Annuler(ctx context.Context, id string) error
}

var ErrNonConfigure = errors.New("pont la livraison non configuré (LIVRAISON_URL)")

// NonConfigure refuse tout, explicitement. Même doctrine que la livraison pour le
// PSTN ou les SMS : simuler une course donnerait l'illusion d'une livraison.
type NonConfigure struct{}

func (NonConfigure) Estimer(context.Context, Point, Point) (Estimation, error) {
	return Estimation{}, ErrNonConfigure
}
func (NonConfigure) CreerCourse(context.Context, DemandeCourse) (Course, error) {
	return Course{}, ErrNonConfigure
}
func (NonConfigure) LireCourse(context.Context, string) (Course, error) {
	return Course{}, ErrNonConfigure
}
func (NonConfigure) LienSuivi(context.Context, string) (string, error) {
	return "", ErrNonConfigure
}
func (NonConfigure) Annuler(context.Context, string) error { return ErrNonConfigure }

func (c *Client) Annuler(ctx context.Context, id string) error {
	return c.appel(ctx, http.MethodPost, "/api/commandes/"+url.PathEscape(id)+"/annuler", nil, nil)
}

// Client parle à l'API la livraison avec les identifiants du compte partenaire.
type Client struct {
	base       string
	telephone  string
	motDePasse string
	http       *http.Client

	mu      sync.Mutex
	jeton   string
	refresh string
}

func NouveauClient(base, telephone, motDePasse string) *Client {
	return &Client{
		base: base, telephone: telephone, motDePasse: motDePasse,
		http: &http.Client{Timeout: 12 * time.Second},
	}
}

// ErreurLivraison porte le statut HTTP rendu par la livraison, pour distinguer un refus
// (4xx : la demande est mauvaise, la rejouer ne sert à rien) d'une panne.
type ErreurLivraison struct {
	Statut  int
	Message string
}

func (e *ErreurLivraison) Error() string {
	return fmt.Sprintf("livraison %d : %s", e.Statut, e.Message)
}

// Definitive dit si rejouer la demande est inutile.
func Definitive(err error) bool {
	var e *ErreurLivraison
	return errors.As(err, &e) && e.Statut >= 400 && e.Statut < 500 &&
		e.Statut != http.StatusUnauthorized && e.Statut != http.StatusTooManyRequests
}

func (c *Client) connecter(ctx context.Context) error {
	// Renouvellement d'abord : la connexion est limitée à 10 essais par
	// fenêtre côté la livraison, le renouvellement ne l'est pas autant.
	if c.refresh != "" {
		var r struct {
			Token        string `json:"token"`
			RefreshToken string `json:"refresh_token"`
		}
		if err := c.brut(ctx, http.MethodPost, "/api/auth/refresh", "",
			map[string]string{"refresh_token": c.refresh}, &r); err == nil && r.Token != "" {
			c.jeton, c.refresh = r.Token, r.RefreshToken
			return nil
		}
	}
	var r struct {
		Token        string `json:"token"`
		RefreshToken string `json:"refresh_token"`
		Role         string `json:"role"`
	}
	if err := c.brut(ctx, http.MethodPost, "/api/auth/login", "",
		map[string]string{"telephone": c.telephone, "mot_de_passe": c.motDePasse}, &r); err != nil {
		return fmt.Errorf("connexion à la livraison : %w", err)
	}
	if r.Role != "partenaire" && r.Role != "collaborateur" {
		return fmt.Errorf("le compte la livraison de Toolé doit être un partenaire (rôle reçu : %q)", r.Role)
	}
	c.jeton, c.refresh = r.Token, r.RefreshToken
	return nil
}

// appel ajoute le jeton, et se reconnecte une fois sur 401 (jeton de 30 min
// expiré) avant de rejouer.
func (c *Client) appel(ctx context.Context, methode, chemin string, corps, sortie any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.jeton == "" {
		if err := c.connecter(ctx); err != nil {
			return err
		}
	}
	err := c.brut(ctx, methode, chemin, c.jeton, corps, sortie)
	var e *ErreurLivraison
	if errors.As(err, &e) && e.Statut == http.StatusUnauthorized {
		c.jeton = ""
		if err := c.connecter(ctx); err != nil {
			return err
		}
		return c.brut(ctx, methode, chemin, c.jeton, corps, sortie)
	}
	return err
}

func (c *Client) brut(ctx context.Context, methode, chemin, jeton string, corps, sortie any) error {
	var lecteur io.Reader
	if corps != nil {
		b, err := json.Marshal(corps)
		if err != nil {
			return err
		}
		lecteur = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, methode, c.base+chemin, lecteur)
	if err != nil {
		return err
	}
	if corps != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if jeton != "" {
		req.Header.Set("Authorization", "Bearer "+jeton)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	donnees, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		var m struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(donnees, &m)
		return &ErreurLivraison{Statut: resp.StatusCode, Message: m.Error}
	}
	if sortie != nil {
		return json.Unmarshal(donnees, sortie)
	}
	return nil
}

func (c *Client) Estimer(ctx context.Context, dep, arr Point) (Estimation, error) {
	if dep.Lat == nil || dep.Lon == nil || arr.Lat == nil || arr.Lon == nil {
		return Estimation{Raison: "point de départ ou d'arrivée inconnu"}, nil
	}
	q := url.Values{}
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', 6, 64) }
	q.Set("lat_depart", f(*dep.Lat))
	q.Set("lon_depart", f(*dep.Lon))
	q.Set("lat_arrivee", f(*arr.Lat))
	q.Set("lon_arrivee", f(*arr.Lon))
	var e Estimation
	err := c.appel(ctx, http.MethodGet, "/api/commandes/estimation?"+q.Encode(), nil, &e)
	return e, err
}

func (c *Client) CreerCourse(ctx context.Context, d DemandeCourse) (Course, error) {
	corps := map[string]any{
		"destinataire_nom":       d.DestinataireNom,
		"destinataire_telephone": d.DestinataireTelephone,
		"adresse_depart":         d.Depart.Adresse,
		"repere_depart":          d.Depart.Repere,
		"latitude_depart":        d.Depart.Lat,
		"longitude_depart":       d.Depart.Lon,
		"adresse_arrivee":        d.Arrivee.Adresse,
		"repere_arrivee":         d.Arrivee.Repere,
		"latitude_arrivee":       d.Arrivee.Lat,
		"longitude_arrivee":      d.Arrivee.Lon,
		"description_colis":      d.Description,
		"instructions":           d.Instructions,
	}
	var co Course
	err := c.appel(ctx, http.MethodPost, "/api/commandes", corps, &co)
	return co, err
}

func (c *Client) LireCourse(ctx context.Context, id string) (Course, error) {
	var co Course
	err := c.appel(ctx, http.MethodGet, "/api/commandes/"+url.PathEscape(id), nil, &co)
	return co, err
}

func (c *Client) LienSuivi(ctx context.Context, id string) (string, error) {
	var r struct {
		URLSuivi string `json:"url_suivi"`
	}
	err := c.appel(ctx, http.MethodPost, "/api/commandes/"+url.PathEscape(id)+"/lien-partage", nil, &r)
	return r.URLSuivi, err
}
