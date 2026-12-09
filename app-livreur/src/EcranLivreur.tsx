import { useCallback, useEffect, useRef, useState } from 'react';
import { api, ApiError, type Course, type Livreur, type StatutCourse } from './api';
import { TrackingLivreur, type EtatTracking } from './tracking';
import { ChatMasque } from './ChatMasque';
import { Marque } from './Marque';
import type { BrouillonPreuve } from './api';
import { EcranRemise } from './EcranRemise';
import { envoyerOuMettreEnAttente, rejouerFile } from './filePreuves';
import { NavBas, type Onglet } from './composants/NavBas';
import { IconeAlerte, IconeVerrou } from './composants/Icones';

/**
 * Rafraîchissement des courses. Volontairement lent : sur un forfait data
 * burkinabè, interroger l'API trop souvent coûte au livreur. Les changements
 * qu'il déclenche lui-même mettent la liste à jour immédiatement.
 */
const INTERVALLE_RAFRAICHISSEMENT_MS = 20000;

const LIBELLES_STATUT_COURSE: Record<StatutCourse, string> = {
  en_attente: 'En attente',
  assignee: 'À récupérer',
  recuperee: 'Colis récupéré',
  en_route: 'En livraison',
  livree: 'Livrée',
  annulee: 'Annulée',
  echec_livraison: 'Échec de livraison',
};

/** Prochaine étape proposée au livreur pour une course donnée. */
const ETAPE_SUIVANTE: Partial<Record<StatutCourse, { statut: StatutCourse; libelle: string }>> = {
  assignee: { statut: 'recuperee', libelle: "J'ai récupéré le colis" },
  recuperee: { statut: 'en_route', libelle: 'Je pars en livraison' },
  en_route: { statut: 'livree', libelle: 'Colis livré' },
};

/**
 * Motifs d'échec proposés au livreur : un choix d'un geste plutôt qu'une
 * saisie au clavier devant une porte. La compagnie lit ce motif tel quel.
 */
const MOTIFS_ECHEC = [
  'Destinataire absent',
  'Destinataire injoignable',
  'Adresse introuvable',
  'Colis refusé',
];

/** L'échec ne se déclare qu'une fois le colis en main. */
const ECHEC_POSSIBLE: StatutCourse[] = ['recuperee', 'en_route'];

/**
 * Ouvre l'application de cartes du téléphone sur l'adresse de l'étape.
 *
 * Par l'adresse en texte et non par un point GPS : le livreur ne reçoit pas
 * les coordonnées, et l'épingle reste facultative à la commande. Le pays est
 * ajouté pour que la recherche ne parte pas sur une homonyme à l'étranger.
 */
function ouvrirItineraire(adresse: string) {
  const destination = encodeURIComponent(`${adresse}, Burkina Faso`);
  window.open(`https://www.google.com/maps/dir/?api=1&destination=${destination}`, '_blank', 'noopener');
}

const ETAT_TRACKING_INITIAL: EtatTracking = {
  actif: false,
  connecte: false,
  positionsEnAttente: 0,
  dernierePosition: null,
  erreur: null,
};

export function EcranLivreur({ onDeconnexion }: { onDeconnexion: () => void }) {
  const [livreur, setLivreur] = useState<Livreur | null>(null);
  const [courses, setCourses] = useState<Course[]>([]);
  const [erreur, setErreur] = useState<string | null>(null);
  const [actionEnCours, setActionEnCours] = useState(false);
  const [courseEnEchec, setCourseEnEchec] = useState<string | null>(null);
  const [etatTracking, setEtatTracking] = useState<EtatTracking>(ETAT_TRACKING_INITIAL);
  const [courseEnDiscussion, setCourseEnDiscussion] = useState<string | null>(null);
  const [courseARemettre, setCourseARemettre] = useState<Course | null>(null);
  const [onglet, setOnglet] = useState<Onglet>('service');

  const trackingRef = useRef<TrackingLivreur | null>(null);
  if (trackingRef.current === null) {
    trackingRef.current = new TrackingLivreur(setEtatTracking);
  }

  const rafraichir = useCallback(async () => {
    try {
      const [profil, mesCourses] = await Promise.all([api.monProfil(), api.mesCourses()]);
      setLivreur(profil);
      setCourses(mesCourses ?? []);
      setErreur(null);
    } catch (err) {
      // Une coupure réseau ne doit pas vider l'écran : on garde l'affichage
      // précédent et on signale seulement que les données peuvent dater.
      setErreur(err instanceof ApiError ? err.message : 'Connexion au serveur impossible');
    }
  }, []);

  useEffect(() => {
    rafraichir();
    const timer = window.setInterval(rafraichir, INTERVALLE_RAFRAICHISSEMENT_MS);
    return () => clearInterval(timer);
  }, [rafraichir]);

  // Le tracking suit le statut serveur : actif dès que le livreur n'est plus hors ligne.
  const enService = livreur !== null && livreur.statut !== 'offline';
  useEffect(() => {
    const tracking = trackingRef.current!;
    if (enService) tracking.demarrer();
    else tracking.arreter();
  }, [enService]);

  // GPS haute précision seulement quand le livreur porte une course.
  const enCourse = livreur?.statut === 'en_course';
  useEffect(() => {
    trackingRef.current!.ajusterPrecision(enCourse);
  }, [enCourse]);

  // Filet de sécurité : coupe le GPS et la socket si l'app est fermée/rechargée.
  useEffect(() => {
    const tracking = trackingRef.current!;
    return () => tracking.arreter();
  }, []);

  async function basculerStatut() {
    if (!livreur) return;
    setActionEnCours(true);
    try {
      const cible = livreur.statut === 'offline' ? 'dispo' : 'offline';
      const { statut } = await api.changerStatut(cible);
      setLivreur({ ...livreur, statut });
      setErreur(null);
    } catch (err) {
      setErreur(err instanceof ApiError ? err.message : 'Changement de statut impossible');
    } finally {
      setActionEnCours(false);
    }
  }

  async function signalerEchec(course: Course, motif: string) {
    setActionEnCours(true);
    setErreur(null);
    try {
      await api.signalerEchec(course.id, motif);
      setCourseEnEchec(null);
      await rafraichir();
    } catch (err) {
      setErreur(err instanceof ApiError ? err.message : 'Signalement impossible');
    } finally {
      setActionEnCours(false);
    }
  }

  async function avancerCourse(course: Course, statut: StatutCourse) {
    // La remise passe par un écran dédié : c'est le seul moment où l'on
    // recueille quelque chose du destinataire, et le seul qui ne se rejoue pas.
    if (statut === 'livree') {
      setCourseARemettre(course);
      return;
    }
    setActionEnCours(true);
    try {
      await api.changerStatutCourse(course.id, statut);
      await rafraichir();
    } catch (err) {
      setErreur(err instanceof ApiError ? err.message : 'Mise à jour impossible');
    } finally {
      setActionEnCours(false);
    }
  }

  /**
   * Clôt la course, puis dépose la preuve.
   *
   * L'ordre compte et n'est pas symétrique : si la preuve échoue, la livraison
   * reste enregistrée et la preuve part en file. L'inverse — conditionner la
   * clôture à la montée d'une image — laisserait un livreur bloqué devant un
   * portail avec une course qu'il ne peut pas fermer.
   */
  async function terminerRemise(course: Course, preuve: BrouillonPreuve | null) {
    setActionEnCours(true);
    setErreur(null);
    try {
      await api.changerStatutCourse(course.id, 'livree');
    } catch (err) {
      setErreur(err instanceof ApiError ? err.message : 'Mise à jour impossible');
      setActionEnCours(false);
      return;
    }

    if (preuve) {
      try {
        const partie = await envoyerOuMettreEnAttente(course.id, preuve);
        if (!partie) {
          setErreur('Livraison enregistrée. La preuve partira dès le retour du réseau.');
        }
      } catch (err) {
        // Un refus définitif du serveur : le dire sans laisser croire que la
        // livraison a échoué, car elle est passée.
        setErreur(
          'Livraison enregistrée, mais la preuve a été refusée : ' +
            (err instanceof ApiError ? err.message : 'format invalide')
        );
      }
    }

    setCourseARemettre(null);
    await rafraichir();
    setActionEnCours(false);
  }

  // Une preuve mise de côté pendant une coupure doit repartir sans que le
  // livreur ait à y penser : au démarrage, et dès que le navigateur signale
  // le retour du réseau.
  useEffect(() => {
    void rejouerFile();
    const auRetour = () => void rejouerFile();
    window.addEventListener('online', auRetour);
    return () => window.removeEventListener('online', auRetour);
  }, []);

  function deconnecter() {
    trackingRef.current?.arreter();
    onDeconnexion();
  }

  if (!livreur) {
    return (
      <div className="app">
        <p className="attenue" style={{ marginTop: 48 }}>Chargement…</p>
        {erreur && <p className="erreur">{erreur}</p>}
      </div>
    );
  }

  const courseAAgir = courses.filter((c) => ETAPE_SUIVANTE[c.statut] !== undefined).length;

  if (courseARemettre) {
    return (
      <EcranRemise
        course={courseARemettre}
        enCours={actionEnCours}
        onRetour={() => setCourseARemettre(null)}
        onValider={(preuve) => void terminerRemise(courseARemettre, preuve)}
      />
    );
  }

  return (
    <>
    <div className="app">
      <div className="entete">
        <Marque />
        <span className="muet">{courses.length > 0 ? `${courses.length} course${courses.length > 1 ? 's' : ''}` : ''}</span>
      </div>

      {erreur && (
        <div className="bandeau-erreur" role="status">
          <IconeAlerte className="icone-inline" />
          <span>{erreur}</span>
        </div>
      )}

      {onglet === 'service' && (<div className="cascade">

      <div className={`heros ${livreur.statut === 'offline' ? 'heros-sourd' : ''}`}>
        <span className="badge">
          <span className={`pastille ${livreur.statut === 'en_course' ? 'vivante' : ''}`} />
          {livreur.statut === 'offline'
            ? 'Hors service'
            : livreur.statut === 'dispo'
              ? 'Disponible'
              : 'En course'}
        </span>
        <h1 style={{ marginTop: 16 }}>{livreur.nom}</h1>
        <p className="sous">
          {livreur.statut === 'offline'
            ? 'Prenez votre service pour recevoir des courses.'
            : livreur.statut === 'dispo'
              ? 'Vous êtes visible par votre compagnie.'
              : `${courseAAgir} course${courseAAgir > 1 ? 's' : ''} à traiter.`}
        </p>
      </div>

      <div className="carte">
        <button
          onClick={basculerStatut}
          disabled={actionEnCours || livreur.statut === 'en_course'}
          className={livreur.statut === 'offline' ? '' : 'danger'}
        >
          {livreur.statut === 'offline' ? 'Prendre mon service' : 'Terminer mon service'}
        </button>
        {livreur.statut === 'en_course' && (
          <p className="attenue" style={{ marginTop: 12 }}>
            Terminez votre course en cours avant de quitter le service.
          </p>
        )}
      </div>

      {enService && (
        <div className="carte">
          <h2>Position GPS</h2>
          <div className="ligne-etat">
            <span className="attenue">Envoi au serveur</span>
            <span className={`badge ${etatTracking.connecte ? 'succes' : 'erreur'}`}>
              <span className="pastille" />
              {etatTracking.connecte ? 'Connecté' : 'Hors ligne'}
            </span>
          </div>
          <div className="ligne-etat">
            <span className="attenue">En attente d'envoi</span>
            <strong>{etatTracking.positionsEnAttente}</strong>
          </div>
          <div className="ligne-etat">
            <span className="attenue">Dernière position</span>
            <strong>
              {etatTracking.dernierePosition
                ? `${etatTracking.dernierePosition.latitude.toFixed(4)}, ${etatTracking.dernierePosition.longitude.toFixed(4)}`
                : '—'}
            </strong>
          </div>
          {!etatTracking.connecte && etatTracking.positionsEnAttente > 0 && (
            <p className="attenue" style={{ marginTop: 12 }}>
              Vos positions sont gardées sur le téléphone et seront envoyées au retour du réseau.
            </p>
          )}
          {etatTracking.erreur && <p className="erreur">{etatTracking.erreur}</p>}
        </div>
      )}

      </div>)}

      {onglet === 'courses' && (<div className="cascade">
      {courseEnDiscussion && (
        <ChatMasque courseId={courseEnDiscussion} onFermer={() => setCourseEnDiscussion(null)} />
      )}

      <div className="carte">
        <h2>Mes courses</h2>
        {courses.length === 0 ? (
          <p className="attenue" style={{ margin: 0 }}>
            {enService
              ? 'Aucune course pour le moment. Gardez l’application ouverte, la liste se met à jour toute seule.'
              : 'Prenez votre service pour recevoir des courses.'}
          </p>
        ) : (
          courses.map((course) => {
            const suivante = ETAPE_SUIVANTE[course.statut];
            return (
              <div key={course.id} className="course">
                <span className={`badge ${course.statut === 'livree' ? 'succes' : 'actif'}`}>{LIBELLES_STATUT_COURSE[course.statut]}</span>
                <div className="trajet">
                  <div className="etape">
                    <span className="puce">A</span>
                    <span>{course.adresse_depart}</span>
                  </div>
                  <div className="etape">
                    <span className="puce">B</span>
                    <span>{course.adresse_arrivee}</span>
                  </div>
                </div>
                {suivante && (
                  <button
                    onClick={() => avancerCourse(course, suivante.statut)}
                    disabled={actionEnCours}
                  >
                    {suivante.libelle}
                  </button>
                )}
                {suivante && (
                  <button
                    className="contour"
                    onClick={() => ouvrirItineraire(
                      course.statut === 'assignee' ? course.adresse_depart : course.adresse_arrivee,
                    )}
                    style={{ marginTop: 8 }}
                  >
                    {course.statut === 'assignee' ? 'Itinéraire vers le retrait (A)' : 'Itinéraire vers la livraison (B)'}
                  </button>
                )}
                {ECHEC_POSSIBLE.includes(course.statut) && (courseEnEchec === course.id ? (
                  <div className="motifs-echec" role="group" aria-label="Pourquoi la remise échoue-t-elle ?">
                    <p className="attenue" style={{ margin: '12px 0 4px' }}>Pourquoi la remise échoue-t-elle ?</p>
                    {MOTIFS_ECHEC.map((motif) => (
                      <button
                        key={motif}
                        className="contour"
                        disabled={actionEnCours}
                        onClick={() => signalerEchec(course, motif)}
                        style={{ marginTop: 6 }}
                      >
                        {motif}
                      </button>
                    ))}
                    <button
                      className="contour"
                      onClick={() => setCourseEnEchec(null)}
                      style={{ marginTop: 6 }}
                    >
                      Revenir
                    </button>
                  </div>
                ) : (
                  <button
                    className="contour danger"
                    onClick={() => setCourseEnEchec(course.id)}
                    style={{ marginTop: 8 }}
                  >
                    Signaler un échec de remise
                  </button>
                ))}
                <button
                  className="contour"
                  onClick={() => setCourseEnDiscussion(course.id)}
                  style={{ marginTop: 8 }}
                >
                  Contacter le client
                </button>
              </div>
            );
          })
        )}
      </div>

      </div>)}

      {onglet === 'profil' && (
        <div className="apparition">
          <div className="carte">
            <h2 style={{ marginBottom: 14 }}>Confidentialité</h2>
            <div style={{ display: 'flex', gap: 12, alignItems: 'flex-start' }}>
              <span className="jeton-info" aria-hidden="true"><IconeVerrou /></span>
              <p className="attenue" style={{ margin: 0 }}>
                Votre numéro n'est jamais communiqué au client, et le sien ne vous est
                jamais communiqué. Vous échangez uniquement via la messagerie, qui se
                ferme à la fin de la course.
              </p>
            </div>
          </div>

          <div className="carte">
            <h2 style={{ marginBottom: 14 }}>Session</h2>
            <button className="contour" onClick={deconnecter}>Se déconnecter</button>
          </div>
        </div>
      )}
    </div>

    <NavBas actif={onglet} onChange={setOnglet} coursesEnAttente={courseAAgir} />
    </>
  );
}
