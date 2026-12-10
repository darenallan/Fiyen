import { useEffect, useRef } from 'react';
import { NavLink, Outlet, useLocation } from 'react-router-dom';
import { useAuth } from '../auth/AuthContext';
import { useCommandesEntrantes } from '../api/CommandesEntrantesContext';
import { Marque } from './Marque';
import './Layout.css';

export function Layout() {
  const { logout } = useAuth();
  const { commandes } = useCommandesEntrantes();
  const navRef = useRef<HTMLElement>(null);
  const { pathname } = useLocation();

  // Sur téléphone, la navigation est une rangée qui défile : sans ça, la page
  // courante (« Tarifs », par exemple) pouvait rester hors de l'écran. Sans
  // effet sur ordinateur, où la colonne ne défile pas horizontalement.
  useEffect(() => {
    const nav = navRef.current;
    const actif = nav?.querySelector<HTMLElement>('a.actif');
    if (!nav || !actif || nav.scrollWidth <= nav.clientWidth) return;
    const ecart = actif.getBoundingClientRect().left - nav.getBoundingClientRect().left;
    nav.scrollLeft += ecart - (nav.clientWidth - actif.offsetWidth) / 2;
  }, [pathname]);

  return (
    <div className="mise-en-page">
      <aside className="barre-laterale">
        <div className="marque-bloc">
          <Marque />
        </div>
        <nav ref={navRef}>
          <NavLink to="/" end className={({ isActive }) => (isActive ? 'actif' : '')}>
            Tableau de bord
          </NavLink>
          <NavLink to="/statistiques" className={({ isActive }) => (isActive ? 'actif' : '')}>
            Statistiques
          </NavLink>
          <NavLink to="/livreurs" className={({ isActive }) => (isActive ? 'actif' : '')}>
            Flotte
          </NavLink>
          <NavLink to="/courses" className={({ isActive }) => (isActive ? 'actif' : '')}>
            Courses
          </NavLink>
          <NavLink to="/entrantes" className={({ isActive }) => (isActive ? 'actif' : '')}>
            Entrantes
            {/* Compteur plutôt qu'une simple pastille : « 3 » dit combien de
                clients attendent, une pastille dirait seulement « il y a
                quelque chose ». */}
            {commandes.length > 0 && (
              <span className="compteur-nav" aria-label={`${commandes.length} commande(s) en attente`}>
                {commandes.length}
              </span>
            )}
          </NavLink>
          <NavLink to="/partenaires" className={({ isActive }) => (isActive ? 'actif' : '')}>
            Partenaires
          </NavLink>
          <NavLink to="/tarifs" className={({ isActive }) => (isActive ? 'actif' : '')}>
            Tarifs
          </NavLink>
        </nav>
        <button className="secondaire" onClick={logout}>
          Déconnexion
        </button>
      </aside>
      <main className="contenu">
        <Outlet />
      </main>
    </div>
  );
}
