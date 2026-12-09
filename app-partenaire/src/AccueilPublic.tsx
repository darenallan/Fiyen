import { useEffect, useState, type FormEvent } from 'react';
import { api, ApiError, setToken, type CompagniePublique } from './api';
import { Marque } from './Marque';
import { IconeAlerte, IconeColis, IconeEpingle, IconeMoto, IconeVerrou } from './composants/Icones';

/**
 * Ce que voit un particulier qui ouvre le lien de la compagnie.
 *
 * Un seul geste attendu : « Demander un livreur ». Le compte se crée en trois
 * champs, juste avant la commande et non avant de savoir ce qu'on propose —
 * demander un mot de passe à quelqu'un qui n'a encore rien vu, c'est le perdre.
 *
 * Le nom de la compagnie est affiché en grand : le particulier doit savoir
 * chez qui il commande. Il n'y a pas de choix entre compagnies, et il n'y en
 * aura pas — ce n'est pas une marketplace (voir CLAUDE.md).
 */
export function AccueilPublic({
  code,
  onConnecte,
  onDejaUnCompte,
}: {
  code: string;
  onConnecte: () => void;
  onDejaUnCompte: () => void;
}) {
  const [compagnie, setCompagnie] = useState<CompagniePublique | null>(null);
  const [lienMort, setLienMort] = useState(false);
  const [inscription, setInscription] = useState(false);

  useEffect(() => {
    api
      .compagniePublique(code)
      .then(setCompagnie)
      .catch(() => setLienMort(true));
  }, [code]);

  if (lienMort) {
    return (
      <div className="app">
        <div className="apparition" style={{ marginTop: 56, textAlign: 'center' }}>
          <Marque taille="grand" />
          <div className="carte" style={{ marginTop: 32, textAlign: 'left' }}>
            <h2>Ce lien n’est plus actif</h2>
            <p className="attenue">
              La compagnie de livraison a peut-être changé son lien. Demandez-lui
              le nouveau, ou connectez-vous si vous avez déjà un compte.
            </p>
            <button type="button" className="contour bloc" onClick={onDejaUnCompte}>
              J’ai déjà un compte
            </button>
          </div>
        </div>
      </div>
    );
  }

  if (!compagnie) {
    return (
      <div className="app">
        <p className="attenue" style={{ padding: 24 }}>Chargement…</p>
      </div>
    );
  }

  if (inscription) {
    return (
      <Inscription
        compagnie={compagnie}
        onRetour={() => setInscription(false)}
        onConnecte={onConnecte}
        onDejaUnCompte={onDejaUnCompte}
      />
    );
  }

  return (
    <div className="app accueil-public">
      <div className="heros apparition">
        <p className="surtitre">Livraison de colis</p>
        <h1>{compagnie.nom}</h1>
        <p className="heros-sous">
          Un livreur vient chercher votre colis et le remet à votre destinataire.
          Vous suivez la course en direct.
        </p>
      </div>

      <button
        type="button"
        className="principal bloc grand bouton-demander apparition"
        onClick={() => setInscription(true)}
      >
        <IconeMoto />
        Demander un livreur
      </button>

      <section className="carte apparition">
        <h2>Comment ça marche</h2>
        <ol className="etapes-accueil">
          <li>
            <span className="jeton-info" aria-hidden="true"><IconeEpingle /></span>
            <div>
              <strong>Dites d’où part le colis et où il va</strong>
              <p className="attenue">Une adresse et un repère suffisent : « portail bleu après la boutique ».</p>
            </div>
          </li>
          <li>
            <span className="jeton-info" aria-hidden="true"><IconeColis /></span>
            <div>
              <strong>{compagnie.nom} vous envoie un livreur</strong>
              <p className="attenue">Vous recevez un numéro de course à donner si vous appelez.</p>
            </div>
          </li>
          <li>
            <span className="jeton-info" aria-hidden="true"><IconeVerrou /></span>
            <div>
              <strong>Suivez, sans donner de numéro</strong>
              <p className="attenue">
                Votre destinataire et le livreur échangent par une messagerie qui
                ne révèle le numéro de personne.
              </p>
            </div>
          </li>
        </ol>
      </section>

      <button type="button" className="lien centre" onClick={onDejaUnCompte}>
        J’ai déjà un compte
      </button>
    </div>
  );
}

function Inscription({
  compagnie,
  onRetour,
  onConnecte,
  onDejaUnCompte,
}: {
  compagnie: CompagniePublique;
  onRetour: () => void;
  onConnecte: () => void;
  onDejaUnCompte: () => void;
}) {
  const [nom, setNom] = useState('');
  const [telephone, setTelephone] = useState('');
  const [motDePasse, setMotDePasse] = useState('');
  const [erreur, setErreur] = useState<string | null>(null);
  const [enCours, setEnCours] = useState(false);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setErreur(null);
    setEnCours(true);
    try {
      const rep = await api.registerParticulier(compagnie.code, nom.trim(), telephone.trim(), motDePasse);
      setToken(rep.token, rep.refresh_token);
      onConnecte();
    } catch (err) {
      setErreur(err instanceof ApiError ? err.message : 'Inscription impossible');
    } finally {
      setEnCours(false);
    }
  }

  return (
    <div className="app">
      <div className="apparition" style={{ marginTop: 32 }}>
        <button type="button" className="lien" onClick={onRetour}>← Retour</button>
        <h1 style={{ marginTop: 16, marginBottom: 8 }}>Votre compte</h1>
        <p className="attenue" style={{ marginTop: 0, marginBottom: 24 }}>
          Trois informations, une seule fois. Ensuite, vous commandez chez{' '}
          {compagnie.nom} en quelques secondes.
        </p>

        {erreur && (
          <div className="bandeau-erreur" role="alert">
            <IconeAlerte />
            <span>{erreur}</span>
          </div>
        )}

        <form onSubmit={onSubmit} className="carte">
          <label>
            Votre nom
            <input value={nom} onChange={(e) => setNom(e.target.value)} required autoComplete="name" maxLength={120} />
          </label>
          <label>
            Téléphone
            <input
              type="tel"
              value={telephone}
              onChange={(e) => setTelephone(e.target.value)}
              placeholder="+22670000000"
              required
              autoComplete="tel"
            />
          </label>
          <label>
            Choisissez un mot de passe
            <input
              type="password"
              value={motDePasse}
              onChange={(e) => setMotDePasse(e.target.value)}
              minLength={8}
              required
              autoComplete="new-password"
            />
          </label>
          <p className="attenue" style={{ marginTop: 0 }}>
            Votre numéro n’est jamais montré au livreur.
          </p>
          <button type="submit" className="principal bloc" disabled={enCours}>
            {enCours ? 'Un instant…' : 'Continuer vers la commande'}
          </button>
        </form>

        <button type="button" className="lien centre" onClick={onDejaUnCompte}>
          J’ai déjà un compte
        </button>
      </div>
    </div>
  );
}
