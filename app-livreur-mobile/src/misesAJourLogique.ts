// Règles des mises à jour à distance (EAS Update) — module pur, testé sans
// téléphone (tests/misesAJour.test.mjs).

/** Au plus une vérification par demi-heure : chaque vérification est une
 *  requête, et le livreur revient au premier plan des dizaines de fois par jour. */
export const INTERVALLE_VERIFICATION_MS = 30 * 60 * 1000;

/** Faut-il interroger le serveur de mises à jour maintenant ? Une horloge
 *  revenue en arrière (réglage manuel, batterie vidée) ne doit pas bloquer les
 *  vérifications jusqu'à ce qu'elle rattrape l'ancienne date. */
export function doitVerifier(
  derniere: number | null,
  maintenant: number,
  intervalle: number = INTERVALLE_VERIFICATION_MS,
): boolean {
  if (derniere === null) return true;
  if (maintenant < derniere) return true;
  return maintenant - derniere >= intervalle;
}

/** Peut-on recharger l'app pour appliquer une mise à jour téléchargée ?
 *  Seulement quand rien n'est en cours : pas connecté, ou hors service. En
 *  service, le suivi GPS tourne et le livreur peut avoir un écran ouvert ; la
 *  mise à jour attend le prochain démarrage ou la fin de service. */
export function peutAppliquer(etat: { connecte: boolean | null; statut?: string | null }): boolean {
  if (etat.connecte === false) return true;
  return etat.connecte === true && etat.statut === 'offline';
}
