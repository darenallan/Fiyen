// Accès à l'API marketplace — mêmes routes et mêmes formes que le site
// (marketplace/web/src/api.ts). Aucune session côté acheteur : pas de compte
// en V1, la commande se suit par son jeton.
import { API } from './config';

export class ErreurApi extends Error {
  statut: number;
  corps: Record<string, unknown>;
  constructor(statut: number, message: string, corps: Record<string, unknown>) {
    super(message);
    this.statut = statut;
    this.corps = corps;
  }
}

/** Au-delà, sur un réseau mobile qui décroche, mieux vaut dire « réessayez »
 *  que laisser un écran tourner sans fin. */
const DELAI_MS = 20_000;

export async function appel<T>(chemin: string, options: { methode?: string; corps?: unknown } = {}): Promise<T> {
  const controle = new AbortController();
  const minuterie = setTimeout(() => controle.abort(), DELAI_MS);
  let rep: Response;
  try {
    rep = await fetch(API + chemin, {
      method: options.methode ?? 'GET',
      headers: options.corps !== undefined ? { 'Content-Type': 'application/json' } : undefined,
      body: options.corps !== undefined ? JSON.stringify(options.corps) : undefined,
      signal: controle.signal,
    });
  } catch {
    throw new ErreurApi(0, 'Pas de connexion. Vérifiez votre réseau et réessayez.', {});
  } finally {
    clearTimeout(minuterie);
  }
  if (rep.status === 204) return undefined as T;
  const corps = (await rep.json().catch(() => ({}))) as Record<string, unknown>;
  if (!rep.ok) {
    const message = typeof corps.error === 'string' ? corps.error : 'Erreur inattendue';
    throw new ErreurApi(rep.status, message.charAt(0).toUpperCase() + message.slice(1), corps);
  }
  return corps as T;
}

/** Les chemins d'images de l'API sont relatifs (/uploads/…). */
export function urlImage(chemin?: string | null): string | undefined {
  return chemin ? API + chemin : undefined;
}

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
