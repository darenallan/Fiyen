// Faux serveur de la démo autonome (build VITE_DEMO=1, voir
// livraison-demo/construire.mjs). Il remplace fetch pour les chemins /api/...
// et rend les mêmes formes que l'API Go, erreurs comprises ({error}).
//
// Le catalogue est celui d'Unimall : photos prises en magasin, prix relevés
// sur les étiquettes. Les frais de livraison suivent la grille de la
// compagnie de démonstration (paliers 3 / 8 / 15 km, détour 1,3), la même que
// le jeu de démonstration de l'API livraison.
//
// Les commandes passées sont gardées dans le localStorage du navigateur et
// avancent seules dans le temps, pour montrer le suivi sans livreur réel.
import catalogue from './catalogue.json';

const photos = import.meta.glob('./photos/*.jpg', { eager: true, query: '?url', import: 'default' }) as Record<string, string>;
const photo = (f: string) => photos[`./photos/${f}`];

// ---------- Données ----------

const BOUTIQUE = {
  id: 'unimall',
  nom: 'Unimall',
  description: 'Grand magasin à Ouagadougou : mobilier, électroménager, outillage, maison et mode.',
  adresse: 'Boulevard Tensoba, ZAD, Ouagadougou',
  repere: '',
  latitude: 12.335,
  longitude: -1.505,
  zone: 'ZAD',
  active: true,
};

interface Article { id: string; nom: string; description: string; prix: number; disponible: boolean; photos: { id: string; url: string }[] }

const articles: Article[] = (catalogue as { nom: string; prix: number; description: string; photos: string[] }[]).map((a, i) => {
  const id = `a${String(i + 1).padStart(2, '0')}`;
  return {
    id,
    nom: a.nom,
    description: a.description,
    prix: a.prix,
    disponible: a.prix > 0,
    photos: a.photos.map((f, j) => ({ id: `${id}-p${j + 1}`, url: photo(f) })),
  };
});

const quartiers = [
  ['Centre-ville (Rood Woko)', 12.3686, -1.5275],
  ['Cissin', 12.333, -1.545],
  ['Dapoya', 12.378, -1.532],
  ['Gounghin', 12.366, -1.553],
  ['Kalgondin', 12.354, -1.488],
  ['Ouaga 2000', 12.32, -1.49],
  ["Patte d'Oie", 12.329, -1.518],
  ['Pissy', 12.342, -1.573],
  ['Somgandé', 12.41, -1.505],
  ['Tampouy', 12.402, -1.555],
  ['Tanghin', 12.396, -1.515],
  ['Zogona', 12.379, -1.499],
].map(([nom, latitude, longitude], i) => ({ id: `q${i + 1}`, nom: nom as string, latitude: latitude as number, longitude: longitude as number, actif: true }));

// ---------- Frais de livraison ----------

function distanceKm(lat1: number, lon1: number, lat2: number, lon2: number) {
  const r = 6371;
  const rad = Math.PI / 180;
  const dLat = (lat2 - lat1) * rad;
  const dLon = (lon2 - lon1) * rad;
  const a = Math.sin(dLat / 2) ** 2 + Math.cos(lat1 * rad) * Math.cos(lat2 * rad) * Math.sin(dLon / 2) ** 2;
  return 2 * r * Math.asin(Math.sqrt(a));
}

function frais(lat: number, lon: number): number | null {
  const km = distanceKm(BOUTIQUE.latitude, BOUTIQUE.longitude, lat, lon) * 1.3;
  return km <= 3 ? 1000 : km <= 8 ? 1500 : km <= 15 ? 2500 : null;
}

class Refus extends Error {
  statut: number;
  extra: Record<string, unknown>;
  constructor(statut: number, message: string, extra: Record<string, unknown> = {}) {
    super(message);
    this.statut = statut;
    this.extra = extra;
  }
}

interface Corps {
  lignes?: { article_id: string; quantite: number }[];
  quartier_id?: string;
  latitude?: number;
  longitude?: number;
}

function devis(c: Corps) {
  const lignesDemandees = c.lignes ?? [];
  if (!lignesDemandees.length) throw new Refus(400, 'le panier est vide');
  const lignes = lignesDemandees.map((l) => {
    const a = articles.find((x) => x.id === l.article_id);
    if (!a) throw new Refus(400, 'article introuvable');
    if (!a.disponible) throw new Refus(400, `« ${a.nom} » n'est plus disponible`);
    const q = Math.floor(Number(l.quantite));
    if (!(q >= 1 && q <= 99)) throw new Refus(400, 'quantité invalide');
    return { article_id: a.id, nom: a.nom, prix_unitaire: a.prix, quantite: q, montant: a.prix * q };
  });
  let lat = c.latitude;
  let lon = c.longitude;
  let quartier: string | undefined;
  if (c.quartier_id) {
    const q = quartiers.find((x) => x.id === c.quartier_id && x.actif);
    if (!q) throw new Refus(400, 'quartier inconnu');
    lat = q.latitude;
    lon = q.longitude;
    quartier = q.nom;
  }
  if (lat == null || lon == null) throw new Refus(400, 'choisissez un quartier ou partagez votre position');
  const f = frais(lat, lon);
  if (f == null) throw new Refus(400, 'adresse hors de la zone de livraison');
  const sous_total = lignes.reduce((s, l) => s + l.montant, 0);
  return { totaux: { boutique_id: BOUTIQUE.id, lignes, sous_total, frais_livraison: f, total: sous_total + f }, quartier, lat, lon };
}

// ---------- Commandes (localStorage) ----------

interface Commande {
  id: string;
  code: string;
  jeton: string;
  nom: string;
  telephone: string;
  adresse: string;
  repere: string;
  note: string;
  quartier?: string;
  latitude?: number;
  longitude?: number;
  lignes: { nom: string; prix_unitaire: number; quantite: number }[];
  sous_total: number;
  frais_livraison: number;
  total: number;
  cree_le: string;
  transmise_le?: string;
  numero_course?: string;
  annulee_le?: string;
}

const CLE = 'toole-marche-demo-commandes';
const lire = (): Commande[] => {
  try {
    return JSON.parse(localStorage.getItem(CLE) ?? '[]');
  } catch {
    return [];
  }
};
const ecrire = (l: Commande[]) => localStorage.setItem(CLE, JSON.stringify(l));

// Envoi automatique à la livraison après 10 s (le gérant peut le devancer),
// puis le livreur progresse : de quoi tout voir en deux minutes et demie.
const AUTO_TRANSMISSION = 10_000;
const ETAPES: [number, string][] = [
  [0, 'en_attente'],
  [20_000, 'assignee'],
  [45_000, 'recuperee'],
  [70_000, 'en_route'],
  [120_000, 'livree'],
];

function avancer(c: Commande): Commande {
  if (!c.transmise_le && !c.annulee_le && Date.now() - Date.parse(c.cree_le) >= AUTO_TRANSMISSION) {
    transmettre(c, new Date(Date.parse(c.cree_le) + AUTO_TRANSMISSION));
  }
  return c;
}

function transmettre(c: Commande, quand = new Date()) {
  const toutes = lire();
  const n = 2000 + toutes.filter((x) => x.numero_course).length + 1;
  c.transmise_le = quand.toISOString();
  c.numero_course = `FY-${n}`;
  ecrire(toutes.map((x) => (x.id === c.id ? c : x)));
}

function statut(c: Commande): string {
  if (c.annulee_le) return 'annulee';
  if (!c.transmise_le) return 'recue';
  const ecoule = Date.now() - Date.parse(c.transmise_le);
  let s = 'en_attente';
  for (const [t, nom] of ETAPES) if (ecoule >= t) s = nom;
  return s;
}

const aleatoire = (n: number) => Array.from(crypto.getRandomValues(new Uint8Array(n)), (b) => b.toString(16).padStart(2, '0')).join('');

function normaliserTel(t: string) {
  const chiffres = t.replace(/\D/g, '');
  const local = chiffres.startsWith('226') ? chiffres.slice(3) : chiffres;
  if (local.length !== 8) throw new Refus(400, 'numéro de téléphone invalide (8 chiffres)');
  return `+226${local}`;
}

function vueSuivi(c: Commande) {
  return {
    code: c.code,
    statut: statut(c),
    boutique: BOUTIQUE.nom,
    quartier: c.quartier,
    lignes: c.lignes,
    sous_total: c.sous_total,
    frais_livraison: c.frais_livraison,
    total: c.total,
    paiement: 'à la livraison',
    numero_livraison: c.numero_course,
    cree_le: c.cree_le,
  };
}

function ligneAdmin(c: Commande) {
  return {
    id: c.id,
    code: c.code,
    statut: statut(c),
    boutique: BOUTIQUE.nom,
    acheteur: c.nom,
    quartier: c.quartier,
    total: c.total,
    cree_le: c.cree_le,
    numero_course: c.numero_course,
  };
}

// ---------- Routage ----------

const JETON_ADMIN = 'demo-admin';
const resumeArticle = (a: Article) => ({ id: a.id, boutique_id: BOUTIQUE.id, nom: a.nom, prix: a.prix, disponible: a.disponible, vignette: a.photos[0]?.url });
const boutiquePublique = () => ({ id: BOUTIQUE.id, nom: BOUTIQUE.nom, description: BOUTIQUE.description, zone: BOUTIQUE.zone, nb_articles: articles.length });
const boutiqueAdmin = () => ({ ...BOUTIQUE, nb_articles: articles.length });

function article(id: string) {
  const a = articles.find((x) => x.id === id);
  if (!a) throw new Refus(404, 'article introuvable');
  return a;
}

function commandeParId(id: string) {
  const c = lire().find((x) => x.id === id);
  if (!c) throw new Refus(404, 'commande introuvable');
  return avancer(c);
}

function router(methode: string, url: URL, corps: Record<string, unknown>, auth: string | null): unknown {
  const p = url.pathname.replace(/^.*?(\/api\/)/, '/api/');
  const m = (re: RegExp) => p.match(re);
  let r: RegExpMatchArray | null;

  // --- public ---
  if (methode === 'GET' && p === '/api/boutiques') return [boutiquePublique()];
  if (methode === 'GET' && (r = m(/^\/api\/boutiques\/([^/]+)$/))) {
    if (r[1] !== BOUTIQUE.id) throw new Refus(404, 'boutique introuvable');
    return { boutique: boutiquePublique(), articles: articles.map(resumeArticle) };
  }
  if (methode === 'GET' && (r = m(/^\/api\/articles\/([^/]+)$/))) {
    const a = article(r[1]);
    return { id: a.id, nom: a.nom, description: a.description, prix: a.prix, disponible: a.disponible, photos: a.photos.map((x) => x.url), boutique: { id: BOUTIQUE.id, nom: BOUTIQUE.nom } };
  }
  if (methode === 'GET' && p === '/api/recherche') {
    const q = (url.searchParams.get('q') ?? '').trim().toLowerCase();
    const sansAccent = (s: string) => s.normalize('NFD').replace(/\p{Diacritic}/gu, '').toLowerCase();
    return q ? articles.filter((a) => sansAccent(a.nom + ' ' + a.description).includes(sansAccent(q))).map(resumeArticle) : [];
  }
  if (methode === 'GET' && p === '/api/quartiers') return quartiers.filter((q) => q.actif).map(({ id, nom }) => ({ id, nom }));
  if (methode === 'POST' && p === '/api/panier/devis') return devis(corps as Corps).totaux;

  if (methode === 'POST' && p === '/api/commandes') {
    if (corps.site_web) throw new Refus(400, 'commande refusée');
    const d = devis(corps as Corps);
    if (Number(corps.total_attendu) !== d.totaux.total) {
      throw new Refus(409, 'le total a changé, vérifiez-le avant de confirmer', { totaux: d.totaux });
    }
    const texte = (cle: string, max: number) => String(corps[cle] ?? '').trim().slice(0, max);
    const nom = texte('nom', 80);
    const adresse = texte('adresse', 200);
    if (nom.length < 2) throw new Refus(400, 'indiquez votre nom');
    if (adresse.length < 3) throw new Refus(400, "indiquez l'adresse de livraison");
    const telephone = normaliserTel(String(corps.telephone ?? ''));
    const toutes = lire();
    const c: Commande = {
      id: aleatoire(8),
      code: `TL-${1001 + toutes.length}`,
      jeton: aleatoire(16),
      nom,
      telephone,
      adresse,
      repere: texte('repere', 200),
      note: texte('note', 300),
      quartier: d.quartier,
      latitude: d.quartier ? undefined : d.lat,
      longitude: d.quartier ? undefined : d.lon,
      lignes: d.totaux.lignes.map(({ nom: n, prix_unitaire, quantite }) => ({ nom: n, prix_unitaire, quantite })),
      sous_total: d.totaux.sous_total,
      frais_livraison: d.totaux.frais_livraison,
      total: d.totaux.total,
      cree_le: new Date().toISOString(),
    };
    ecrire([c, ...toutes]);
    return { code: c.code, jeton_suivi: c.jeton, totaux: d.totaux };
  }
  if (methode === 'GET' && (r = m(/^\/api\/suivi\/([^/]+)$/))) {
    const c = lire().find((x) => x.jeton === r![1]);
    if (!c) throw new Refus(404, 'commande introuvable');
    return vueSuivi(avancer(c));
  }
  if (methode === 'POST' && p === '/api/suivi/retrouver') {
    const code = String(corps.code ?? '').trim().toUpperCase();
    let tel = '';
    try {
      tel = normaliserTel(String(corps.telephone ?? ''));
    } catch {
      /* même réponse qu'un couple inconnu */
    }
    const c = lire().find((x) => x.code === code && x.telephone === tel);
    if (!c) throw new Refus(404, 'aucune commande ne correspond à ce code et ce numéro');
    return { jeton_suivi: c.jeton };
  }

  // --- administration ---
  if (methode === 'POST' && p === '/api/admin/connexion') {
    if (corps.identifiant === 'demo' && corps.mot_de_passe === 'demo') return { jeton: JETON_ADMIN };
    throw new Refus(401, 'identifiants incorrects (démo : demo / demo)');
  }
  if (!p.startsWith('/api/admin/')) throw new Refus(404, 'introuvable');
  if (auth !== `Bearer ${JETON_ADMIN}`) throw new Refus(401, 'session expirée, reconnectez-vous');

  if (p === '/api/admin/deconnexion') return undefined;
  if (methode === 'GET' && p === '/api/admin/commandes') {
    const filtre = url.searchParams.get('statut');
    return lire().map(avancer).map(ligneAdmin).filter((l) => !filtre || l.statut === filtre);
  }
  if (methode === 'GET' && (r = m(/^\/api\/admin\/commandes\/([^/]+)$/))) {
    const c = commandeParId(r[1]);
    return {
      ...ligneAdmin(c),
      telephone: c.telephone,
      adresse: c.adresse,
      repere: c.repere,
      latitude: c.latitude,
      longitude: c.longitude,
      note: c.note,
      sous_total: c.sous_total,
      frais_livraison: c.frais_livraison,
      jeton_suivi: c.jeton,
      lignes: c.lignes,
    };
  }
  if (methode === 'POST' && (r = m(/^\/api\/admin\/commandes\/([^/]+)\/(transmettre|annuler)$/))) {
    const c = commandeParId(r[1]);
    const s = statut(c);
    if (r[2] === 'transmettre') {
      if (c.numero_course) throw new Refus(409, 'commande déjà envoyée à la livraison');
      transmettre(c);
    } else {
      if (['livree', 'annulee', 'recuperee', 'en_route'].includes(s)) throw new Refus(409, 'le colis est déjà parti : la commande ne peut plus être annulée');
      c.annulee_le = new Date().toISOString();
      ecrire(lire().map((x) => (x.id === c.id ? c : x)));
    }
    return { ok: true };
  }

  // Les modifications du catalogue restent en mémoire : un rechargement de la
  // page rend le catalogue d'origine.
  if (methode === 'GET' && p === '/api/admin/boutiques') return [boutiqueAdmin()];
  if (methode === 'POST' && p === '/api/admin/boutiques') throw new Refus(403, 'démonstration : une seule boutique');
  if ((r = m(/^\/api\/admin\/boutiques\/([^/]+)(\/articles|\/logo)?$/))) {
    if (r[1] !== BOUTIQUE.id) throw new Refus(404, 'boutique introuvable');
    if (r[2] === '/logo') throw new Refus(403, "démonstration : l'envoi de fichiers est désactivé");
    if (r[2] === '/articles') return articles;
    if (methode === 'PUT') {
      for (const cle of ['nom', 'description', 'adresse', 'repere', 'zone'] as const) if (typeof corps[cle] === 'string') BOUTIQUE[cle] = corps[cle] as string;
      return boutiqueAdmin();
    }
    return boutiqueAdmin();
  }
  if (methode === 'POST' && p === '/api/admin/articles') {
    const nom = String(corps.nom ?? '').trim();
    const prix = Number(corps.prix);
    if (!nom || !(prix >= 0)) throw new Refus(400, 'nom et prix requis');
    const a: Article = { id: `n${aleatoire(4)}`, nom, description: '', prix, disponible: prix > 0, photos: [] };
    articles.push(a);
    return { id: a.id };
  }
  if ((r = m(/^\/api\/admin\/articles\/([^/]+)(\/photos)?$/))) {
    const a = article(r[1]);
    if (r[2]) throw new Refus(403, "démonstration : l'envoi de fichiers est désactivé");
    if (methode === 'DELETE') {
      articles.splice(articles.indexOf(a), 1);
      return undefined;
    }
    if (typeof corps.nom === 'string') a.nom = corps.nom;
    if (typeof corps.description === 'string') a.description = corps.description;
    if (Number.isFinite(Number(corps.prix))) a.prix = Number(corps.prix);
    if (typeof corps.disponible === 'boolean') a.disponible = corps.disponible;
    return a;
  }
  if (methode === 'DELETE' && (r = m(/^\/api\/admin\/photos\/([^/]+)$/))) {
    for (const a of articles) a.photos = a.photos.filter((x) => x.id !== r![1]);
    return undefined;
  }
  if (p === '/api/admin/quartiers') {
    if (methode === 'GET') return quartiers;
    const q = { id: `q${quartiers.length + 1}`, nom: String(corps.nom ?? ''), latitude: Number(corps.latitude), longitude: Number(corps.longitude), actif: true };
    if (!q.nom || !Number.isFinite(q.latitude) || !Number.isFinite(q.longitude)) throw new Refus(400, 'nom et coordonnées requis');
    quartiers.push(q);
    return q;
  }
  if (methode === 'PUT' && (r = m(/^\/api\/admin\/quartiers\/([^/]+)$/))) {
    const q = quartiers.find((x) => x.id === r![1]);
    if (!q) throw new Refus(404, 'quartier introuvable');
    Object.assign(q, { nom: corps.nom ?? q.nom, latitude: corps.latitude ?? q.latitude, longitude: corps.longitude ?? q.longitude, actif: corps.actif ?? q.actif });
    return q;
  }
  throw new Refus(404, 'introuvable');
}

// ---------- Interception de fetch ----------

const fetchReel = window.fetch.bind(window);
window.fetch = async (entree: RequestInfo | URL, init?: RequestInit) => {
  const brut = typeof entree === 'string' ? entree : entree instanceof URL ? entree.href : entree.url;
  const url = new URL(brut, 'http://demo.local');
  if (!url.pathname.includes('/api/')) return fetchReel(entree, init);

  await new Promise((ok) => setTimeout(ok, 120 + Math.random() * 180));
  const methode = (init?.method ?? 'GET').toUpperCase();
  let corps: Record<string, unknown> = {};
  if (typeof init?.body === 'string') {
    try {
      corps = JSON.parse(init.body);
    } catch {
      return Response.json({ error: 'requête invalide' }, { status: 400 });
    }
  } else if (init?.body instanceof FormData) {
    return Response.json({ error: "démonstration : l'envoi de fichiers est désactivé" }, { status: 403 });
  }
  const entetes = new Headers(init?.headers);
  try {
    const r = router(methode, url, corps, entetes.get('Authorization'));
    return r === undefined ? new Response(null, { status: 204 }) : Response.json(r);
  } catch (e) {
    if (e instanceof Refus) return Response.json({ error: e.message, ...e.extra }, { status: e.statut });
    return Response.json({ error: 'erreur interne' }, { status: 500 });
  }
};

// ---------- Bandeau ----------

function bandeau() {
  const b = document.createElement('div');
  b.setAttribute('role', 'note');
  b.style.cssText =
    'position:sticky;top:0;z-index:1000;padding:6px 12px;background:#16332A;color:#F5EFE1;' +
    "font:500 12px/1.4 'Space Mono',ui-monospace,monospace;text-align:center;border-bottom:2px solid #E0A526";
  const maj = () => {
    const admin = location.hash.startsWith('#/admin');
    b.textContent = admin
      ? 'Démonstration · espace gérant — identifiant demo, mot de passe demo'
      : 'Démonstration · photos prises en magasin, prix relevés sur les étiquettes';
  };
  maj();
  window.addEventListener('hashchange', maj);
  document.body.prepend(b);
}
if (document.body) bandeau();
else document.addEventListener('DOMContentLoaded', bandeau);
