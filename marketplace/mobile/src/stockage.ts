// État gardé sur le téléphone : panier, commandes passées, coordonnées de
// livraison. Pas de compte acheteur en V1 ; un panier doit survivre à la
// fermeture de l'app et à une coupure réseau.
import AsyncStorage from '@react-native-async-storage/async-storage';
import { useSyncExternalStore } from 'react';

import { normaliser, type Panier } from './logique/panier';

const CLE_PANIER = 'toole-marche-panier';
const CLE_COMMANDES = 'toole-marche-commandes';
const CLE_COORD = 'toole-marche-coordonnees';

// ---------- Panier (mémoire + disque, abonnable) ----------

let panierCourant: Panier | null = null;
const abonnes = new Set<() => void>();

async function lireJson<T>(cle: string, defaut: T): Promise<T> {
  try {
    const brut = await AsyncStorage.getItem(cle);
    return brut ? (JSON.parse(brut) as T) : defaut;
  } catch {
    return defaut;
  }
}

/** À appeler une fois au démarrage, avant le premier rendu. */
export async function chargerPanier(): Promise<void> {
  panierCourant = normaliser(await lireJson<Panier | null>(CLE_PANIER, null));
  abonnes.forEach((f) => f());
}

export function lirePanier(): Panier | null {
  return panierCourant;
}

export function ecrirePanier(p: Panier | null): void {
  panierCourant = normaliser(p);
  abonnes.forEach((f) => f());
  // Écriture en arrière-plan : l'écran n'attend pas le disque.
  void (panierCourant
    ? AsyncStorage.setItem(CLE_PANIER, JSON.stringify(panierCourant))
    : AsyncStorage.removeItem(CLE_PANIER)
  ).catch(() => {});
}

export function usePanier(): Panier | null {
  return useSyncExternalStore(
    (f) => {
      abonnes.add(f);
      return () => abonnes.delete(f);
    },
    () => panierCourant,
  );
}

// ---------- Commandes passées sur ce téléphone ----------

export interface CommandeLocale {
  code: string;
  jeton: string;
  boutique: string;
  total: number;
  le: string;
}

export const mesCommandes = {
  lire: () => lireJson<CommandeLocale[]>(CLE_COMMANDES, []),
  async ajouter(c: CommandeLocale) {
    const l = [c, ...(await mesCommandes.lire()).filter((x) => x.jeton !== c.jeton)].slice(0, 30);
    await AsyncStorage.setItem(CLE_COMMANDES, JSON.stringify(l));
  },
};

// ---------- Coordonnées retenues pour la prochaine commande ----------

export interface Coordonnees {
  nom: string;
  telephone: string;
  adresse: string;
  repere: string;
  quartierId: string;
}

export const coordonnees = {
  lire: () => lireJson<Partial<Coordonnees>>(CLE_COORD, {}),
  ecrire: (c: Coordonnees) => AsyncStorage.setItem(CLE_COORD, JSON.stringify(c)).catch(() => {}),
};
