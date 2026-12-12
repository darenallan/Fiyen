// Adresses, inscrites dans l'app au build par le profil eas.json
// (EXPO_PUBLIC_*). En développement (`npx expo start`), les poser dans
// .env.local : depuis un téléphone, « localhost » n'est pas le poste.
export const API = (process.env.EXPO_PUBLIC_API_URL ?? 'http://localhost:8091').replace(/\/$/, '');

/** Le site public : les liens de suivi partagés y mènent, pas vers l'app. */
export const URL_PUBLIQUE = (process.env.EXPO_PUBLIC_URL_PUBLIQUE ?? 'http://localhost:5178').replace(/\/$/, '');

export function lienSuivi(jeton: string): string {
  return `${URL_PUBLIQUE}/#/suivi/${jeton}`;
}
