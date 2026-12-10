import { IconeBoutique, IconeColis, IconeListe, IconeProfil } from './Icones';

export type Onglet = 'suivi' | 'commandes' | 'profil';

/* Adresse de la marketplace Toolé, fixée au build. Elle a sa propre API et
   ses propres écrans : ici, ce n'est qu'un lien qui y mène. */
const URL_MARCHE = import.meta.env.VITE_MARCHE_URL ?? 'http://localhost:5178/';

/**
 * Navigation basse.
 *
 * Trois onglets, correspondant à ce que cette application fait : le
 * destinataire ne commande pas ici (c'est la compagnie de livraison qui crée
 * la course), donc ni « Explorer » ni « Panier ».
 *
 * « Boutiques » n'est pas un onglet mais un **lien** vers la marketplace
 * Toolé, une application à part qui consomme sa propre API. Il quitte donc
 * cet écran, et n'a jamais d'état actif.
 *
 * L'onglet actif est signalé par la couleur **et** par un trait supérieur, pour
 * rester identifiable sans percevoir la teinte.
 */
export function NavBas({
  actif,
  onChange,
  livraisonEnCours,
}: {
  actif: Onglet;
  onChange: (o: Onglet) => void;
  livraisonEnCours?: boolean;
}) {
  const onglets: { cle: Onglet; libelle: string; Icone: typeof IconeColis }[] = [
    { cle: 'suivi', libelle: 'Suivi', Icone: IconeColis },
    { cle: 'commandes', libelle: 'Commandes', Icone: IconeListe },
    { cle: 'profil', libelle: 'Profil', Icone: IconeProfil },
  ];

  return (
    <nav className="nav-bas" aria-label="Navigation principale">
      {onglets.slice(0, 2).map(({ cle, libelle, Icone }) => (
        <button
          key={cle}
          className={actif === cle ? 'actif' : ''}
          onClick={() => onChange(cle)}
          aria-current={actif === cle ? 'page' : undefined}
        >
          <Icone />
          {libelle}
          {cle === 'suivi' && livraisonEnCours && actif !== 'suivi' && (
            <span className="nav-point" aria-label="Livraison en cours" />
          )}
        </button>
      ))}
      <a className="nav-lien" href={URL_MARCHE}>
        <IconeBoutique />
        Boutiques
      </a>
      {onglets.slice(2).map(({ cle, libelle, Icone }) => (
        <button
          key={cle}
          className={actif === cle ? 'actif' : ''}
          onClick={() => onChange(cle)}
          aria-current={actif === cle ? 'page' : undefined}
        >
          <Icone />
          {libelle}
        </button>
      ))}
    </nav>
  );
}
