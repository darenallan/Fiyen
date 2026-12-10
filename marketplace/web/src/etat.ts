// État local : panier, commandes passées sur ce téléphone, navigation.
//
// Tout tient dans localStorage : pas de compte acheteur en V1, et un panier
// doit survivre à une coupure réseau ou à la fermeture de l'onglet.

import { useEffect, useState, useSyncExternalStore } from 'react';

// ---------- Panier ----------

export interface LignePanier {
  articleId: string;
  nom: string;
  prix: number; // affichage seulement : le serveur recalcule tout
  vignette?: string;
  quantite: number;
}

export interface Panier {
  boutiqueId: string;
  boutiqueNom: string;
  lignes: LignePanier[];
}

const CLE_PANIER = 'toole-marche-panier';
const abonnes = new Set<() => void>();
let cache: Panier | null = lirePanier();

function lirePanier(): Panier | null {
  try {
    const p = JSON.parse(localStorage.getItem(CLE_PANIER) ?? 'null');
    return p && Array.isArray(p.lignes) && p.lignes.length ? p : null;
  } catch {
    return null;
  }
}

function ecrire(p: Panier | null) {
  cache = p && p.lignes.length ? p : null;
  if (cache) localStorage.setItem(CLE_PANIER, JSON.stringify(cache));
  else localStorage.removeItem(CLE_PANIER);
  abonnes.forEach((f) => f());
}

export function usePanier(): Panier | null {
  return useSyncExternalStore(
    (f) => {
      abonnes.add(f);
      return () => abonnes.delete(f);
    },
    () => cache,
  );
}

export const panier = {
  /** Un panier = une boutique. Rend false si l'article vient d'ailleurs. */
  ajouter(boutique: { id: string; nom: string }, l: Omit<LignePanier, 'quantite'>, q = 1): boolean {
    const p = cache;
    if (p && p.boutiqueId !== boutique.id) return false;
    const lignes = p ? [...p.lignes] : [];
    const i = lignes.findIndex((x) => x.articleId === l.articleId);
    if (i >= 0) lignes[i] = { ...lignes[i], quantite: Math.min(99, lignes[i].quantite + q) };
    else lignes.push({ ...l, quantite: q });
    ecrire({ boutiqueId: boutique.id, boutiqueNom: boutique.nom, lignes });
    return true;
  },
  quantite(articleId: string, q: number) {
    if (!cache) return;
    const lignes = cache.lignes
      .map((l) => (l.articleId === articleId ? { ...l, quantite: Math.min(99, q) } : l))
      .filter((l) => l.quantite > 0);
    ecrire({ ...cache, lignes });
  },
  vider() {
    ecrire(null);
  },
  nombre(p: Panier | null) {
    return p ? p.lignes.reduce((s, l) => s + l.quantite, 0) : 0;
  },
};

// ---------- Commandes passées sur ce téléphone ----------

export interface CommandeLocale {
  code: string;
  jeton: string;
  boutique: string;
  total: number;
  le: string;
}

const CLE_COMMANDES = 'toole-marche-commandes';

export const mesCommandes = {
  lire(): CommandeLocale[] {
    try {
      return JSON.parse(localStorage.getItem(CLE_COMMANDES) ?? '[]');
    } catch {
      return [];
    }
  },
  ajouter(c: CommandeLocale) {
    const l = [c, ...mesCommandes.lire().filter((x) => x.jeton !== c.jeton)].slice(0, 30);
    localStorage.setItem(CLE_COMMANDES, JSON.stringify(l));
  },
};

// Coordonnées de livraison retenues pour la prochaine fois : un acheteur qui
// recommande n'a pas à tout ressaisir. Restent sur son téléphone.
const CLE_COORD = 'toole-marche-coordonnees';
export interface Coordonnees {
  nom: string;
  telephone: string;
  adresse: string;
  repere: string;
  quartierId: string;
}
export const coordonnees = {
  lire(): Partial<Coordonnees> {
    try {
      return JSON.parse(localStorage.getItem(CLE_COORD) ?? '{}');
    } catch {
      return {};
    }
  },
  ecrire(c: Coordonnees) {
    localStorage.setItem(CLE_COORD, JSON.stringify(c));
  },
};

// ---------- Navigation ----------
// Routage par le fragment (#/…) : fonctionne tel quel dans l'APK, qui sert
// des fichiers locaux, et sur n'importe quel hébergeur statique.

export function useRoute(): string[] {
  const [h, setH] = useState(location.hash);
  useEffect(() => {
    const f = () => {
      setH(location.hash);
      window.scrollTo(0, 0);
    };
    addEventListener('hashchange', f);
    return () => removeEventListener('hashchange', f);
  }, []);
  return h.replace(/^#\/?/, '').split('/').filter(Boolean).map(decodeURIComponent);
}

export function aller(chemin: string) {
  location.hash = '#/' + chemin.replace(/^\//, '');
}
