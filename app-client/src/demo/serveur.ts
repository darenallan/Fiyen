/**
 * Démo de l'app destinataire (VITE_DEMO=1) : Awa Ouédraogo attend un colis.
 *
 * La course avance seule (assignée → récupérée → en route → livrée) et le
 * livreur se déplace sur la carte. Une fois livrée, une nouvelle course
 * reprend, pour qu'une démo laissée ouverte reste vivante. Le livreur répond
 * dans la messagerie masquée.
 *
 * Comme le vrai serveur, la position diffusée ne porte **aucun** identifiant
 * de livreur : le destinataire voit où en est le colis, jamais qui le porte.
 */
import { ErreurDemo, attendre, ilYA, installer, jetonDemo, maintenant, nouvelId, surTrace } from './simulateur';
import { IDENTIFIANTS_DEMO } from './identifiants';
import type { Course, MessageMasque, StatutCourse } from '../api';

function course(depart: string, arrivee: string, statut: StatutCourse, minutes: number): Course {
  return {
    id: nouvelId(),
    destinataire_id: 'demo-awa',
    livreur_id: statut === 'en_attente' ? null : 'masque',
    statut,
    adresse_depart: depart,
    adresse_arrivee: arrivee,
    created_at: ilYA(minutes),
    updated_at: ilYA(Math.max(minutes - 30, 0)),
  };
}

const historique: Course[] = [
  course('Pharmacie du Progrès, avenue Kwame Nkrumah', 'Cité An III, porte 42', 'livree', 60 * 24 * 2),
  course('Marché de Rood Woko', 'Cité An III, porte 42', 'livree', 60 * 24 * 6),
  course('Boulangerie Wend Kuuni, Gounghin', 'Cité An III, porte 42', 'annulee', 60 * 24 * 9),
  course('Clinique Les Genêts, Koulouba', 'Cité An III, porte 42', 'livree', 60 * 24 * 15),
];

/** Gounghin → Cité An III. */
const TRACE: [number, number][] = [
  [12.3655, -1.5452],
  [12.3671, -1.5381],
  [12.3698, -1.5302],
  [12.3712, -1.5235],
  [12.3721, -1.5171],
  [12.3728, -1.5127],
];

/** Chronologie de la course active, en secondes depuis son début. */
const ETAPES: Array<[number, StatutCourse]> = [
  [0, 'assignee'],
  [25, 'recuperee'],
  [45, 'en_route'],
  [225, 'livree'],
];
const DUREE_TRAJET = ETAPES[3][0] - ETAPES[2][0];

let active: Course;
let debutActive = 0;
function nouvelleCourse() {
  active = course('Pharmacie Nabi Yar, Gounghin', 'Cité An III, porte 42', 'assignee', 0);
  debutActive = Date.now();
}
nouvelleCourse();

function avancer() {
  const s = (Date.now() - debutActive) / 1000;
  const statut = [...ETAPES].reverse().find(([t]) => s >= t)![1];
  if (statut !== active.statut) {
    active.statut = statut;
    active.updated_at = maintenant();
  }
  // Livrée depuis 40 s : la course passe dans l'historique, une autre commence.
  if (statut === 'livree' && s > ETAPES[3][0] + 40) {
    historique.unshift(active);
    nouvelleCourse();
  }
}

function positionLivreur(): [number, number] {
  const s = (Date.now() - debutActive) / 1000;
  if (active.statut === 'assignee' || active.statut === 'recuperee') return TRACE[0];
  return surTrace(TRACE, (s - ETAPES[2][0]) / DUREE_TRAJET);
}

// ---------------------------------------------------------------- messagerie

const sessions = new Map<string, { id: string; messages: MessageMasque[]; repliques: number }>();
function sessionDe(courseId: string) {
  let s = sessions.get(courseId);
  if (!s) {
    s = { id: nouvelId(), messages: [], repliques: 0 };
    if (courseId === active.id) {
      s.messages.push({
        id: nouvelId(),
        expediteur: 'livreur',
        contenu: 'Bonjour, je récupère votre colis à la pharmacie et j’arrive.',
        created_at: ilYA(1),
      });
    }
    sessions.set(courseId, s);
  }
  return s;
}
const REPLIQUES = [
  'Bien reçu, merci. Je vous écris dès que je suis devant le portail.',
  'Je suis sur l’avenue Kwame Nkrumah, encore quelques minutes.',
  'Parfait, à tout de suite.',
];

// ---------------------------------------------------------------- serveur

installer({
  api: import.meta.env.VITE_API_BASE_URL ?? 'http://localhost:8090',
  ws: import.meta.env.VITE_WS_BASE_URL ?? 'ws://localhost:8090',
  bandeau: 'Démonstration · données fictives',
  routes: ({ methode, chemin, corps }) => {
    let m: RegExpMatchArray | null;
    avancer();

    const jeton = () => jetonDemo({ utilisateur_id: 'demo', role: 'destinataire', destinataire_id: 'demo-awa' });
    if (chemin === '/api/auth/login' && methode === 'POST') {
      if (corps.telephone !== IDENTIFIANTS_DEMO.telephone || corps.mot_de_passe !== IDENTIFIANTS_DEMO.motDePasse) {
        throw new ErreurDemo(
          `Identifiants incorrects (démo : ${IDENTIFIANTS_DEMO.telephone} / ${IDENTIFIANTS_DEMO.motDePasse})`,
          401,
        );
      }
      return { token: jeton(), refresh_token: 'demo-refresh', role: 'destinataire' };
    }
    if (chemin === '/api/auth/register-destinataire' && methode === 'POST') {
      return { token: jeton(), refresh_token: 'demo-refresh', destinataire_id: 'demo-awa' };
    }
    if (chemin === '/api/auth/deconnexion') return undefined;

    if (chemin === '/api/courses/mes-courses') return [active, ...historique];

    if ((m = chemin.match(/^\/api\/courses\/([^/]+)\/masquage$/))) {
      const c = [active, ...historique].find((x) => x.id === m![1]);
      if (!c || c.statut === 'en_attente') throw new ErreurDemo('Introuvable', 404);
      const s = sessionDe(c.id);
      return {
        session_id: s.id,
        course_id: c.id,
        expire_at: new Date(Date.now() + 3 * 3_600_000).toISOString(),
        role: 'destinataire',
        active: !['livree', 'annulee'].includes(c.statut),
      };
    }
    if ((m = chemin.match(/^\/api\/masquage\/([^/]+)\/messages$/))) {
      return [...sessions.values()].find((x) => x.id === m![1])?.messages ?? [];
    }

    throw new ErreurDemo(`Fonction absente de la démo : ${methode} ${chemin}`, 404);
  },
  sockets: (prise) => {
    const chemin = prise.url.pathname;

    if (/^\/ws\/courses\/[^/]+\/position$/.test(chemin)) {
      const emettre = () => {
        avancer();
        const [latitude, longitude] = positionLivreur();
        prise.envoyer({ latitude, longitude, horodatage: maintenant() });
      };
      emettre();
      const t = window.setInterval(emettre, 3000);
      prise.surFermeture(() => clearInterval(t));
      return;
    }

    const m = chemin.match(/^\/ws\/masquage\/([^/]+)$/);
    const s = m && [...sessions.values()].find((x) => x.id === m[1]);
    if (!s) return prise.fermer();
    prise.surMessage(async (d) => {
      const msg = d as { type?: string; contenu?: string };
      if (msg.type !== 'message' || !msg.contenu) return;
      const envoye: MessageMasque = { id: nouvelId(), expediteur: 'destinataire', contenu: msg.contenu, created_at: maintenant() };
      s.messages.push(envoye);
      prise.envoyer({ type: 'message', ...envoye });
      if (s.repliques >= REPLIQUES.length) return;
      await attendre(2500);
      const rep: MessageMasque = { id: nouvelId(), expediteur: 'livreur', contenu: REPLIQUES[s.repliques++], created_at: maintenant() };
      s.messages.push(rep);
      prise.envoyer({ type: 'message', ...rep });
    });
  },
});
