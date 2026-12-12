// Mise en forme — module pur.

/** 12500 → « 12 500 FCFA », espaces insécables : le montant ne se coupe pas. */
export function fcfa(n: number): string {
  const chiffres = String(Math.round(Math.abs(n))).replace(/\B(?=(\d{3})+(?!\d))/g, ' ');
  return `${n < 0 ? '-' : ''}${chiffres} FCFA`;
}

const MOIS = ['janvier', 'février', 'mars', 'avril', 'mai', 'juin', 'juillet', 'août', 'septembre', 'octobre', 'novembre', 'décembre'];

/** « 11 décembre ». Écrit à la main : le moteur JS de React Native (Hermes)
 *  n'embarque pas toujours les données de langue de toLocaleDateString. */
export function dateCourte(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? '' : `${d.getDate()} ${MOIS[d.getMonth()]}`;
}
