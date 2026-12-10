import { IconeListe } from './composants/Icones';
import { panier, usePanier, useRoute } from './etat';
import { Admin } from './pages/Admin';
import {
  Accueil, IconeBoutique, IconeSac, PageArticle, PageBoutique, PageCommandes, PagePanier, PageSuivi,
} from './pages/Public';

/**
 * Navigation basse à trois onglets, comme les autres applications Toolé.
 * L'onglet actif est signalé par la couleur et par un trait (jamais la
 * couleur seule) ; le nombre d'articles du panier est dit en toutes lettres
 * aux lecteurs d'écran.
 */
function NavBas({ actif }: { actif: string }) {
  const n = panier.nombre(usePanier());
  const onglets = [
    { cle: 'boutiques', href: '#/', libelle: 'Boutiques', Icone: IconeBoutique },
    { cle: 'panier', href: '#/panier', libelle: 'Panier', Icone: IconeSac },
    { cle: 'commandes', href: '#/commandes', libelle: 'Commandes', Icone: IconeListe },
  ];
  return (
    <nav className="nav-bas nav-liens" aria-label="Navigation principale">
      {onglets.map(({ cle, href, libelle, Icone }) => (
        <a key={cle} href={href} className={actif === cle ? 'actif' : ''} aria-current={actif === cle ? 'page' : undefined}>
          <Icone />
          {libelle}
          {cle === 'panier' && n > 0 && (
            <span className="compteur" aria-label={`${n} article${n > 1 ? 's' : ''}`}>{n}</span>
          )}
        </a>
      ))}
    </nav>
  );
}

export default function App() {
  const route = useRoute();
  const [page, id] = route;

  if (page === 'admin') return <Admin route={route.slice(1)} />;

  let ecran;
  let onglet = 'boutiques';
  switch (page) {
    case 'b':
      ecran = <PageBoutique key={id} id={id} />;
      break;
    case 'a':
      ecran = <PageArticle key={id} id={id} />;
      break;
    case 'panier':
      ecran = <PagePanier />;
      onglet = 'panier';
      break;
    case 'suivi':
      ecran = <PageSuivi key={id} jeton={id} />;
      onglet = 'commandes';
      break;
    case 'commandes':
      ecran = <PageCommandes />;
      onglet = 'commandes';
      break;
    default:
      ecran = <Accueil />;
  }
  return (
    <div className="app-marche">
      {ecran}
      <NavBas actif={onglet} />
    </div>
  );
}
