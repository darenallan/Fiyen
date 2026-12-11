// Mises à jour à distance (EAS Update) : couleurs, textes, écrans et
// corrections arrivent sans repasser par le Play Store ni l'App Store.
//
// Au démarrage, expo-updates vérifie déjà tout seul (`checkAutomatically:
// ON_LOAD`), sans faire attendre l'écran (`fallbackToCacheTimeout: 0`) : la
// version téléchargée s'applique au démarrage suivant. Mais le suivi GPS garde
// l'app vivante en arrière-plan, parfois des jours : on revérifie donc au
// retour au premier plan, et on applique dès que c'est sans risque
// (`peutAppliquer`).
//
// Ce qui ne passe PAS par ici : tout changement natif (permission, version
// d'Expo, icône, nom). Il exige une nouvelle build, et d'incrémenter `version`
// dans app.json — c'est elle qui fixe le `runtimeVersion` (politique
// `appVersion`) et empêche d'envoyer un code à une app qui ne saurait pas
// l'exécuter.
import * as Updates from 'expo-updates';

import { doitVerifier } from './misesAJourLogique';

let derniereVerification: number | null = null;
let miseAJourPrete = false;

/** Vérifie et télécharge en arrière-plan. Ne recharge jamais l'app. */
export async function chercherMiseAJour(): Promise<void> {
  // En développement (Metro) ou dans Expo Go, le module est désactivé.
  if (__DEV__ || !Updates.isEnabled) return;
  const maintenant = Date.now();
  if (!doitVerifier(derniereVerification, maintenant)) return;
  derniereVerification = maintenant;
  try {
    const verification = await Updates.checkForUpdateAsync();
    if (!verification.isAvailable) return;
    const telechargement = await Updates.fetchUpdateAsync();
    if (telechargement.isNew) miseAJourPrete = true;
  } catch (err) {
    // Réseau coupé, serveur injoignable : on réessaiera à la prochaine
    // occasion. Une mise à jour manquée n'empêche pas de travailler.
    console.warn('Mise à jour à distance impossible :', err);
  }
}

/** Recharge l'app sur la version téléchargée, s'il y en a une. L'appelant
 *  décide si le moment s'y prête (voir `peutAppliquer`). */
export async function appliquerMiseAJourPrete(): Promise<void> {
  if (!miseAJourPrete) return;
  miseAJourPrete = false;
  try {
    await Updates.reloadAsync();
  } catch (err) {
    console.warn('Rechargement après mise à jour impossible :', err);
  }
}
