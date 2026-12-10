import type { StatutCourse } from './api';
import { IconeCheck, IconeColis, IconeMaison, IconeMoto, IconeProfil } from './composants/Icones';

// Vocabulaire des statuts, partagé par l'écran connecté (`EcranClient`) et
// la page publique de suivi par lien (`SuiviPublic`) : le destinataire doit
// lire les mêmes mots, qu'il ait un compte ou non.

/** Rafraîchissement lent : le statut évolue à l'échelle de la minute. */
export const INTERVALLE_RAFRAICHISSEMENT_MS = 20000;

export const EN_LIVRAISON: StatutCourse[] = ['assignee', 'recuperee', 'en_route'];

/** Étapes visibles par le client, dans l'ordre du parcours réel du colis.
 *  Chaque étape porte une icône : sur une liste de cinq lignes, un pictogramme
 *  se repère bien plus vite qu'un libellé lu de bout en bout. */
export const ETAPES: { statut: StatutCourse; libelle: string; Icone: typeof IconeColis }[] = [
  { statut: 'en_attente', libelle: 'Commande reçue', Icone: IconeCheck },
  { statut: 'assignee', libelle: 'Livreur assigné', Icone: IconeProfil },
  { statut: 'recuperee', libelle: 'Colis récupéré', Icone: IconeColis },
  { statut: 'en_route', libelle: 'En route vers vous', Icone: IconeMoto },
  { statut: 'livree', libelle: 'Livré', Icone: IconeMaison },
];

export const TITRES: Record<StatutCourse, string> = {
  en_attente: 'Commande enregistrée',
  assignee: 'Un livreur arrive',
  recuperee: 'Votre colis est pris en charge',
  en_route: 'Votre colis arrive',
  livree: 'Colis livré',
  annulee: 'Commande annulée',
  echec_livraison: 'Livraison non aboutie',
};

/** Ce que le client doit comprendre en une phrase, sans avoir à déduire. */
export const EXPLICATIONS: Record<StatutCourse, string> = {
  en_attente: 'Votre compagnie cherche un livreur disponible.',
  assignee: 'Il part récupérer votre colis.',
  recuperee: 'Le colis est entre ses mains.',
  en_route: 'Suivez sa position en direct ci-dessous.',
  livree: 'Livraison terminée. Merci !',
  annulee: 'Cette commande a été annulée.',
  echec_livraison: 'La remise n’a pas pu avoir lieu. L’expéditeur vous recontactera.',
};

/** Close sans livraison : ni barre de progression ni étapes à afficher. */
export function estCloseSansLivraison(statut: StatutCourse): boolean {
  return statut === 'annulee' || statut === 'echec_livraison';
}

export function indexEtape(statut: StatutCourse): number {
  const i = ETAPES.findIndex((e) => e.statut === statut);
  return i < 0 ? 0 : i;
}

/** Avancement en pourcentage, pour la barre du héros. */
export function progression(statut: StatutCourse): number {
  return Math.round((indexEtape(statut) / (ETAPES.length - 1)) * 100);
}

