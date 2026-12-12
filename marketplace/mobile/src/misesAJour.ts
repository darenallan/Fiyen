// Mises à jour à distance (EAS Update) : écrans, textes et corrections
// arrivent sans repasser par le Play Store. expo-updates vérifie déjà au
// démarrage (ON_LOAD, sans faire attendre l'écran) ; on revérifie au retour
// au premier plan, et on applique quand c'est sans risque (logique/misesAJour).
//
// Ce qui ne passe PAS par ici : un changement natif (permission, version
// d'Expo, icône, nom) exige une nouvelle build et d'incrémenter `version`
// dans app.json — c'est elle qui fixe le runtimeVersion.
import * as Updates from 'expo-updates';

import { doitVerifier } from './logique/misesAJour';

let derniereVerification: number | null = null;
let miseAJourPrete = false;

export async function chercherMiseAJour(): Promise<void> {
  if (__DEV__ || !Updates.isEnabled) return;
  const maintenant = Date.now();
  if (!doitVerifier(derniereVerification, maintenant)) return;
  derniereVerification = maintenant;
  try {
    const v = await Updates.checkForUpdateAsync();
    if (!v.isAvailable) return;
    const t = await Updates.fetchUpdateAsync();
    if (t.isNew) miseAJourPrete = true;
  } catch (err) {
    // Réseau coupé : on réessaiera. Une mise à jour manquée n'empêche pas d'acheter.
    console.warn('Mise à jour à distance impossible :', err);
  }
}

export async function appliquerMiseAJourPrete(): Promise<void> {
  if (!miseAJourPrete) return;
  miseAJourPrete = false;
  try {
    await Updates.reloadAsync();
  } catch (err) {
    console.warn('Rechargement après mise à jour impossible :', err);
  }
}
