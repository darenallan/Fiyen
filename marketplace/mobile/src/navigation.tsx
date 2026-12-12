// Navigation : une pile d'écrans par onglet, sans bibliothèque. Trois onglets,
// comme le site et les autres apps Toolé : Boutiques, Panier, Commandes.
// Le bouton « retour » d'Android dépile ; en bas de pile, il ramène à
// l'onglet Boutiques avant de quitter l'app.
import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from 'react';

export type Route =
  | { nom: 'accueil' }
  | { nom: 'boutique'; id: string }
  | { nom: 'article'; id: string }
  | { nom: 'panier' }
  | { nom: 'commandes' }
  | { nom: 'suivi'; jeton: string };

export type Onglet = 'boutiques' | 'panier' | 'commandes';

const RACINES: Record<Onglet, Route> = {
  boutiques: { nom: 'accueil' },
  panier: { nom: 'panier' },
  commandes: { nom: 'commandes' },
};

interface Nav {
  route: Route;
  onglet: Onglet;
  aller: (r: Route) => void;
  /** Vers un onglet, éventuellement avec un écran par-dessus sa racine. */
  basculer: (o: Onglet, puis?: Route) => void;
  /** Rend false s'il n'y avait rien à dépiler (l'app peut alors se fermer). */
  retour: () => boolean;
}

const Contexte = createContext<Nav | null>(null);

export function FournisseurNavigation({ children }: { children: ReactNode }) {
  const [onglet, setOnglet] = useState<Onglet>('boutiques');
  const [piles, setPiles] = useState<Record<Onglet, Route[]>>({
    boutiques: [RACINES.boutiques],
    panier: [RACINES.panier],
    commandes: [RACINES.commandes],
  });

  const aller = useCallback(
    (r: Route) => setPiles((p) => ({ ...p, [onglet]: [...p[onglet], r] })),
    [onglet],
  );

  const basculer = useCallback((o: Onglet, puis?: Route) => {
    setOnglet(o);
    setPiles((p) => ({ ...p, [o]: puis ? [RACINES[o], puis] : [RACINES[o]] }));
  }, []);

  const retour = useCallback(() => {
    const pile = piles[onglet];
    if (pile.length > 1) {
      setPiles((p) => ({ ...p, [onglet]: p[onglet].slice(0, -1) }));
      return true;
    }
    if (onglet !== 'boutiques') {
      setOnglet('boutiques');
      return true;
    }
    return false;
  }, [piles, onglet]);

  const pile = piles[onglet];
  const valeur = useMemo(
    () => ({ route: pile[pile.length - 1], onglet, aller, basculer, retour }),
    [pile, onglet, aller, basculer, retour],
  );
  return <Contexte.Provider value={valeur}>{children}</Contexte.Provider>;
}

export function useNav(): Nav {
  const n = useContext(Contexte);
  if (!n) throw new Error('useNav hors de FournisseurNavigation');
  return n;
}
