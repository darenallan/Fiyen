// Séparé de serveur.ts : Login l'importe sans embarquer le faux serveur hors démo.
export const MODE_DEMO = import.meta.env.VITE_DEMO === '1';
export const IDENTIFIANTS_DEMO = { telephone: '+22670001003', motDePasse: 'motdepasse123' };
