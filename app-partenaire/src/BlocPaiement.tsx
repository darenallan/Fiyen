import { useCallback, useEffect, useState } from 'react';
import { api, ApiError, formaterPrix, type EtatPaiement, type StatutCourse } from './api';
import { IconeAlerte, IconeCheck } from './composants/Icones';

/**
 * Paiement mobile money d'une commande.
 *
 * Le bloc ne s'affiche que s'il a quelque chose à dire : un paiement à faire,
 * en cours ou passé. Tant qu'aucun agrégateur n'est branché, le serveur
 * répond `possible: false` et le bloc reste invisible — un bouton qui
 * répondrait « indisponible » à chaque commande n'apprendrait rien.
 *
 * Après la page de l'agrégateur, la confirmation peut prendre quelques
 * instants (elle passe par une consultation côté serveur) : « Vérifier » relit
 * l'état au lieu de présumer du résultat.
 */
export function BlocPaiement({ commandeId, statut }: { commandeId: string; statut: StatutCourse }) {
  const [etat, setEtat] = useState<EtatPaiement | null>(null);
  const [enCours, setEnCours] = useState(false);
  const [erreur, setErreur] = useState<string | null>(null);

  const charger = useCallback(async () => {
    try {
      setEtat(await api.etatPaiement(commandeId));
    } catch {
      // Silencieux : le paiement n'empêche pas de suivre la commande.
    }
  }, [commandeId]);

  // Relu à chaque changement de statut : une course livrée ou annulée change
  // ce qui est payable.
  useEffect(() => {
    void charger();
  }, [charger, statut]);

  async function payer() {
    setEnCours(true);
    setErreur(null);
    try {
      const p = await api.initierPaiement(commandeId);
      if (p.url_paiement) {
        // Même onglet : l'agrégateur renvoie ensuite vers l'espace partenaire.
        window.location.assign(p.url_paiement);
        return;
      }
      await charger();
    } catch (err) {
      setErreur(err instanceof ApiError ? err.message : 'Paiement impossible pour le moment');
    } finally {
      setEnCours(false);
    }
  }

  if (!etat) return null;
  const dernier = etat.dernier;
  if (!etat.possible && !dernier) return null;

  return (
    <section className="carte apparition bloc-paiement">
      <h2>Paiement</h2>

      {dernier?.statut === 'reussi' && (
        <p className="paiement-regle">
          <IconeCheck />
          <span>
            Réglée par mobile money · {formaterPrix(dernier.montant, dernier.devise)}
            {dernier.operateur && <> · {dernier.operateur}</>}
            {dernier.reference_operateur && <> · réf. {dernier.reference_operateur}</>}
          </span>
        </p>
      )}

      {dernier?.statut === 'anomalie' && (
        <div className="bandeau-erreur" role="status">
          <IconeAlerte />
          <span>
            Paiement reçu, en vérification{dernier.motif ? ` : ${dernier.motif}` : ''}. Votre compagnie
            reviendra vers vous.
          </span>
        </div>
      )}

      {dernier?.statut === 'en_attente' && (
        <>
          <p className="attenue">
            Paiement de {formaterPrix(dernier.montant, dernier.devise)} en cours. Si vous avez déjà validé sur
            votre téléphone, la confirmation arrive en quelques instants.
          </p>
          <div className="actions-paiement">
            {dernier.url_paiement && (
              <button type="button" className="contour" onClick={() => window.location.assign(dernier.url_paiement!)}>
                Reprendre le paiement
              </button>
            )}
            <button type="button" className="contour" onClick={() => void charger()}>
              Vérifier
            </button>
          </div>
        </>
      )}

      {etat.possible && dernier?.statut !== 'en_attente' && (
        <>
          {(dernier?.statut === 'echoue' || dernier?.statut === 'expire') && (
            <p className="attenue">La dernière tentative n’a pas abouti. Vous pouvez recommencer.</p>
          )}
          <button type="button" className="principal bloc" onClick={() => void payer()} disabled={enCours}>
            {enCours
              ? 'Ouverture de la page de paiement…'
              : `Payer ${etat.montant !== undefined ? formaterPrix(etat.montant, etat.devise) : ''} par mobile money`}
          </button>
        </>
      )}

      {erreur && (
        <div className="bandeau-erreur" role="alert">
          <IconeAlerte />
          <span>{erreur}</span>
        </div>
      )}
    </section>
  );
}
