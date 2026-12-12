// Suivi d'une commande — module pur. Mêmes étapes que le site.

export const ETAPES: { cle: string[]; libelle: string }[] = [
  { cle: ['recue', 'a_verifier'], libelle: 'Commande reçue' },
  { cle: ['en_attente'], libelle: "Confirmée, livreur en cours d'attribution" },
  { cle: ['assignee'], libelle: 'Le livreur va à la boutique' },
  { cle: ['recuperee'], libelle: 'Colis récupéré' },
  { cle: ['en_route'], libelle: 'En route vers vous' },
  { cle: ['livree'], libelle: 'Livrée' },
];

export function estClose(statut: string): boolean {
  return statut === 'annulee' || statut === 'echec_livraison';
}

/** Index de l'étape en cours ; -1 pour un statut inconnu ou une commande close. */
export function etapeCourante(statut: string): number {
  return ETAPES.findIndex((e) => e.cle.includes(statut));
}

export type EtatEtape = 'faite' | 'courante' | 'a-venir';

export function etatEtape(i: number, statut: string): EtatEtape {
  const c = etapeCourante(statut);
  if (i < c || (i === c && statut === 'livree')) return 'faite';
  return i === c ? 'courante' : 'a-venir';
}

export function phraseStatut(statut: string): string {
  if (statut === 'annulee') return 'Cette commande a été annulée.';
  if (statut === 'echec_livraison') return "La livraison n'a pas pu aboutir. La boutique vous recontactera.";
  if (statut === 'livree') return 'Livrée. Merci pour votre commande !';
  return "Gardez cet écran ouvert ou revenez-y : il se met à jour tout seul.";
}

/** Plus rien ne bougera : inutile de continuer à interroger le serveur. */
export function suiviTermine(statut: string): boolean {
  return estClose(statut) || statut === 'livree';
}
