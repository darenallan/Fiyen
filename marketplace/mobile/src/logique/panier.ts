// Panier — module pur (tests/panier.test.mjs). Mêmes règles que le site
// (marketplace/web/src/etat.ts) : une commande ne part que d'une boutique, et
// les prix gardés ici ne servent qu'à l'affichage — le serveur recalcule tout.

export const QUANTITE_MAX = 99;

export interface LignePanier {
  articleId: string;
  nom: string;
  prix: number;
  vignette?: string;
  quantite: number;
}

export interface Panier {
  boutiqueId: string;
  boutiqueNom: string;
  lignes: LignePanier[];
}

/** Un panier sans ligne n'existe pas : on rend null, jamais un panier vide. */
export function normaliser(p: Panier | null): Panier | null {
  return p && Array.isArray(p.lignes) && p.lignes.length ? p : null;
}

/** Ajoute `q` exemplaires. Rend `conflit: true`, sans rien changer, si
 *  l'article vient d'une autre boutique que celle du panier. */
export function ajouter(
  p: Panier | null,
  boutique: { id: string; nom: string },
  ligne: Omit<LignePanier, 'quantite'>,
  q = 1,
): { panier: Panier | null; conflit: boolean } {
  if (p && p.boutiqueId !== boutique.id) return { panier: p, conflit: true };
  const n = Math.max(1, Math.min(QUANTITE_MAX, Math.floor(q)));
  const lignes = p ? [...p.lignes] : [];
  const i = lignes.findIndex((x) => x.articleId === ligne.articleId);
  if (i >= 0) lignes[i] = { ...lignes[i], quantite: Math.min(QUANTITE_MAX, lignes[i].quantite + n) };
  else lignes.push({ ...ligne, quantite: n });
  return { panier: { boutiqueId: boutique.id, boutiqueNom: boutique.nom, lignes }, conflit: false };
}

/** Fixe la quantité d'une ligne ; 0 la retire, et le dernier retrait vide le panier. */
export function changerQuantite(p: Panier | null, articleId: string, q: number): Panier | null {
  if (!p) return null;
  const n = Math.max(0, Math.min(QUANTITE_MAX, Math.floor(q)));
  const lignes = p.lignes
    .map((l) => (l.articleId === articleId ? { ...l, quantite: n } : l))
    .filter((l) => l.quantite > 0);
  return normaliser({ ...p, lignes });
}

export function nombreArticles(p: Panier | null): number {
  return p ? p.lignes.reduce((s, l) => s + l.quantite, 0) : 0;
}

/** Ce qu'on envoie au serveur : identifiants et quantités, jamais de prix. */
export function lignesPourServeur(p: Panier | null): { article_id: string; quantite: number }[] {
  return p ? p.lignes.map((l) => ({ article_id: l.articleId, quantite: l.quantite })) : [];
}

/** La vignette (400 px) d'une photo pleine taille : `/uploads/x.jpg` → `/uploads/x_v.jpg`. */
export function vignetteDe(photo?: string): string | undefined {
  return photo?.replace(/\.jpg$/, '_v.jpg');
}
