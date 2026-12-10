import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import App from './App';
import './index.css';
import './partenaire.css';

// Démo autonome (`node livraison-demo/construire.mjs`) : le faux serveur doit
// être en place avant le premier appel à l'API. Hors démo, ce bloc disparaît
// du paquet.
if (import.meta.env.VITE_DEMO === '1') await import('./demo/serveur');

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>
);
