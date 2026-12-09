// Séparé de serveur.ts : Login l'importe sans embarquer le faux serveur hors démo.
export const MODE_DEMO = import.meta.env.VITE_DEMO === '1';
/** Compte principal de l'entreprise. */
export const IDENTIFIANTS_DEMO = { telephone: '+22670001004', motDePasse: 'motdepasse123' };
/** Collaboratrice : commande au nom de l'entreprise, ne gère rien. */
export const IDENTIFIANTS_COLLABORATRICE = { telephone: '+22670001005', motDePasse: 'motdepasse123' };
/** Invitation en attente, pour montrer l'activation d'un compte. */
export const INVITATION_DEMO = { telephone: '+22670001011', code: '482915' };

/**
 * Profil de démo : `particulier` construit la démo « Demander un livreur »
 * (Fiyen-particulier-demo.html), où l'on arrive par le lien de la compagnie
 * sans compte. Sans profil, c'est la démo de l'entreprise cliente.
 */
export const PROFIL_DEMO = MODE_DEMO ? (import.meta.env.VITE_DEMO_PROFIL ?? 'entreprise') : null;

/** Hors démo, aucun code par défaut : seul le lien de la compagnie en donne un. */
export const CODE_COMPAGNIE_DEMO = PROFIL_DEMO === 'particulier' ? 'fiyen-demo' : null;
