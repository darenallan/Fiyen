/**
 * Réglages GPS selon l'état du livreur.
 *
 * Module pur, sans import d'Expo : il se teste sous Node sans téléphone
 * (voir tests/profilGps.test.mjs). `tracking.ts` traduit la précision en
 * constante `expo-location`.
 *
 * Pourquoi deux profils : un livreur disponible attend une course, souvent à
 * l'arrêt, parfois des heures. La vue flotte n'a besoin que de savoir *dans
 * quel quartier* il se trouve pour choisir à qui confier une course. Le GPS en
 * haute précision toutes les 4 s pendant ces heures-là vide la batterie d'un
 * téléphone économique avant la fin de la journée, pour une précision dont
 * personne ne se sert. En course, au contraire, le destinataire suit le
 * colis : c'est là que la précision paie.
 */

export type StatutLivreurGps = 'offline' | 'dispo' | 'en_course';

export interface ProfilGps {
  nom: 'attente' | 'course';
  /**
   * `haute` : GPS (puce satellite). `equilibree` : réseau et wifi d'abord,
   * précision de l'ordre de la centaine de mètres, coût énergétique bien
   * moindre.
   */
  precision: 'haute' | 'equilibree';
  intervalleCaptureMs: number;
  /**
   * En dessous de ce déplacement, une position n'est pas retenue (sauf l'envoi
   * forcé qui maintient la présence). Il suit la précision : en équilibrée,
   * le bruit seul dépasse souvent 15 m, et un livreur immobile renverrait une
   * position à chaque capture.
   */
  seuilDeplacementMetres: number;
}

/**
 * Contrainte qui borne l'intervalle en attente : la présence expire côté
 * serveur après 30 s sans position (`POSITION_TTL_SECONDES`), et `tracking.ts`
 * ne force un envoi d'immobile qu'après 20 s. Une capture toutes les 10 s
 * garde un envoi sous les 30 s ; à 15 s, l'immobile ne repartirait qu'à 30 s
 * et le livreur clignoterait « hors ligne » sur la carte.
 */
export const PROFIL_ATTENTE: ProfilGps = {
  nom: 'attente',
  precision: 'equilibree',
  intervalleCaptureMs: 10_000,
  seuilDeplacementMetres: 50,
};

/** Fourchette 3-5 s du cahier des charges. */
export const PROFIL_COURSE: ProfilGps = {
  nom: 'course',
  precision: 'haute',
  intervalleCaptureMs: 4_000,
  seuilDeplacementMetres: 15,
};

/** Retrouve un profil par son nom (tel que mémorisé par tracking.ts). */
export function profilNomme(nom: string | null): ProfilGps {
  return nom === PROFIL_ATTENTE.nom ? PROFIL_ATTENTE : PROFIL_COURSE;
}

/** Hors service : aucun suivi (null). */
export function profilPour(statut: StatutLivreurGps): ProfilGps | null {
  switch (statut) {
    case 'en_course':
      return PROFIL_COURSE;
    case 'dispo':
      return PROFIL_ATTENTE;
    default:
      return null;
  }
}
