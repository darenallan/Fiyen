import { useEffect, useState, type FormEvent } from 'react';
import { api, ApiError } from '../api/client';
import type { Course, Livreur } from '../api/types';
import { PanneauRecu } from '../components/PanneauRecu';
import { DialogueMotif } from '../components/DialogueMotif';

/** Motifs proposés en un clic ; le texte reste libre. */
const MOTIFS_ANNULATION = [
  'Demande du client',
  'Destinataire injoignable',
  'Colis non prêt au retrait',
  'Doublon',
];
const MOTIFS_ECHEC = [
  'Destinataire absent',
  'Adresse introuvable',
  'Colis refusé',
  'Destinataire injoignable',
];

/** Statuts où l'on peut encore changer de livreur : le colis n'est pas parti. */
const ASSIGNABLES = ['en_attente', 'assignee'];

const LIBELLES_STATUT: Record<string, string> = {
  en_attente: 'En attente',
  assignee: 'Assignée',
  recuperee: 'Récupérée',
  en_route: 'En route',
  livree: 'Livrée',
  annulee: 'Annulée',
  echec_livraison: 'Échec de livraison',
};

export function Courses() {
  const [courses, setCourses] = useState<Course[]>([]);
  const [livreursDispo, setLivreursDispo] = useState<Livreur[]>([]);
  const [chargement, setChargement] = useState(true);
  const [erreur, setErreur] = useState<string | null>(null);
  const [filtre, setFiltre] = useState<string>('');
  const [recherche, setRecherche] = useState('');

  const [telephoneDestinataire, setTelephoneDestinataire] = useState('');
  const [adresseDepart, setAdresseDepart] = useState('');
  const [adresseArrivee, setAdresseArrivee] = useState('');
  const [creationEnCours, setCreationEnCours] = useState(false);
  const [erreurCreation, setErreurCreation] = useState<string | null>(null);

  const [assignationsEnCours, setAssignationsEnCours] = useState<Record<string, string>>({});
  // Course dont le reçu est ouvert. Une seule à la fois : le document
  // s'imprime, et deux reçus superposés sortiraient tous les deux.
  const [recuOuvert, setRecuOuvert] = useState<string | null>(null);
  const [dialogue, setDialogue] = useState<{ action: 'annuler' | 'echec'; course: Course } | null>(null);

  async function chargerCourses() {
    setChargement(true);
    try {
      const path = filtre ? `/api/courses/?statut=${filtre}` : '/api/courses/';
      const data = await api.get<Course[]>(path);
      setCourses(data ?? []);
      setErreur(null);
    } catch (err) {
      setErreur(err instanceof ApiError ? err.message : 'Serveur injoignable. Vérifiez la connexion internet, puis rechargez la page.');
    } finally {
      setChargement(false);
    }
  }

  async function chargerLivreursDispo() {
    try {
      const data = await api.get<Livreur[]>('/api/livreurs/');
      setLivreursDispo((data ?? []).filter((l) => l.statut === 'dispo'));
    } catch {
      // non bloquant pour l'affichage des courses
    }
  }

  useEffect(() => {
    chargerCourses();
    chargerLivreursDispo();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [filtre]);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setErreurCreation(null);
    setCreationEnCours(true);
    try {
      const destinataire = await api.get<{ id: string; nom: string }>(
        `/api/destinataires/recherche?telephone=${encodeURIComponent(telephoneDestinataire)}`,
      );
      await api.post('/api/courses/', {
        destinataire_id: destinataire.id,
        adresse_depart: adresseDepart,
        adresse_arrivee: adresseArrivee,
      });
      setTelephoneDestinataire('');
      setAdresseDepart('');
      setAdresseArrivee('');
      await chargerCourses();
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) {
        setErreurCreation("Aucun destinataire trouvé pour ce numéro — il doit d'abord créer son compte.");
      } else {
        setErreurCreation(err instanceof ApiError ? err.message : 'Création impossible');
      }
    } finally {
      setCreationEnCours(false);
    }
  }

  async function rafraichirTout() {
    await chargerCourses();
    await chargerLivreursDispo();
  }

  async function assigner(courseId: string) {
    const livreurId = assignationsEnCours[courseId];
    if (!livreurId) return;
    try {
      // Sur une course déjà assignée, le serveur réassigne en une seule
      // opération : l'ancien livreur redevient disponible et est prévenu.
      await api.patch(`/api/courses/${courseId}/assigner`, { livreur_id: livreurId });
      setAssignationsEnCours((prev) => ({ ...prev, [courseId]: '' }));
      await rafraichirTout();
    } catch (err) {
      setErreur(err instanceof ApiError ? err.message : 'Assignation impossible');
    }
  }

  async function retirerLivreur(courseId: string) {
    // Pas de motif exigé : le retrait remet la course dans la file, il ne la
    // clôt pas. Une confirmation suffit — le livreur est prévenu aussitôt.
    if (!window.confirm('Retirer le livreur ? La course revient en attente et il en est prévenu.')) return;
    try {
      await api.post(`/api/courses/${courseId}/retirer-livreur`);
      await rafraichirTout();
    } catch (err) {
      setErreur(err instanceof ApiError ? err.message : 'Retrait impossible');
    }
  }

  async function cloturer(action: 'annuler' | 'echec', courseId: string, motif: string) {
    // L'erreur remonte au dialogue, qui l'affiche sans se fermer.
    await api.post(`/api/courses/${courseId}/${action}`, { motif });
    await rafraichirTout();
  }

  // Filtrage en mémoire : la liste est déjà chargée, inutile de resolliciter l'API
  // à chaque frappe sur un réseau lent.
  const terme = recherche.trim().toLowerCase();
  const coursesFiltrees = terme
    ? courses.filter(
        (c) =>
          c.adresse_depart.toLowerCase().includes(terme) ||
          c.adresse_arrivee.toLowerCase().includes(terme),
      )
    : courses;

  return (
    <div className="apparition">
      <h1>Courses</h1>

      <div className="carte" style={{ marginBottom: 24 }}>
        <h2>Créer une course</h2>
        <form onSubmit={onSubmit} style={{ display: 'flex', gap: 12, alignItems: 'flex-end', flexWrap: 'wrap' }}>
          <label>
            Téléphone du destinataire
            <input
              type="tel"
              value={telephoneDestinataire}
              onChange={(e) => setTelephoneDestinataire(e.target.value)}
              placeholder="+22670000000"
              required
              style={{ display: 'block', marginTop: 4 }}
            />
          </label>
          <label>
            Adresse de départ
            <input
              value={adresseDepart}
              onChange={(e) => setAdresseDepart(e.target.value)}
              required
              style={{ display: 'block', marginTop: 4 }}
            />
          </label>
          <label>
            Adresse d'arrivée
            <input
              value={adresseArrivee}
              onChange={(e) => setAdresseArrivee(e.target.value)}
              required
              style={{ display: 'block', marginTop: 4 }}
            />
          </label>
          <button type="submit" disabled={creationEnCours}>
            {creationEnCours ? 'Création…' : 'Créer'}
          </button>
        </form>
        {erreurCreation && <p className="erreur">{erreurCreation}</p>}
      </div>

      <div className="carte">
        <h2 style={{ marginBottom: 14 }}>Liste des courses</h2>
        <div className="barre-outils">
          <span className="champ-recherche">
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" />
            </svg>
            <input
              value={recherche}
              onChange={(e) => setRecherche(e.target.value)}
              placeholder="Rechercher une adresse…"
              aria-label="Rechercher une course par adresse"
            />
          </span>
          <select value={filtre} onChange={(e) => setFiltre(e.target.value)} aria-label="Filtrer par statut">
            <option value="">Tous les statuts</option>
            {Object.entries(LIBELLES_STATUT).map(([cle, libelle]) => (
              <option key={cle} value={cle}>
                {libelle}
              </option>
            ))}
          </select>
        </div>

        {erreur && <p className="erreur">{erreur}</p>}
        {chargement ? (
          <p className="muted-inline">Chargement…</p>
        ) : coursesFiltrees.length === 0 ? (
          <p className="muted-inline">
            {recherche ? 'Aucune course ne correspond à cette recherche.' : 'Aucune course pour l’instant. Créez-en une ci-dessus pour une commande reçue au téléphone ; celles de vos partenaires arrivent dans « Entrantes ».'}
          </p>
        ) : (
          <table>
            <thead>
              <tr>
                <th>Trajet</th>
                <th>Statut</th>
                <th>Créée le</th>
                <th>Actions</th>
                <th>Reçu</th>
              </tr>
            </thead>
            <tbody>
              {coursesFiltrees.map((c) => (
                <tr key={c.id}>
                  <td>
                    {c.adresse_depart} → {c.adresse_arrivee}
                  </td>
                  <td>
                    <span className={`badge ${c.statut}`}>{LIBELLES_STATUT[c.statut]}</span>
                  </td>
                  <td>{new Date(c.created_at).toLocaleString('fr-FR')}</td>
                  <td>
                    <div className="actions-course">
                    {ASSIGNABLES.includes(c.statut) && (
                      <div style={{ display: 'flex', gap: 6 }}>
                        <select
                          value={assignationsEnCours[c.id] ?? ''}
                          onChange={(e) =>
                            setAssignationsEnCours((prev) => ({ ...prev, [c.id]: e.target.value }))
                          }
                        >
                          <option value="">
                            {c.statut === 'assignee' ? 'Changer de livreur…' : 'Choisir un livreur…'}
                          </option>
                          {livreursDispo.map((l) => (
                            <option key={l.id} value={l.id}>
                              {l.nom}
                            </option>
                          ))}
                        </select>
                        <button
                          className="secondaire"
                          disabled={!assignationsEnCours[c.id]}
                          onClick={() => assigner(c.id)}
                        >
                          {c.statut === 'assignee' ? 'Réassigner' : 'Assigner'}
                        </button>
                      </div>
                    )}
                    {c.statut === 'assignee' && (
                      <button className="lien" onClick={() => retirerLivreur(c.id)}>
                        Retirer le livreur
                      </button>
                    )}
                    {['en_attente', 'assignee', 'recuperee'].includes(c.statut) && (
                      <button className="lien" onClick={() => setDialogue({ action: 'annuler', course: c })}>
                        Annuler
                      </button>
                    )}
                    {['recuperee', 'en_route'].includes(c.statut) && (
                      <button className="lien" onClick={() => setDialogue({ action: 'echec', course: c })}>
                        Déclarer un échec
                      </button>
                    )}
                    {c.motif_cloture && <span className="motif-cloture">Motif : {c.motif_cloture}</span>}
                    {c.statut === 'livree' && '—'}
                    </div>
                  </td>
                  <td>
                    {/* Disponible à tout statut : avant la livraison le
                        document fait office de bon de course, après il fait
                        office de reçu. */}
                    <button className="secondaire" onClick={() => setRecuOuvert(c.id)}>
                      Voir
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>

      {recuOuvert && (
        <PanneauRecu courseId={recuOuvert} onFermer={() => setRecuOuvert(null)} />
      )}

      {dialogue && (
        <DialogueMotif
          titre={dialogue.action === 'annuler' ? 'Annuler la course' : 'Déclarer un échec de livraison'}
          explication={
            dialogue.action === 'annuler'
              ? 'La course est close. Si un livreur la portait, il redevient disponible et en est prévenu.'
              : 'La remise n’a pas eu lieu. Le colis reste à organiser avec le client : retour ou nouvelle course.'
          }
          motifsCourants={dialogue.action === 'annuler' ? MOTIFS_ANNULATION : MOTIFS_ECHEC}
          libelleConfirmer={dialogue.action === 'annuler' ? 'Annuler la course' : 'Déclarer l’échec'}
          onConfirmer={(motif) => cloturer(dialogue.action, dialogue.course.id, motif)}
          onFermer={() => setDialogue(null)}
        />
      )}
    </div>
  );
}
