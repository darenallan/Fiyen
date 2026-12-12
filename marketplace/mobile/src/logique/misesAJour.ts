// Règles des mises à jour à distance (EAS Update) — module pur, testé sans
// téléphone (tests/misesAJour.test.mjs). Même intervalle que l'app livreur.

export const INTERVALLE_VERIFICATION_MS = 30 * 60 * 1000;

/** Faut-il interroger le serveur de mises à jour maintenant ? Une horloge
 *  revenue en arrière ne doit pas bloquer les vérifications. */
export function doitVerifier(derniere: number | null, maintenant: number, intervalle = INTERVALLE_VERIFICATION_MS): boolean {
  if (derniere === null) return true;
  if (maintenant < derniere) return true;
  return maintenant - derniere >= intervalle;
}

/** Peut-on recharger l'app pour appliquer une mise à jour téléchargée ?
 *  Jamais pendant l'envoi d'une commande, ni sur l'écran du panier : un
 *  rechargement effacerait l'adresse en cours de saisie (le panier, lui, est
 *  gardé sur le téléphone). */
export function peutAppliquer(etat: { ecran: string; envoiEnCours: boolean }): boolean {
  return !etat.envoiEnCours && etat.ecran !== 'panier';
}
