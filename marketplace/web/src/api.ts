// Accès à l'API marketplace.
//
// VITE_API_URL vide : même origine (proxy Vite en développement). Renseignée :
// site et API sur deux adresses, comme sur Render (toole-marche →
// toole-marche-api). L'app mobile est à part, dans marketplace/mobile.
export const BASE = (import.meta.env.VITE_API_URL ?? '').replace(/\/$/, '');

export function urlImage(chemin?: string | null): string | undefined {
  if (!chemin) return undefined;
  // La démo autonome intègre ses photos en data: — rien à préfixer.
  return chemin.startsWith('data:') ? chemin : BASE + chemin;
}

export class ErreurApi extends Error {
  statut: number;
  corps: Record<string, unknown>;
  constructor(statut: number, message: string, corps: Record<string, unknown>) {
    super(message);
    this.statut = statut;
    this.corps = corps;
  }
}

const CLE_SESSION = 'toole-marche-admin';
export const sessionAdmin = {
  lire: () => sessionStorage.getItem(CLE_SESSION),
  ecrire: (j: string) => sessionStorage.setItem(CLE_SESSION, j),
  effacer: () => sessionStorage.removeItem(CLE_SESSION),
};

export async function appel<T>(
  chemin: string,
  options: { methode?: string; corps?: unknown; admin?: boolean; fichier?: File } = {},
): Promise<T> {
  const entetes: Record<string, string> = {};
  let body: BodyInit | undefined;
  if (options.fichier) {
    const f = new FormData();
    f.append('fichier', options.fichier);
    body = f;
  } else if (options.corps !== undefined) {
    entetes['Content-Type'] = 'application/json';
    body = JSON.stringify(options.corps);
  }
  if (options.admin) {
    const j = sessionAdmin.lire();
    if (j) entetes.Authorization = `Bearer ${j}`;
  }
  let rep: Response;
  try {
    rep = await fetch(BASE + chemin, { method: options.methode ?? 'GET', headers: entetes, body });
  } catch {
    throw new ErreurApi(0, 'Pas de connexion. Vérifiez votre réseau et réessayez.', {});
  }
  if (rep.status === 204) return undefined as T;
  const corps = await rep.json().catch(() => ({}));
  if (!rep.ok) {
    if (rep.status === 401 && options.admin) sessionAdmin.effacer();
    throw new ErreurApi(rep.status, (corps as { error?: string }).error ?? 'Erreur inattendue', corps);
  }
  return corps as T;
}

// ---------- Types ----------

export interface Boutique {
  id: string;
  nom: string;
  description: string;
  logo?: string;
  zone: string;
  nb_articles: number;
}

export interface ArticleResume {
  id: string;
  boutique_id: string;
  nom: string;
  prix: number;
  disponible: boolean;
  vignette?: string;
}

export interface ArticleDetail {
  id: string;
  nom: string;
  description: string;
  prix: number;
  disponible: boolean;
  photos: string[];
  boutique: { id: string; nom: string };
}

export interface Quartier {
  id: string;
  nom: string;
}

export interface Totaux {
  boutique_id: string;
  lignes: { article_id: string; nom: string; prix_unitaire: number; quantite: number; montant: number }[];
  sous_total: number;
  frais_livraison: number;
  total: number;
}

export interface VueSuivi {
  code: string;
  statut: string;
  boutique: string;
  quartier?: string;
  lignes: { nom: string; prix_unitaire: number; quantite: number }[];
  sous_total: number;
  frais_livraison: number;
  total: number;
  paiement: string;
  numero_livraison?: string;
  url_suivi_direct?: string;
  cree_le: string;
}

// 12500 → « 12 500 FCFA » (espaces insécables : le montant ne se coupe pas).
export function fcfa(n: number): string {
  return n.toLocaleString('fr-FR').replace(/\s/g, ' ') + ' FCFA';
}

/* Adresse publique du site, pour les liens partagés. VITE_URL_PUBLIQUE la
   fixe au build ; sans elle, l'adresse de la page (une démo ouverte depuis
   le disque donnerait un lien file:// qui ne mène nulle part chez celui qui
   le reçoit). */
const URL_PUBLIQUE = (import.meta.env.VITE_URL_PUBLIQUE ?? '').replace(/\/$/, '');
export function lienPublic(route: string): string {
  const base = URL_PUBLIQUE || `${location.origin}${location.pathname.replace(/\/$/, '')}`;
  return `${base}/#/${route.replace(/^\//, '')}`;
}
