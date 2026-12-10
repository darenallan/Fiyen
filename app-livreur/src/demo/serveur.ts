/**
 * Démo de l'app livreur (VITE_DEMO=1) : Salif Traoré, une course assignée.
 *
 * Le livreur peut tout faire jusqu'au bout — passer en service, récupérer,
 * partir, remettre avec signature ou photo — puis une nouvelle course lui est
 * assignée pour que la démonstration continue. La destinataire répond dans la
 * messagerie masquée.
 */
import {
  ErreurDemo,
  attendre,
  ilYA,
  installer,
  jetonDemo,
  maintenant,
  nouvelId,
  surTrace,
} from './simulateur';
import { IDENTIFIANTS_DEMO } from './identifiants';
import type { Course, Livreur, MessageMasque, StatutCourse } from '../api';

const LIVREUR_ID = 'demo-livreur-salif';

const livreur: Livreur = {
  id: LIVREUR_ID,
  compagnie_id: 'demo-compagnie',
  nom: 'Salif Traoré',
  statut: 'offline',
  created_at: ilYA(60 * 24 * 40),
};

function course(depart: string, arrivee: string, statut: StatutCourse, minutes: number): Course {
  return {
    id: nouvelId(),
    destinataire_id: 'demo-dest',
    livreur_id: LIVREUR_ID,
    statut,
    adresse_depart: depart,
    adresse_arrivee: arrivee,
    created_at: ilYA(minutes),
    updated_at: ilYA(Math.max(minutes - 35, 0)),
  };
}

const courses: Course[] = [
  course('Pharmacie Nabi Yar, Gounghin', 'Cité An III, porte 42', 'assignee', 12),
  course('Marché de Rood Woko', 'Ouaga 2000, secteur 15', 'livree', 60 * 3),
  course('Pharmacie du Progrès, avenue Kwame Nkrumah', 'Dassasgho, rue 28.14', 'livree', 60 * 5),
  course('Boulangerie Wend Kuuni, Gounghin', 'Patte d’Oie, villa 7', 'livree', 60 * 26),
  course('Clinique Les Genêts, Koulouba', 'Tanghin, près du barrage', 'annulee', 60 * 29),
  course('Marina Market Zone du Bois', 'Zogona, cour de l’université', 'livree', 60 * 50),
];

/** Courses qui arrivent l'une après l'autre une fois la précédente livrée. */
const SUIVANTES: Array<[string, string]> = [
  ['Marina Market Zone du Bois', 'Koulouba, immeuble Baoghin, 2e étage'],
  ['Boulangerie Wend Kuuni, Gounghin', 'Cissin, en face du maquis Le Baobab'],
  ['Pharmacie du Progrès, avenue Kwame Nkrumah', 'Wemtenga, portail noir'],
];
let rangSuivante = 0;

// ---------------------------------------------------------------- messagerie

const sessions = new Map<string, { id: string; messages: MessageMasque[]; repliques: number }>();
function sessionDe(courseId: string) {
  let s = sessions.get(courseId);
  if (!s) {
    s = { id: nouvelId(), messages: [], repliques: 0 };
    s.messages.push({
      id: nouvelId(),
      expediteur: 'destinataire',
      contenu: 'Bonjour, je suis à la maison toute la matinée. Le portail est bleu.',
      created_at: ilYA(9),
    });
    sessions.set(courseId, s);
  }
  return s;
}
const REPLIQUES = [
  'D’accord, merci ! Écrivez-moi ici quand vous êtes devant.',
  'Je vous vois arriver sur la carte.',
  'Je descends tout de suite.',
];

// ---------------------------------------------------------------- trajet simulé

/** Gounghin → Cité An III, par l'avenue Kwame Nkrumah. */
const TRACE: [number, number][] = [
  [12.3655, -1.5452],
  [12.3671, -1.5381],
  [12.3698, -1.5302],
  [12.3712, -1.5235],
  [12.3721, -1.5171],
  [12.3728, -1.5127],
];
const debut = Date.now();
function position(): [number, number] {
  // Un aller en 4 minutes puis le retour, en boucle.
  const cycle = ((Date.now() - debut) / 240_000) % 2;
  return surTrace(TRACE, cycle <= 1 ? cycle : 2 - cycle);
}

// ---------------------------------------------------------------- routes

const TRANSITIONS: Record<StatutCourse, StatutCourse[]> = {
  en_attente: ['assignee', 'annulee'],
  assignee: ['recuperee', 'annulee', 'en_attente'],
  recuperee: ['en_route', 'annulee', 'echec_livraison'],
  en_route: ['livree', 'echec_livraison'],
  livree: [],
  annulee: [],
  echec_livraison: [],
};

function majStatutLivreur() {
  if (livreur.statut === 'offline') return;
  const occupe = courses.some((c) => ['assignee', 'recuperee', 'en_route'].includes(c.statut));
  livreur.statut = occupe ? 'en_course' : 'dispo';
}

function assignerSuivante() {
  const [depart, arrivee] = SUIVANTES[rangSuivante++ % SUIVANTES.length];
  courses.unshift(course(depart, arrivee, 'assignee', 0));
  majStatutLivreur();
}

installer({
  api: import.meta.env.VITE_API_BASE_URL ?? 'http://localhost:8090',
  ws: import.meta.env.VITE_WS_BASE_URL ?? 'ws://localhost:8090',
  bandeau: 'Démonstration · données fictives',
  position,
  routes: ({ methode, chemin, corps }) => {
    let m: RegExpMatchArray | null;

    if (chemin === '/api/auth/login' && methode === 'POST') {
      if (corps.telephone !== IDENTIFIANTS_DEMO.telephone || corps.mot_de_passe !== IDENTIFIANTS_DEMO.motDePasse) {
        throw new ErreurDemo(
          `Identifiants incorrects (démo : ${IDENTIFIANTS_DEMO.telephone} / ${IDENTIFIANTS_DEMO.motDePasse})`,
          401,
        );
      }
      const token = jetonDemo({ utilisateur_id: 'demo', role: 'livreur', livreur_id: LIVREUR_ID, compagnie_id: 'demo-compagnie' });
      return { token, refresh_token: 'demo-refresh', role: 'livreur' };
    }
    if (chemin === '/api/auth/deconnexion') return undefined;

    if (chemin === '/api/livreurs/me') return livreur;
    if (chemin === '/api/livreurs/me/statut' && methode === 'PATCH') {
      livreur.statut = corps.statut === 'offline' ? 'offline' : 'dispo';
      majStatutLivreur();
      return { statut: livreur.statut };
    }

    if (chemin === '/api/courses/mes-courses') return courses;

    if ((m = chemin.match(/^\/api\/courses\/([^/]+)\/statut$/)) && methode === 'PATCH') {
      const c = courses.find((x) => x.id === m![1]);
      if (!c) throw new ErreurDemo('Course introuvable', 404);
      const cible = corps.statut as StatutCourse;
      if (!TRANSITIONS[c.statut].includes(cible)) {
        throw new ErreurDemo(`Transition invalide : ${c.statut} → ${cible}`, 409);
      }
      c.statut = cible;
      c.updated_at = maintenant();
      majStatutLivreur();
      if (cible === 'livree') setTimeout(assignerSuivante, 12_000);
      return { statut: cible };
    }

    if (/^\/api\/courses\/[^/]+\/preuve$/.test(chemin) && methode === 'POST') return undefined;

    if ((m = chemin.match(/^\/api\/courses\/([^/]+)\/masquage$/))) {
      const c = courses.find((x) => x.id === m![1]);
      if (!c) throw new ErreurDemo('Introuvable', 404);
      const s = sessionDe(c.id);
      return {
        session_id: s.id,
        course_id: c.id,
        expire_at: new Date(Date.now() + 3 * 3_600_000).toISOString(),
        role: 'livreur',
        active: !['livree', 'annulee'].includes(c.statut),
      };
    }
    if ((m = chemin.match(/^\/api\/masquage\/([^/]+)\/messages$/))) {
      const s = [...sessions.values()].find((x) => x.id === m![1]);
      return s?.messages ?? [];
    }

    throw new ErreurDemo(`Fonction absente de la démo : ${methode} ${chemin}`, 404);
  },
  sockets: (prise) => {
    const m = prise.url.pathname.match(/^\/ws\/masquage\/([^/]+)$/);
    if (!m) return; // /ws/livreur/position : positions acceptées, sans réponse
    const s = [...sessions.values()].find((x) => x.id === m[1]);
    if (!s) return prise.fermer();
    prise.surMessage(async (d) => {
      const msg = d as { type?: string; contenu?: string };
      if (msg.type !== 'message' || !msg.contenu) return;
      const envoye: MessageMasque = { id: nouvelId(), expediteur: 'livreur', contenu: msg.contenu, created_at: maintenant() };
      s.messages.push(envoye);
      prise.envoyer({ type: 'message', ...envoye });
      if (s.repliques >= REPLIQUES.length) return;
      await attendre(2500);
      const rep: MessageMasque = {
        id: nouvelId(),
        expediteur: 'destinataire',
        contenu: REPLIQUES[s.repliques++],
        created_at: maintenant(),
      };
      s.messages.push(rep);
      prise.envoyer({ type: 'message', ...rep });
    });
  },
});
