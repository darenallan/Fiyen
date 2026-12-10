/**
 * Démo de l'espace partenaire (VITE_DEMO=1) : la Pharmacie du Progrès.
 *
 * Deux comptes : le compte principal (gère collaborateurs et notifications) et
 * une collaboratrice, Mariam Kaboré (commande, ne gère rien). Une invitation
 * est en attente pour montrer l'activation par code.
 *
 * Toute commande — celles du jeu de départ comme celles passées pendant la
 * démo — avance seule jusqu'à la livraison, annonce chaque étape sur la socket
 * d'évènements et fait bouger le livreur sur la carte. Comme le vrai serveur,
 * le partenaire ne lit jamais le nom du livreur, ni dans la position ni sur le
 * reçu.
 */
import { ErreurDemo, installer, jetonDemo, maintenant, nouvelId, surTrace, type PriseServeur } from './simulateur';
import { CODE_COMPAGNIE_DEMO, IDENTIFIANTS_COLLABORATRICE, IDENTIFIANTS_DEMO, INVITATION_DEMO, PROFIL_DEMO } from './identifiants';
import type {
  Collaborateur,
  Commande,
  Destinataire,
  EvenementJournal,
  Invitation,
  Partenaire,
  PreferenceNotification,
  Preuve,
  StatutCourse,
} from '../api';

/**
 * Profil « kg » : un grossiste que la compagnie facture au kilo. Même
 * mécanique que la pharmacie, mais le poids fait le prix, et le livreur pèse
 * au retrait : un colis plus lourd que déclaré est recalculé, l'écart lu sur
 * la facture.
 */
const KG = PROFIL_DEMO === 'kg';
const PRIX_KG = 250;
/** Centièmes de kilo entiers, arrondi au franc supérieur, comme le serveur. */
const auPoids = (kg: number) => Math.ceil((Math.round(kg * 100) * PRIX_KG) / 100);

const PRINCIPAL = KG ? 'Sahel Distribution' : 'Pharmacie du Progrès';
const COLLABORATRICE = KG ? 'Issouf Ouattara' : 'Mariam Kaboré';
const DEPART = KG
  ? { adresse: 'Sahel Distribution, Kossodo, entrepôt n° 4', repere: 'Portail gris, après le dépôt de gaz', lat: 12.4049, lon: -1.4727 }
  : {
      adresse: 'Pharmacie du Progrès, avenue Kwame Nkrumah',
      repere: 'Face à la station, enseigne verte',
      lat: 12.3712,
      lon: -1.5199,
    };

// ---------------------------------------------------------------- barème (paliers)

const BAREME = { paliers: [[3, 1000], [8, 1500], [15, 2500]] as const, detour: 1.3, arrondi: 50 };

function distanceKm(latA: number, lonA: number, latB: number, lonB: number) {
  const r = Math.PI / 180;
  const h =
    Math.sin(((latB - latA) * r) / 2) ** 2 +
    Math.cos(latA * r) * Math.cos(latB * r) * Math.sin(((lonB - lonA) * r) / 2) ** 2;
  return 2 * 6371 * Math.asin(Math.sqrt(h)) * BAREME.detour;
}
function prixPour(km: number): number | null {
  const p = BAREME.paliers.find(([max]) => km <= max);
  return p ? Math.ceil(p[1] / BAREME.arrondi) * BAREME.arrondi : null;
}

// ---------------------------------------------------------------- état

interface Etat {
  commande: Commande;
  journal: EvenementJournal[];
  /** Instant de création, origine de l'avancement automatique. */
  debut: number;
  /** false : figée (historique). */
  avance: boolean;
  preuve?: Preuve;
  telephone: string;
  /** Profil kg : poids annoncé, et celui que le livreur trouvera à la pesée. */
  poidsDeclare?: number;
  poidsPese?: number;
  poidsConstate?: number;
}

/** Secondes après création → statut. */
const CHRONO: Array<[number, StatutCourse]> = [
  [0, 'en_attente'],
  [20, 'assignee'],
  [45, 'recuperee'],
  [65, 'en_route'],
  [245, 'livree'],
];
const DUREE_TRAJET_MS = (CHRONO[4][0] - CHRONO[3][0]) * 1000;

const etats: Etat[] = [];
let compteur = 1131;

const RECEPTIONNAIRES: Record<string, string> = {
  'Moussa Ilboudo': 'Son épouse, Salimata',
  'Rasmané Kaboré': 'Le gardien, M. Zida',
};

interface Graine {
  nom: string;
  tel: string;
  adresse: string;
  repere: string;
  lat: number;
  lon: number;
  colis: string;
  instructions?: string;
}
const DESTINATAIRES: Graine[] = KG
  ? [
      { nom: 'Boutique Ilboudo', tel: '+22670001003', adresse: 'Marché de Rood Woko, allée des tissus', repere: 'Troisième boutique après l’entrée nord', lat: 12.3667, lon: -1.5236, colis: '2 cartons de savon', instructions: 'Livrer avant 11 h' },
      { nom: 'Alimentation Wend Panga', tel: '+22670001008', adresse: 'Tampouy, rue 22.31', repere: 'Face à l’école primaire', lat: 12.3995, lon: -1.5431, colis: 'Sacs de riz' },
      { nom: 'Kiosque Pissy', tel: '+22670001009', adresse: 'Pissy, carrefour de la pharmacie', repere: 'Kiosque vert, toit en tôle', lat: 12.3409, lon: -1.5622, colis: 'Cartons d’huile' },
      { nom: 'Supérette Nabi', tel: '+22670001010', adresse: 'Gounghin, avenue de la Liberté', repere: 'À côté de la station', lat: 12.3664, lon: -1.5455, colis: 'Lait en poudre, carton' },
    ]
  : [
  { nom: 'Awa Ouédraogo', tel: '+22670001003', adresse: 'Cité An III, porte 42', repere: 'Portail bleu après la boutique Wend-Panga', lat: 12.3728, lon: -1.5127, colis: 'Vitamines et sirop pour enfant', instructions: 'Sonner deux fois' },
  { nom: 'Moussa Ilboudo', tel: '+22670001008', adresse: 'Ouaga 2000, secteur 15', repere: 'Villa crème, derrière l’hôtel Laico', lat: 12.3241, lon: -1.5063, colis: 'Ordonnance — antibiotiques', instructions: 'Remettre en main propre' },
  { nom: 'Fatimata Sanou', tel: '+22670001009', adresse: 'Dassasgho, rue 28.14', repere: 'Face au kiosque Orange Money', lat: 12.3769, lon: -1.4829, colis: 'Lait infantile, 2 boîtes' },
  { nom: 'Rasmané Kaboré', tel: '+22670001010', adresse: 'Patte d’Oie, villa 7', repere: 'À côté de la mosquée', lat: 12.3302, lon: -1.5308, colis: 'Tensiomètre', instructions: 'Écrire par la messagerie en arrivant' },
  ];

function poserStatut(e: Etat, statut: StatutCourse, quand = Date.now(), auteur?: string) {
  const horodatage = new Date(quand).toISOString();
  e.commande.statut = statut;
  e.commande.updated_at = horodatage;
  e.journal.push({
    type: statut,
    auteur_role: statut === 'assignee' ? 'compagnie' : statut === 'annulee' ? 'partenaire' : 'livreur',
    ...(auteur ? { auteur_nom: auteur } : {}),
    horodatage,
  });
  if (statut === 'recuperee' && e.poidsPese !== undefined && e.poidsPese !== e.poidsDeclare) {
    e.poidsConstate = e.poidsPese;
    e.journal.push({
      type: 'poids_corrige',
      auteur_role: 'livreur',
      details: { avant_kg: String(e.poidsDeclare), apres_kg: String(e.poidsPese) },
      horodatage: new Date(quand + 30_000).toISOString(),
    });
  }
  if (statut === 'livree') {
    e.preuve = {
      nom_receptionnaire: RECEPTIONNAIRES[e.commande.destinataire_nom] ?? e.commande.destinataire_nom,
      type_media: 'signature',
      media_mime: 'image/svg+xml',
      media_octets: 2140,
      capture_le: horodatage,
      recue_le: new Date(quand + 4000).toISOString(),
    };
  }
}

function creer(
  g: Graine,
  opts: { minutes: number; statut: StatutCourse; par: string; avance?: boolean; poids?: [number, number?] },
): Etat {
  const debut = Date.now() - opts.minutes * 60_000;
  const km = distanceKm(DEPART.lat, DEPART.lon, g.lat, g.lon);
  const c: Commande = {
    id: nouvelId(),
    numero: `FY-${compteur++}`,
    statut: 'en_attente',
    adresse_depart: DEPART.adresse,
    repere_depart: DEPART.repere,
    adresse_arrivee: g.adresse,
    repere_arrivee: g.repere || undefined,
    description_colis: g.colis || undefined,
    instructions: g.instructions,
    destinataire_nom: g.nom,
    latitude_depart: DEPART.lat,
    longitude_depart: DEPART.lon,
    latitude_arrivee: g.lat,
    longitude_arrivee: g.lon,
    cree_par_nom: opts.par,
    prix_estime: KG ? (opts.poids ? auPoids(opts.poids[0]) : undefined) : (prixPour(km) ?? undefined),
    devise: 'XOF',
    distance_estimee_m: Math.round(km * 1000),
    created_at: new Date(debut).toISOString(),
    updated_at: new Date(debut).toISOString(),
  };
  const e: Etat = {
    commande: c,
    journal: [
      {
        type: 'creee',
        auteur_nom: opts.par,
        auteur_role: opts.par === PRINCIPAL || PARTICULIER ? 'partenaire' : 'collaborateur',
        horodatage: c.created_at,
      },
    ],
    debut,
    avance: opts.avance ?? false,
    telephone: g.tel,
    ...(KG && opts.poids ? { poidsDeclare: opts.poids[0], poidsPese: opts.poids[1] ?? opts.poids[0] } : {}),
  };
  if (opts.statut === 'annulee') {
    poserStatut(e, 'annulee', debut + 6 * 60_000, PRINCIPAL);
  } else if (opts.avance) {
    // Commande vivante : la chronologie réelle, en secondes.
    const cible = CHRONO.findIndex(([, s]) => s === opts.statut);
    for (let i = 1; i <= cible; i++) poserStatut(e, CHRONO[i][1], debut + CHRONO[i][0] * 1000);
  } else {
    // Historique : des écarts de livraison plausibles, en minutes.
    const cible = CHRONO.findIndex(([, s]) => s === opts.statut);
    const ecarts = [0, 7, 19, 24, 46];
    for (let i = 1; i <= cible; i++) poserStatut(e, CHRONO[i][1], debut + ecarts[i] * 60_000);
  }
  etats.push(e);
  return e;
}

/**
 * Profil « particulier » : on arrive par le lien de la compagnie, sans compte
 * et sans historique. La démo commence vide, comme pour un vrai nouveau client.
 */
const PARTICULIER = PROFIL_DEMO === 'particulier';
const COMPAGNIE_DEMO = 'Toolé Démo';
/** Comptes ouverts pendant la démo : téléphone → nom. */
const inscrits = new Map<string, string>();

// Jeu de départ : une semaine d'historique, et trois commandes en cours.
if (KG) {
  const [ilboudo, wendPanga, pissy, nabi] = DESTINATAIRES;
  const jours = (j: number, h = 0) => (j * 24 + h) * 60;
  creer(wendPanga, { minutes: jours(6, 3), statut: 'livree', par: PRINCIPAL, poids: [25] });
  creer(ilboudo, { minutes: jours(4, 2), statut: 'livree', par: COLLABORATRICE, poids: [10, 12.5] });
  creer(nabi, { minutes: jours(2, 5), statut: 'livree', par: PRINCIPAL, poids: [6] });
  creer(pissy, { minutes: jours(1, 1), statut: 'livree', par: COLLABORATRICE, poids: [18, 17] });
  creer(ilboudo, { minutes: 100 / 60, statut: 'en_route', par: PRINCIPAL, avance: true, poids: [8, 9.5] });
  creer(wendPanga, { minutes: 5 / 60, statut: 'en_attente', par: COLLABORATRICE, avance: true, poids: [30] });
} else if (!PARTICULIER) {
  const [awa, moussa, fatimata, rasmane] = DESTINATAIRES;
  const jours = (j: number, h = 0) => (j * 24 + h) * 60;
  creer(moussa, { minutes: jours(6, 3), statut: 'livree', par: PRINCIPAL });
  creer(awa, { minutes: jours(5, 5), statut: 'livree', par: COLLABORATRICE });
  creer(rasmane, { minutes: jours(4, 2), statut: 'annulee', par: PRINCIPAL });
  creer(fatimata, { minutes: jours(3, 6), statut: 'livree', par: COLLABORATRICE });
  creer(moussa, { minutes: jours(2, 1), statut: 'livree', par: PRINCIPAL });
  creer(awa, { minutes: jours(1, 4), statut: 'livree', par: PRINCIPAL });
  creer(rasmane, { minutes: 160, statut: 'livree', par: COLLABORATRICE });
  // En cours : âge en secondes dans la chronologie, elles avancent pendant la démo.
  const enCours: Array<[Graine, number, string]> = [
    [awa, 100, PRINCIPAL], // en route depuis peu
    [fatimata, 30, COLLABORATRICE], // livreur assigné
    [moussa, 5, PRINCIPAL], // en attente d'un livreur
  ];
  for (const [g, age, par] of enCours) {
    const statut = [...CHRONO].reverse().find(([t]) => age >= t)![1];
    creer(g, { minutes: age / 60, statut, par, avance: true });
  }
}

const parId = (id: string) => etats.find((e) => e.commande.id === id);

// ---------------------------------------------------------------- comptes

const partenaire: Partenaire = PARTICULIER
  ? {
      id: 'demo-particulier',
      nom: '',
      statut: 'actif',
      visibilite_collaborateurs: 'entreprise',
      nb_collaborateurs: 0,
      nb_courses: 0,
      type: 'particulier',
    }
  : {
      id: 'demo-partenaire',
      nom: PRINCIPAL,
      repere: DEPART.repere,
      statut: 'actif',
      visibilite_collaborateurs: 'entreprise',
      nb_collaborateurs: 2,
      nb_courses: KG ? 64 : 102,
      type: 'entreprise',
      ...(KG ? { prix_par_kg: PRIX_KG } : {}),
    };

const collaborateurs: Collaborateur[] = [
  { id: 'demo-principal', nom: PRINCIPAL, role: 'partenaire', actif: true, nb_courses: 71 },
  { id: 'demo-mariam', nom: COLLABORATRICE, role: 'collaborateur', actif: true, nb_courses: 31 },
];
const invitations: Invitation[] = [
  { id: 'demo-inv-ousmane', nom: 'Ousmane Bationo', expire_at: new Date(Date.now() + 5 * 86_400_000).toISOString() },
];
const codesInvitation = new Map<string, { nom: string; telephone: string; id: string }>([
  [INVITATION_DEMO.code, { nom: 'Ousmane Bationo', telephone: INVITATION_DEMO.telephone, id: 'demo-inv-ousmane' }],
]);

const preferences: PreferenceNotification[] = [
  { evenement: 'course_assignee', libelle: 'Un livreur est assigné', actif: true, modifiable: true },
  { evenement: 'course_recuperee', libelle: 'Le colis est récupéré', actif: false, modifiable: false },
  { evenement: 'course_en_route', libelle: 'Le livreur est en route', actif: true, modifiable: true },
  { evenement: 'course_livree', libelle: 'La livraison est effectuée', actif: true, modifiable: true },
  { evenement: 'course_annulee', libelle: 'La commande est annulée', actif: true, modifiable: true },
];

/** Qui est connecté : auteur des commandes passées pendant la démo. */
let utilisateurCourant = PRINCIPAL;

// ---------------------------------------------------------------- avancement & diffusion

const abonnesEvenements = new Set<PriseServeur>();

function annoncer(e: Etat) {
  const evt = {
    type: 'statut_course',
    course_id: e.commande.id,
    numero: e.commande.numero,
    statut: e.commande.statut,
    destinataire_nom: e.commande.destinataire_nom,
    adresse_arrivee: e.commande.adresse_arrivee,
    horodatage: maintenant(),
  };
  abonnesEvenements.forEach((p) => p.envoyer(evt));
}

function avancer() {
  for (const e of etats) {
    if (!e.avance || ['livree', 'annulee'].includes(e.commande.statut)) continue;
    const s = (Date.now() - e.debut) / 1000;
    const rangActuel = CHRONO.findIndex(([, st]) => st === e.commande.statut);
    const rangCible = CHRONO.reduce((r, [t], i) => (s >= t ? i : r), 0);
    for (let i = rangActuel + 1; i <= rangCible; i++) {
      poserStatut(e, CHRONO[i][1], e.debut + CHRONO[i][0] * 1000);
      annoncer(e);
    }
  }
}
window.setInterval(avancer, 2000);

/** Tracé départ → arrivée, légèrement coudé pour ne pas faire une ligne droite. */
function trace(c: Commande): [number, number][] {
  const a: [number, number] = [c.latitude_depart ?? DEPART.lat, c.longitude_depart ?? DEPART.lon];
  const b: [number, number] = [c.latitude_arrivee ?? 12.36, c.longitude_arrivee ?? -1.53];
  const coude: [number, number] = [a[0] + (b[0] - a[0]) * 0.2, a[1] + (b[1] - a[1]) * 0.75];
  const pts: [number, number][] = [];
  for (let i = 0; i <= 10; i++) {
    const t = i / 10;
    pts.push([
      (1 - t) ** 2 * a[0] + 2 * (1 - t) * t * coude[0] + t * t * b[0],
      (1 - t) ** 2 * a[1] + 2 * (1 - t) * t * coude[1] + t * t * b[1],
    ]);
  }
  return pts;
}

const instantDe = (e: Etat, type: string) => {
  const j = e.journal.find((x) => x.type === type);
  return j ? Date.parse(j.horodatage) : null;
};

function positionCourante(e: Etat): [number, number] | null {
  const pts = trace(e.commande);
  const st = e.commande.statut;
  if (st === 'assignee' || st === 'recuperee') return pts[0];
  if (st !== 'en_route') return null;
  return surTrace(pts, (Date.now() - instantDe(e, 'en_route')!) / DUREE_TRAJET_MS);
}

// ---------------------------------------------------------------- signature (SVG)

const SIGNATURE = new Blob(
  [
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 320 120" width="320" height="120">` +
      `<path d="M18 82c14-30 26-52 34-50 9 3-12 52-3 54 8 2 18-38 28-38 9 0 2 30 10 31 10 1 16-24 26-24 8 0 4 20 12 20 12 0 18-16 30-16 9 0 6 14 15 14 14 0 26-12 44-14 22-2 40 4 64-2" ` +
      `fill="none" stroke="#16332A" stroke-width="3.2" stroke-linecap="round" stroke-linejoin="round"/>` +
      `<path d="M60 96c40-6 120-8 200-4" fill="none" stroke="#16332A" stroke-width="1.6" stroke-linecap="round" opacity=".55"/></svg>`,
  ],
  { type: 'image/svg+xml' },
);

const jeton = (utilisateur_id: string, role: string) =>
  jetonDemo({ utilisateur_id, role, partenaire_id: partenaire.id, compagnie_id: 'demo-compagnie' });

// ---------------------------------------------------------------- routes

installer({
  api: import.meta.env.VITE_API_BASE_URL ?? 'http://localhost:8090',
  ws: import.meta.env.VITE_WS_BASE_URL ?? 'ws://localhost:8090',
  bandeau: 'Démonstration · données fictives',
  routes: ({ methode, chemin, params, corps }) => {
    let m: RegExpMatchArray | null;
    avancer();

    // ---- lien public & inscription d'un particulier
    if ((m = chemin.match(/^\/api\/public\/compagnies\/([^/]+)$/))) {
      if (m[1] !== CODE_COMPAGNIE_DEMO) throw new ErreurDemo('lien inconnu ou désactivé', 404);
      return { nom: COMPAGNIE_DEMO, code: m[1] };
    }
    if (chemin === '/api/auth/register-particulier' && methode === 'POST') {
      const nom = String(corps.nom ?? '').trim();
      const telephone = String(corps.telephone ?? '').replace(/\s/g, '');
      if (!nom || !/^\+?\d{8,}$/.test(telephone)) throw new ErreurDemo('Nom et numéro de téléphone valides requis', 400);
      if (String(corps.mot_de_passe ?? '').length < 8) throw new ErreurDemo('Le mot de passe doit faire 8 caractères au moins', 400);
      if (inscrits.has(telephone)) {
        throw new ErreurDemo('ce numéro a déjà un compte : connectez-vous avec votre mot de passe', 409);
      }
      inscrits.set(telephone, nom);
      partenaire.nom = nom;
      utilisateurCourant = nom;
      return { token: jeton('demo-particulier', 'partenaire'), refresh_token: 'demo-refresh' };
    }

    // ---- authentification
    if (chemin === '/api/auth/login' && methode === 'POST' && PARTICULIER) {
      const telephone = String(corps.telephone ?? '').replace(/\s/g, '');
      const nom = inscrits.get(telephone);
      if (!nom || String(corps.mot_de_passe ?? '').length < 8) {
        throw new ErreurDemo('Identifiants incorrects (démo : créez d’abord un compte avec « Demander un livreur »)', 401);
      }
      partenaire.nom = nom;
      utilisateurCourant = nom;
      return { token: jeton('demo-particulier', 'partenaire'), refresh_token: 'demo-refresh', role: 'partenaire' };
    }
    if (chemin === '/api/auth/login' && methode === 'POST') {
      const mdpOk = corps.mot_de_passe === IDENTIFIANTS_DEMO.motDePasse;
      if (mdpOk && corps.telephone === IDENTIFIANTS_DEMO.telephone) {
        utilisateurCourant = PRINCIPAL;
        return { token: jeton('demo-principal', 'partenaire'), refresh_token: 'demo-refresh', role: 'partenaire' };
      }
      if (mdpOk && corps.telephone === IDENTIFIANTS_COLLABORATRICE.telephone) {
        utilisateurCourant = COLLABORATRICE;
        return { token: jeton('demo-mariam', 'collaborateur'), refresh_token: 'demo-refresh', role: 'collaborateur' };
      }
      throw new ErreurDemo(
        `Identifiants incorrects (démo : ${IDENTIFIANTS_DEMO.telephone} ou ${IDENTIFIANTS_COLLABORATRICE.telephone} / ${IDENTIFIANTS_DEMO.motDePasse})`,
        401,
      );
    }
    if (chemin === '/api/auth/activer-collaborateur' && methode === 'POST') {
      const inv = codesInvitation.get(String(corps.code ?? ''));
      if (!inv || inv.telephone !== String(corps.telephone ?? '').replace(/\s/g, '')) {
        throw new ErreurDemo(`Code invalide (démo : ${INVITATION_DEMO.telephone} / code ${INVITATION_DEMO.code})`, 401);
      }
      if (String(corps.mot_de_passe ?? '').length < 8) {
        throw new ErreurDemo('Le mot de passe doit faire 8 caractères au moins', 400);
      }
      codesInvitation.delete(String(corps.code));
      const i = invitations.findIndex((x) => x.id === inv.id);
      if (i >= 0) invitations.splice(i, 1);
      collaborateurs.push({ id: nouvelId(), nom: inv.nom, role: 'collaborateur', actif: true, nb_courses: 0 });
      utilisateurCourant = inv.nom;
      return { token: jeton('demo-nouveau', 'collaborateur'), refresh_token: 'demo-refresh', role: 'collaborateur' };
    }
    if (chemin === '/api/auth/deconnexion') return undefined;

    // ---- fiche entreprise
    if (chemin === '/api/mon-partenaire') return { ...partenaire, nb_collaborateurs: collaborateurs.length };

    if (chemin === '/api/mon-partenaire/notifications') {
      if (methode === 'GET') return preferences;
      const p = preferences.find((x) => x.evenement === corps.evenement);
      if (!p || !p.modifiable) throw new ErreurDemo('Préférence non modifiable', 400);
      p.actif = Boolean(corps.actif);
      return undefined;
    }

    if (chemin === '/api/mon-partenaire/collaborateurs') {
      if (methode === 'GET') return { collaborateurs, invitations };
      const nom = String(corps.nom ?? '').trim();
      const telephone = String(corps.telephone ?? '').replace(/\s/g, '');
      if (!nom || !/^\+?\d{8,}$/.test(telephone)) throw new ErreurDemo('Nom et numéro de téléphone valides requis', 400);
      const code = String(Math.floor(100000 + Math.random() * 900000));
      const inv: Invitation = { id: nouvelId(), nom, expire_at: new Date(Date.now() + 7 * 86_400_000).toISOString() };
      invitations.push(inv);
      codesInvitation.set(code, { nom, telephone, id: inv.id });
      return { ...inv, code };
    }
    if ((m = chemin.match(/^\/api\/mon-partenaire\/collaborateurs\/([^/]+)$/)) && methode === 'PATCH') {
      const c = collaborateurs.find((x) => x.id === m![1]);
      if (!c) throw new ErreurDemo('Collaborateur introuvable', 404);
      if (c.role === 'partenaire') throw new ErreurDemo('Le compte principal ne peut pas être désactivé', 400);
      c.actif = Boolean(corps.actif);
      return c;
    }
    if ((m = chemin.match(/^\/api\/mon-partenaire\/invitations\/([^/]+)$/)) && methode === 'DELETE') {
      const i = invitations.findIndex((x) => x.id === m![1]);
      if (i >= 0) invitations.splice(i, 1);
      return undefined;
    }

    // ---- commandes
    if (chemin === '/api/commandes/' && methode === 'GET') {
      return etats.map((e) => e.commande).sort((a, b) => b.created_at.localeCompare(a.created_at));
    }
    if (chemin === '/api/commandes/carnet') {
      const vus = new Map<string, Destinataire>();
      for (const e of [...etats].sort((a, b) => b.debut - a.debut)) {
        const c = e.commande;
        const d = vus.get(c.destinataire_nom);
        if (d) {
          d.nombre_envois++;
          continue;
        }
        vus.set(c.destinataire_nom, {
          nom: c.destinataire_nom,
          adresse_arrivee: c.adresse_arrivee,
          repere_arrivee: c.repere_arrivee,
          latitude: c.latitude_arrivee,
          longitude: c.longitude_arrivee,
          dernier_envoi: c.created_at,
          nombre_envois: 1,
          derniere_course_id: c.id,
          description_habituelle: c.description_colis,
          telephone_masque: '•• •• •• ' + e.telephone.slice(-2),
        });
      }
      return [...vus.values()];
    }
    if (chemin === '/api/commandes/estimation' && KG) {
      const kg = params.get('poids_kg') === null ? null : Number(params.get('poids_kg'));
      if (kg === null || !(kg > 0)) {
        return { disponible: false, devise: 'XOF', mode: 'poids', prix_par_kg: PRIX_KG, raison: 'indiquez le poids du colis' };
      }
      return { disponible: true, prix: auPoids(kg), devise: 'XOF', mode: 'poids', prix_par_kg: PRIX_KG, poids_kg: kg };
    }
    if (chemin === '/api/commandes/estimation') {
      const n = (k: string) => (params.get(k) === null ? null : Number(params.get(k)));
      const [la, lo, lb, lob] = ['lat_depart', 'lon_depart', 'lat_arrivee', 'lon_arrivee'].map(n);
      if (la === null || lo === null || lb === null || lob === null) {
        return {
          disponible: false,
          devise: 'XOF',
          mode: 'paliers',
          raison: 'placez le retrait et la livraison sur la carte pour estimer la distance',
        };
      }
      const km = distanceKm(la, lo, lb, lob);
      const prix = prixPour(km);
      if (prix === null) {
        return { disponible: false, devise: 'XOF', mode: 'paliers', distance_km: km, raison: 'au-delà du dernier palier : prix à convenir avec la compagnie' };
      }
      return { disponible: true, prix, devise: 'XOF', mode: 'paliers', distance_km: km };
    }
    if (chemin === '/api/commandes/' && methode === 'POST') {
      const b = corps as Record<string, string | number | null>;
      if (!b.destinataire_nom || !b.adresse_arrivee || !b.adresse_depart) {
        throw new ErreurDemo('Destinataire, adresse de retrait et adresse de livraison requis', 400);
      }
      const num = (v: unknown) => (typeof v === 'number' ? v : null);
      const poids = num(b.poids_kg);
      if (KG && (poids === null || poids <= 0)) {
        throw new ErreurDemo('Poids du colis requis : votre compte est facturé au kilo', 400);
      }
      const latA = num(b.latitude_arrivee) ?? 12.36 + (Math.random() - 0.5) * 0.04;
      const lonA = num(b.longitude_arrivee) ?? -1.53 + (Math.random() - 0.5) * 0.04;
      const e = creer(
        {
          nom: String(b.destinataire_nom),
          tel: String(b.destinataire_telephone ?? '+22600000000'),
          adresse: String(b.adresse_arrivee),
          repere: String(b.repere_arrivee ?? ''),
          lat: latA,
          lon: lonA,
          colis: String(b.description_colis ?? ''),
          instructions: b.instructions ? String(b.instructions) : undefined,
        },
        {
          minutes: 0,
          statut: 'en_attente',
          par: utilisateurCourant,
          avance: true,
          // À la pesée, le colis se révèle un peu plus lourd qu'annoncé : de
          // quoi voir la correction arriver sur la facture pendant la démo.
          ...(KG && poids !== null ? { poids: [poids, Math.ceil(poids * 1.15 * 2) / 2] as [number, number] } : {}),
        },
      );
      const c = e.commande;
      c.adresse_depart = String(b.adresse_depart);
      c.repere_depart = b.repere_depart ? String(b.repere_depart) : undefined;
      c.latitude_depart = num(b.latitude_depart) ?? DEPART.lat;
      c.longitude_depart = num(b.longitude_depart) ?? DEPART.lon;
      // Prix figé seulement si les deux points ont été posés, comme à
      // l'estimation : sinon le récapitulatif aurait dit « indisponible » et
      // la fiche afficherait un montant.
      const coordsCompletes = [b.latitude_depart, b.longitude_depart, b.latitude_arrivee, b.longitude_arrivee].every(
        (v) => typeof v === 'number',
      );
      const km = distanceKm(c.latitude_depart, c.longitude_depart, latA, lonA);
      c.prix_estime = KG ? auPoids(poids!) : coordsCompletes ? (prixPour(km) ?? undefined) : undefined;
      c.distance_estimee_m = coordsCompletes ? Math.round(km * 1000) : undefined;
      partenaire.nb_courses++;
      return c;
    }

    if ((m = chemin.match(/^\/api\/commandes\/([^/]+)\/recu$/))) {
      const e = parId(m[1]);
      if (!e) throw new ErreurDemo('Commande introuvable', 404);
      const c = e.commande;
      return {
        numero: c.numero,
        statut: c.statut,
        compagnie_nom: COMPAGNIE_DEMO,
        partenaire_nom: partenaire.nom,
        partenaire_type: partenaire.type,
        ...(KG && e.poidsDeclare !== undefined
          ? {
              partenaire_repere: DEPART.repere,
              facturation: {
                mode: 'poids',
                poids_declare_kg: e.poidsDeclare,
                ...(e.poidsConstate !== undefined
                  ? { poids_constate_kg: e.poidsConstate, prix_final: auPoids(e.poidsConstate) }
                  : {}),
                prix_par_kg: PRIX_KG,
                prix_estime: auPoids(e.poidsDeclare),
                montant: auPoids(e.poidsConstate ?? e.poidsDeclare),
                devise: 'XOF',
              },
            }
          : c.prix_estime !== undefined
          ? {
              facturation: {
                mode: 'bareme',
                prix_estime: c.prix_estime,
                montant: c.prix_estime,
                devise: c.devise ?? 'XOF',
                ...(c.distance_estimee_m !== undefined ? { distance_km: c.distance_estimee_m / 1000 } : {}),
              },
            }
          : {}),
        destinataire_nom: c.destinataire_nom,
        adresse_depart: c.adresse_depart,
        repere_depart: c.repere_depart,
        adresse_arrivee: c.adresse_arrivee,
        repere_arrivee: c.repere_arrivee,
        description_colis: c.description_colis,
        instructions: c.instructions,
        cree_par_nom: c.cree_par_nom,
        journal: e.journal,
        ...(e.preuve ? { preuve: e.preuve } : {}),
        cree_le: c.created_at,
        emis_le: maintenant(),
      };
    }
    if ((m = chemin.match(/^\/api\/commandes\/([^/]+)\/trajet$/))) {
      const e = parId(m[1]);
      if (!e) throw new ErreurDemo('Commande introuvable', 404);
      const c = e.commande;
      const t0 = instantDe(e, 'en_route');
      const pts = trace(c);
      let points: { latitude: number; longitude: number; horodatage: string }[] = [];
      if (t0 !== null) {
        const t1 = instantDe(e, 'livree') ?? Date.now();
        const fin = c.statut === 'livree' ? 1 : Math.min(1, (Date.now() - t0) / DUREE_TRAJET_MS);
        const n = Math.max(2, Math.round(fin * 24));
        points = Array.from({ length: n }, (_, i) => {
          const f = (i / (n - 1)) * fin;
          const [latitude, longitude] = surTrace(pts, f);
          return { latitude, longitude, horodatage: new Date(t0 + (t1 - t0) * (fin ? f / fin : 0)).toISOString() };
        });
      }
      return {
        points,
        point_depart: { latitude: c.latitude_depart!, longitude: c.longitude_depart! },
        point_arrivee: { latitude: c.latitude_arrivee!, longitude: c.longitude_arrivee! },
      };
    }
    if ((m = chemin.match(/^\/api\/commandes\/([^/]+)\/lien-partage$/)) && methode === 'POST') {
      return {
        url: `https://toole.example/r/demo-${m[1].slice(-8)}`,
        url_suivi: `https://toole.example/suivi/demo-${m[1].slice(-8)}`,
        expire_le: new Date(Date.now() + 90 * 86_400_000).toISOString(),
      };
    }
    if ((m = chemin.match(/^\/api\/commandes\/([^/]+)\/annuler$/)) && methode === 'POST') {
      const e = parId(m[1]);
      if (!e) throw new ErreurDemo('Commande introuvable', 404);
      if (!['en_attente', 'assignee', 'recuperee'].includes(e.commande.statut)) {
        throw new ErreurDemo('Trop tard : le livreur est déjà en route', 409);
      }
      poserStatut(e, 'annulee', Date.now(), utilisateurCourant);
      annoncer(e);
      return undefined;
    }
    if ((m = chemin.match(/^\/api\/commandes\/([^/]+)$/))) {
      const e = parId(m[1]);
      if (!e) throw new ErreurDemo('Commande introuvable', 404);
      return e.commande;
    }

    if ((m = chemin.match(/^\/api\/courses\/([^/]+)\/preuve\/media$/))) {
      if (!parId(m[1])?.preuve) throw new ErreurDemo('Pas de preuve', 404);
      return SIGNATURE;
    }

    throw new ErreurDemo(`Fonction absente de la démo : ${methode} ${chemin}`, 404);
  },
  sockets: (prise) => {
    const chemin = prise.url.pathname;
    if (chemin === '/ws/partenaire/evenements') {
      abonnesEvenements.add(prise);
      prise.surFermeture(() => abonnesEvenements.delete(prise));
      return;
    }
    const m = chemin.match(/^\/ws\/courses\/([^/]+)\/position$/);
    const e = m && parId(m[1]);
    if (!e) return prise.fermer();
    const emettre = () => {
      avancer();
      const p = positionCourante(e);
      // Position sans livreur_id : le partenaire voit le colis, pas son porteur.
      if (p) prise.envoyer({ latitude: p[0], longitude: p[1], horodatage: maintenant() });
    };
    emettre();
    const t = window.setInterval(emettre, 3000);
    prise.surFermeture(() => clearInterval(t));
  },
});
