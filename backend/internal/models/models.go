package models

import (
	"time"

	"github.com/google/uuid"
)

type Role string

const (
	RoleCompagnie Role = "compagnie"
	RoleLivreur   Role = "livreur"
	// RoleDestinataire : le particulier qui reçoit le colis. Anciennement
	// « client » — le mot est devenu ambigu quand la compagnie a eu des
	// entreprises clientes.
	RoleDestinataire Role = "destinataire"
	// RolePartenaire : le compte principal d'une entreprise cliente. Il commande
	// et gère ses collaborateurs.
	RolePartenaire Role = "partenaire"
	// RoleCollaborateur : un employé du partenaire. Il commande au nom de son
	// entreprise, sans pouvoir en gérer les comptes.
	RoleCollaborateur Role = "collaborateur"
)

// PeutCommanderPourPartenaire dit si un rôle passe commande au nom d'un
// partenaire. Les deux rôles ont les mêmes droits sur les courses ; seule la
// gestion des collaborateurs les sépare.
func PeutCommanderPourPartenaire(r Role) bool {
	return r == RolePartenaire || r == RoleCollaborateur
}

type StatutLivreur string

const (
	LivreurOffline  StatutLivreur = "offline"
	LivreurDispo    StatutLivreur = "dispo"
	LivreurEnCourse StatutLivreur = "en_course"
)

type StatutCourse string

const (
	CourseEnAttente StatutCourse = "en_attente"
	CourseAssignee  StatutCourse = "assignee"
	CourseRecuperee StatutCourse = "recuperee"
	CourseEnRoute   StatutCourse = "en_route"
	CourseLivree    StatutCourse = "livree"
	CourseAnnulee   StatutCourse = "annulee"
	// CourseEchec : la remise n'a pas eu lieu (destinataire absent, adresse
	// introuvable, refus…). Terminal comme `annulee`, mais ne veut pas dire la
	// même chose : on a tenté, on n'a pas renoncé.
	CourseEchec StatutCourse = "echec_livraison"
)

// EstTerminal dit si la course est close : plus de livreur à mobiliser, plus
// de position à diffuser, plus de messagerie.
func (s StatutCourse) EstTerminal() bool {
	return s == CourseLivree || s == CourseAnnulee || s == CourseEchec
}

// transitionsAutorisees décrit le graphe complet des statuts — ce qui est
// possible tout court. Qui peut emprunter quelle arête est décidé plus bas,
// rôle par rôle : le graphe seul laissait un livreur annuler une course.
var transitionsAutorisees = map[StatutCourse][]StatutCourse{
	CourseEnAttente: {CourseAssignee, CourseAnnulee},
	// assignee → en_attente : la compagnie retire le livreur (malade, panne)
	// avant qu'il ait le colis ; la course retourne dans la file.
	CourseAssignee:  {CourseRecuperee, CourseAnnulee, CourseEnAttente},
	CourseRecuperee: {CourseEnRoute, CourseAnnulee, CourseEchec},
	CourseEnRoute:   {CourseLivree, CourseEchec},
}

func TransitionValide(de, vers StatutCourse) bool {
	for _, s := range transitionsAutorisees[de] {
		if s == vers {
			return true
		}
	}
	return false
}

// TransitionPourRole restreint le graphe à ce que chaque rôle peut décider.
//
//   - Le livreur fait avancer la course, ou constate un échec sur place. Il
//     n'annule pas et ne se retire pas lui-même : il signale, la compagnie
//     tranche.
//   - La compagnie annule (avant `en_route`), retire le livreur (avant la
//     récupération du colis) et peut déclarer un échec qu'on lui rapporte par
//     téléphone. Elle n'invente pas les étapes du livreur : récupérée, en
//     route et livrée restent à lui, sans quoi le journal attribuerait à
//     l'opérateur une remise qu'il n'a pas vue.
//   - Le partenaire n'annule que ce qui n'est pas encore pris en charge
//     (contrôlé à part, dans `AnnulerCoursePartenaire`).
//
// Un rôle absent du switch n'a droit à rien : un rôle ajouté plus tard sera
// refusé, pas admis par inadvertance.
func TransitionPourRole(role Role, de, vers StatutCourse) bool {
	if !TransitionValide(de, vers) {
		return false
	}
	switch role {
	case RoleLivreur:
		return vers == CourseRecuperee || vers == CourseEnRoute || vers == CourseLivree || vers == CourseEchec
	case RoleCompagnie:
		return vers == CourseAssignee || vers == CourseAnnulee || vers == CourseEnAttente || vers == CourseEchec
	case RolePartenaire, RoleCollaborateur:
		return de == CourseEnAttente && vers == CourseAnnulee
	}
	return false
}

// TransitionLivreurValide est gardée pour les appelants existants.
func TransitionLivreurValide(de, vers StatutCourse) bool {
	return TransitionPourRole(RoleLivreur, de, vers)
}

type Compagnie struct {
	ID        uuid.UUID `json:"id"`
	Nom       string    `json:"nom"`
	Statut    string    `json:"statut"`
	CreatedAt time.Time `json:"created_at"`
}

type ConfigTarifaire struct {
	ID                    uuid.UUID `json:"id"`
	CompagnieID           uuid.UUID `json:"compagnie_id"`
	AbonnementMensuel     float64   `json:"abonnement_mensuel"`
	LivreursInclus        int       `json:"livreurs_inclus"`
	CommissionPourcentage float64   `json:"commission_pourcentage"`
	Devise                string    `json:"devise"`
	ActiveAPartir         time.Time `json:"active_a_partir"`
	CreatedAt             time.Time `json:"created_at"`
}

type Livreur struct {
	ID            uuid.UUID     `json:"id"`
	CompagnieID   uuid.UUID     `json:"compagnie_id"`
	Nom           string        `json:"nom"`
	TelephoneHash string        `json:"-"`
	Statut        StatutLivreur `json:"statut"`
	CreatedAt     time.Time     `json:"created_at"`
}

type PositionLivreur struct {
	LivreurID uuid.UUID `json:"livreur_id"`
	Latitude  float64   `json:"latitude"`
	Longitude float64   `json:"longitude"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Destinataire — celui à qui le colis est remis.
type Destinataire struct {
	ID            uuid.UUID `json:"id"`
	Nom           string    `json:"nom"`
	TelephoneHash string    `json:"-"`
	CreatedAt     time.Time `json:"created_at"`
}

type Utilisateur struct {
	ID             uuid.UUID  `json:"id"`
	Role           Role       `json:"role"`
	Nom            *string    `json:"nom,omitempty"`
	TelephoneHash  string     `json:"-"`
	MotDePasseHash string     `json:"-"`
	CompagnieID    *uuid.UUID `json:"compagnie_id,omitempty"`
	LivreurID      *uuid.UUID `json:"livreur_id,omitempty"`
	DestinataireID *uuid.UUID `json:"destinataire_id,omitempty"`
	PartenaireID   *uuid.UUID `json:"partenaire_id,omitempty"`
	Actif          bool       `json:"actif"`
	CreatedAt      time.Time  `json:"created_at"`
}

// VisibiliteCollaborateurs décide de ce qu'un collaborateur voit des courses de
// son entreprise. Le choix appartient au partenaire, faute d'arbitrage du
// client : « entreprise » convient à une boutique où deux personnes se
// relaient, « personnelle » à une structure où chacun suit ses propres envois.
type VisibiliteCollaborateurs string

const (
	VisibiliteEntreprise  VisibiliteCollaborateurs = "entreprise"
	VisibilitePersonnelle VisibiliteCollaborateurs = "personnelle"
)

// Partenaire — une entreprise cliente d'une compagnie de livraison.
type Partenaire struct {
	ID          uuid.UUID `json:"id"`
	CompagnieID uuid.UUID `json:"compagnie_id"`
	Nom         string    `json:"nom"`
	// Repere plutôt qu'adresse postale : à Ouagadougou, la plupart des
	// commerces n'ont pas d'adresse normalisée.
	Repere        *string                  `json:"repere,omitempty"`
	TelephoneHash *string                  `json:"-"`
	Statut        string                   `json:"statut"`
	Visibilite    VisibiliteCollaborateurs `json:"visibilite_collaborateurs"`
	// Type : `entreprise` (une boutique, avec ses collaborateurs) ou
	// `particulier` (inscrit seul depuis le lien public de la compagnie).
	Type      TypePartenaire `json:"type"`
	CreatedAt time.Time      `json:"created_at"`

	// Renseignés par les vues de liste, pas par la table.
	NbCollaborateurs int `json:"nb_collaborateurs"`
	NbCourses        int `json:"nb_courses"`
	// PrixParKg : tarif au poids en vigueur, nul si le partenaire suit le
	// barème de la compagnie. Lu dans `tarifs_partenaires`.
	PrixParKg *int `json:"prix_par_kg,omitempty"`
}

// TypePartenaire distingue une entreprise cliente d'un particulier.
type TypePartenaire string

const (
	PartenaireEntreprise  TypePartenaire = "entreprise"
	PartenaireParticulier TypePartenaire = "particulier"
)

// Collaborateur — vue d'un compte rattaché à un partenaire, telle que
// l'affiche l'écran de gestion. Ni numéro ni empreinte n'en sortent.
type Collaborateur struct {
	ID        uuid.UUID `json:"id"`
	Nom       string    `json:"nom"`
	Role      Role      `json:"role"`
	Actif     bool      `json:"actif"`
	NbCourses int       `json:"nb_courses"`
	CreatedAt time.Time `json:"created_at"`
}

// Invitation — un collaborateur convié mais dont le compte n'existe pas encore.
type Invitation struct {
	ID        uuid.UUID `json:"id"`
	Nom       string    `json:"nom"`
	ExpireAt  time.Time `json:"expire_at"`
	CreatedAt time.Time `json:"created_at"`
	// Le code n'est renvoyé qu'à sa création, jamais relu : seul son hash est
	// conservé. Le partenaire doit le transmettre lui-même à l'invité.
	Code string `json:"code,omitempty"`
}

type Course struct {
	ID             uuid.UUID    `json:"id"`
	CompagnieID    uuid.UUID    `json:"compagnie_id"`
	DestinataireID uuid.UUID    `json:"destinataire_id"`
	LivreurID      *uuid.UUID   `json:"livreur_id,omitempty"`
	Statut         StatutCourse `json:"statut"`
	AdresseDepart  string       `json:"adresse_depart"`
	AdresseArrivee string       `json:"adresse_arrivee"`
	// MotifCloture n'est renseigné que par la liste de la compagnie, pour une
	// course annulée par elle ou en échec de livraison.
	MotifCloture *string   `json:"motif_cloture,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type SessionMasquage struct {
	ID            uuid.UUID `json:"id"`
	CourseID      uuid.UUID `json:"course_id"`
	NumeroVirtuel *string   `json:"numero_virtuel,omitempty"`
	ExpireAt      time.Time `json:"expire_at"`
	CreatedAt     time.Time `json:"created_at"`
}
