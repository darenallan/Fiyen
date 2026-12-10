import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import './index.css';
import './marche.css';
import App from './App';

// Démo autonome (livraison-demo/construire.mjs) : un faux serveur remplace l'API.
if (import.meta.env.VITE_DEMO === '1') await import('./demo/serveur');

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
