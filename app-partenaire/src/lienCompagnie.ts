import { CODE_COMPAGNIE_DEMO, MODE_DEMO } from './demo/identifiants';

/**
 * Code de la compagnie dont le particulier a ouvert le lien
 * (`…/?c=fiyen-demo`).
 *
 * Il est retenu dans le navigateur : après une déconnexion, ou en rouvrant
 * l'application depuis l'écran d'accueil du téléphone (sans paramètre
 * d'URL), le particulier doit retomber sur « Demander un livreur » chez la
 * même compagnie, pas sur un écran de connexion d'entreprise.
 */
const CLE = 'fiyen-code-compagnie';

export function codeCompagnieCourant(): string | null {
  // En démo, le profil seul décide : rien n'est lu ni retenu, sinon ouvrir la
  // démo particulier ferait ensuite ouvrir la démo entreprise sur son accueil.
  if (MODE_DEMO) return CODE_COMPAGNIE_DEMO;
  const duLien = new URLSearchParams(window.location.search).get('c');
  if (duLien) {
    const code = duLien.trim().toLowerCase();
    try {
      localStorage.setItem(CLE, code);
    } catch {
      // Navigation privée : le lien marche quand même, il ne sera juste pas retenu.
    }
    return code;
  }
  try {
    const retenu = localStorage.getItem(CLE);
    if (retenu) return retenu;
  } catch {
    // idem
  }
  return CODE_COMPAGNIE_DEMO;
}
