import { lazy, Suspense, useCallback, useEffect, useState } from 'react';
import {
  ApiError,
  lireSuiviPublic,
  urlWebSocketSuiviPublic,
  type StatutCourse,
  type SuiviPublic as Suivi,
} from './api';
import { Marque } from './Marque';
import { Route } from './composants/Route';
import { SqueletteCourse, SqueletteEtapes } from './composants/Squelette';
import { IconeAlerte, IconeColis } from './composants/Icones';
import {
  ETAPES,
  EXPLICATIONS,
  INTERVALLE_RAFRAICHISSEMENT_MS,
  TITRES,
  indexEtape,
  progression,
  estCloseSansLivraison,
} from './statuts';

const CarteSuivi = lazy(() => import('./CarteSuivi').then((m) => ({ default: m.CarteSuivi })));

/**
 * Suivi en direct par lien, sans compte — `/suivi/:jeton`.
 *
 * C'est ce que reçoit le destinataire d'une commande partenaire, par WhatsApp :
 * il n'a pas l'application, souvent pas de compte, et ne doit pas avoir à en
 * créer un pour savoir où en est son colis. Pas de messagerie ici : le canal
 * masqué exige de savoir qui parle, ce qu'un lien transférable ne garantit pas.
 */

/** Le journal nomme `creee` ce que le statut appelle `en_attente`. */
function typeJournal(statut: StatutCourse): string {
  return statut === 'en_attente' ? 'creee' : statut;
}

function heure(iso: string): string {
  return new Date(iso).toLocaleTimeString('fr-FR', { hour: '2-digit', minute: '2-digit' });
}

function Etapes({ suivi }: { suivi: Suivi }) {
  if (estCloseSansLivraison(suivi.statut)) return null;
  const indexCourant = indexEtape(suivi.statut);
  // Une étape peut avoir été franchie plusieurs fois au journal (rare) : la
  // dernière fait foi.
  const horaires = new Map(suivi.etapes.map((e) => [e.type as string, e.horodatage]));

  return (
    <div className="etapes">
      {ETAPES.map((etape, i) => {
        const faite = i < indexCourant;
        const courante = i === indexCourant;
        const quand = horaires.get(typeJournal(etape.statut));
        const { Icone } = etape;
        return (
          <div
            key={etape.statut}
            className={`etape-ligne ${faite ? 'faite' : ''} ${courante ? 'courante' : ''} ${
              !faite && !courante ? 'a-venir' : ''
            }`}
          >
            <span className="etape-pastille">
              <Icone className="etape-icone" />
            </span>
            <div>
              <div className="etape-libelle">
                {etape.libelle}
                {courante && <span className="sr-only"> — étape en cours</span>}
              </div>
              {/* Ici le journal donne l'heure réelle de chaque étape franchie. */}
              {(faite || courante) && quand && <div className="etape-meta">{heure(quand)}</div>}
            </div>
          </div>
        );
      })}
    </div>
  );
}

export function SuiviPublic({ jeton }: { jeton: string }) {
  const [suivi, setSuivi] = useState<Suivi | null>(null);
  const [introuvable, setIntrouvable] = useState(false);
  const [erreur, setErreur] = useState<string | null>(null);

  const rafraichir = useCallback(async () => {
    try {
      setSuivi(await lireSuiviPublic(jeton));
      setErreur(null);
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) setIntrouvable(true);
      else setErreur('Connexion au serveur impossible — nouvel essai dans quelques secondes.');
    }
  }, [jeton]);

  useEffect(() => {
    void rafraichir();
    const timer = window.setInterval(rafraichir, INTERVALLE_RAFRAICHISSEMENT_MS);
    // Un téléphone en veille gèle les minuteries : au retour sur l'onglet, le
    // statut affiché peut dater de longtemps.
    const auRetour = () => {
      if (document.visibilityState === 'visible') void rafraichir();
    };
    document.addEventListener('visibilitychange', auRetour);
    return () => {
      clearInterval(timer);
      document.removeEventListener('visibilitychange', auRetour);
    };
  }, [rafraichir]);

  useEffect(() => {
    if (suivi) document.title = `${suivi.numero} — ${TITRES[suivi.statut]}`;
  }, [suivi]);

  if (introuvable) {
    return (
      <div className="app">
        <div className="entete">
          <Marque />
        </div>
        <div className="carte etat-vide apparition">
          <div className="illus">
            <IconeColis />
          </div>
          <h1>Lien expiré ou invalide</h1>
          <p className="attenue" style={{ marginTop: 10 }}>
            Ce lien de suivi n’est plus valable. Demandez-en un nouveau à la personne qui vous
            l’a envoyé.
          </p>
        </div>
      </div>
    );
  }

  return (
    <div className="app">
      <div className="entete">
        <Marque />
        {suivi && <span className="muet mono">{suivi.numero}</span>}
      </div>

      {erreur && (
        <div className="bandeau-erreur" role="status">
          <IconeAlerte className="icone-inline" />
          <span>{erreur}</span>
        </div>
      )}

      {!suivi ? (
        <>
          <SqueletteCourse />
          <SqueletteEtapes />
        </>
      ) : (
        <div className="cascade">
          <div className="heros">
            <span className="badge">
              <span className={`pastille ${suivi.en_direct ? 'vivante' : ''}`} />
              {suivi.compagnie_nom}
            </span>

            <h1 style={{ marginTop: 16 }}>{TITRES[suivi.statut]}</h1>
            <p className="sous">{EXPLICATIONS[suivi.statut]}</p>

            {!estCloseSansLivraison(suivi.statut) && (
              <>
                <Route progression={progression(suivi.statut)} />
                <div className="heros-progres">
                  <span style={{ '--progression': progression(suivi.statut) } as React.CSSProperties} />
                </div>
                <div className="heros-etape">
                  <span>
                    Étape {indexEtape(suivi.statut) + 1} sur {ETAPES.length}
                  </span>
                  <span>{progression(suivi.statut)} %</span>
                </div>
              </>
            )}

            <div className="trajet">
              <div className="trajet-point">
                <span className="trajet-marque" aria-hidden="true">B</span>
                <span className="trajet-adresse">
                  <span className="muet" style={{ display: 'block' }}>Livraison</span>
                  {suivi.adresse_arrivee}
                  {suivi.repere_arrivee && (
                    <span className="muet" style={{ display: 'block' }}>
                      {suivi.repere_arrivee}
                    </span>
                  )}
                </span>
              </div>
            </div>
          </div>

          <div className="carte">
            <h2 style={{ marginBottom: 18 }}>Progression</h2>
            <Etapes suivi={suivi} />
          </div>

          {suivi.en_direct && (
            <Suspense fallback={<p className="attenue">Chargement de la carte…</p>}>
              <CarteSuivi
                cle={jeton}
                ouvrirSocket={async () => urlWebSocketSuiviPublic(jeton)}
                positionInitiale={suivi.position}
                arrivee={suivi.point_arrivee}
                onSuiviFerme={() => void rafraichir()}
              />
            </Suspense>
          )}

          <p className="muet" style={{ textAlign: 'center', marginTop: 8 }}>
            Le livreur n’a pas accès à votre numéro, et vous ne voyez pas le sien.
          </p>
        </div>
      )}
    </div>
  );
}
