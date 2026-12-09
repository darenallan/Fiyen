// Vérifie le suivi en direct par lien (`/suivi/:jeton`) dans un vrai navigateur.
//
//   node backend/scripts/test-suivi-public-ui.mjs
//
// Ce que les tests Go ne prouvent pas : que la page s'ouvre **sans compte**
// (pas de renvoi vers la connexion), que la position déposée par le livreur
// arrive sur la carte, que rien d'identifiant n'apparaît à l'écran, et que la
// page se referme d'elle-même à la livraison.
//
// Exige l'API sur :8090, app-client sur :5176 et app-partenaire sur :5177.

import { spawn } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

const API = process.env.API_URL || 'http://localhost:8090';
const CLIENT = process.env.URL_CLIENT || 'http://localhost:5176';
const PARTENAIRE = process.env.URL_PARTENAIRE || 'http://localhost:5177';
const PORT_CDP = 9341;

let reussis = 0;
let echoues = 0;
const verifier = (l, c, d = '') => {
  if (c) {
    reussis++;
    console.log(`  ok    ${l}`);
  } else {
    echoues++;
    console.log(`  ECHEC ${l}${d ? `\n          → ${d}` : ''}`);
  }
};
const titre = (t) => console.log(`\n${t}`);
const pause = (ms) => new Promise((r) => setTimeout(r, ms));
const tel = () => `+2267${Math.floor(1000000 + Math.random() * 8999999)}`;
const uniq = () => Math.random().toString(36).slice(2, 8);

async function appel(methode, chemin, { jeton, corps } = {}) {
  const entetes = { 'Content-Type': 'application/json' };
  if (jeton) entetes.Authorization = `Bearer ${jeton}`;
  const rep = await fetch(`${API}${chemin}`, {
    method: methode,
    headers: entetes,
    body: corps ? JSON.stringify(corps) : undefined,
  });
  let json = null;
  try {
    json = await rep.json();
  } catch {
    /* 204 */
  }
  return { statut: rep.status, json };
}

// --- Décor : compagnie, livreur nommé, partenaire, commande assignée -------

const suffixe = uniq();
const NOM_LIVREUR = `Salif Témoin ${suffixe}`;
const NOM_DESTINATAIRE = `Awa Témoin ${suffixe}`;
const RETRAIT = `Boutique Témoin ${suffixe}`;

const insc = await appel('POST', '/api/auth/register-compagnie', {
  corps: { nom_compagnie: `Suivi UI ${suffixe}`, telephone: tel(), mot_de_passe: 'motdepasse123' },
});
if (insc.statut !== 201) throw new Error(`compagnie: ${insc.statut}`);
const jetonCompagnie = insc.json.token;

const telLivreur = tel();
const liv = await appel('POST', '/api/livreurs/', {
  jeton: jetonCompagnie,
  corps: { nom: NOM_LIVREUR, telephone: telLivreur, mot_de_passe: 'motdepasse123' },
});
if (liv.statut !== 201) throw new Error(`livreur: ${liv.statut}`);
const cnxLivreur = await appel('POST', '/api/auth/login', {
  corps: { telephone: telLivreur, mot_de_passe: 'motdepasse123' },
});
const jetonLivreur = cnxLivreur.json.token;
await appel('PATCH', '/api/livreurs/me/statut', { jeton: jetonLivreur, corps: { statut: 'dispo' } });

const telPartenaire = tel();
const part = await appel('POST', '/api/partenaires/', {
  jeton: jetonCompagnie,
  corps: { nom: `Boutique ${suffixe}`, telephone: telPartenaire, mot_de_passe: 'motdepasse123' },
});
if (part.statut !== 201) throw new Error(`partenaire: ${part.statut}`);
const cnxPartenaire = await appel('POST', '/api/auth/login', {
  corps: { telephone: telPartenaire, mot_de_passe: 'motdepasse123' },
});
const jetonPartenaire = cnxPartenaire.json.token;

const cmd = await appel('POST', '/api/commandes/', {
  jeton: jetonPartenaire,
  corps: {
    destinataire_nom: NOM_DESTINATAIRE,
    destinataire_telephone: tel(),
    adresse_depart: RETRAIT,
    adresse_arrivee: 'Zone du Bois, rue 15.42',
    latitude_arrivee: 12.38,
    longitude_arrivee: -1.5,
  },
});
if (cmd.statut !== 201) throw new Error(`commande: ${cmd.statut} ${JSON.stringify(cmd.json)}`);
const courseID = cmd.json.id;

const assign = await appel('PATCH', `/api/courses/${courseID}/assigner`, {
  jeton: jetonCompagnie,
  corps: { livreur_id: liv.json.id },
});
if (assign.statut !== 200) throw new Error(`assignation: ${assign.statut}`);

const lien = await appel('POST', `/api/commandes/${courseID}/lien-partage`, { jeton: jetonPartenaire });
if (lien.statut !== 200) throw new Error(`lien: ${lien.statut}`);
// L'URL vient de URL_SUIVI côté API ; on la ramène sur l'app-client testée.
const urlSuivi = CLIENT + new URL(lien.json.url_suivi).pathname;
console.log(`Commande ${cmd.json.numero}, suivi : ${urlSuivi}`);

// --- Navigateur --------------------------------------------------------

const CHROME = process.env.CHROME_PATH || 'C:/Program Files/Google/Chrome/Application/chrome.exe';
const PROFIL = path.join(os.tmpdir(), `fiyen-suivi-ui-${Date.now()}`);
const chrome = spawn(CHROME, [
  '--headless=new',
  `--remote-debugging-port=${PORT_CDP}`,
  `--user-data-dir=${PROFIL}`,
  '--no-first-run',
  '--disable-gpu',
  'about:blank',
]);
// PID conservé pour un arrêt ciblé, jamais par nom d'image.
console.log(`  (chrome pid ${chrome.pid})`);

let sortiPropre = false;
async function terminer(code) {
  if (!sortiPropre) {
    sortiPropre = true;
    try {
      chrome.kill();
    } catch {
      /* déjà mort */
    }
    await pause(1200);
    try {
      fs.rmSync(PROFIL, { recursive: true, force: true, maxRetries: 5, retryDelay: 400 });
    } catch {
      /* profil résiduel */
    }
  }
  process.exit(code);
}
process.on('SIGINT', () => void terminer(130));

async function attendreCDP() {
  for (let i = 0; i < 60; i++) {
    try {
      const rep = await fetch(`http://localhost:${PORT_CDP}/json/version`);
      if (rep.ok) return (await rep.json()).webSocketDebuggerUrl;
    } catch {
      /* pas encore prêt */
    }
    await pause(250);
  }
  throw new Error(`Chrome injoignable sur le port ${PORT_CDP}`);
}

function ouvrirCDP(url) {
  const ws = new WebSocket(url);
  const attentes = new Map();
  let id = 1;
  ws.onmessage = (ev) => {
    const msg = JSON.parse(ev.data);
    if (msg.id && attentes.has(msg.id)) {
      attentes.get(msg.id)(msg);
      attentes.delete(msg.id);
    }
  };
  const pret = new Promise((resoudre, rejeter) => {
    ws.onopen = resoudre;
    ws.onerror = rejeter;
  });
  return {
    pret,
    envoyer(method, params = {}, sessionId) {
      const n = id++;
      ws.send(JSON.stringify({ id: n, method, params, sessionId }));
      return new Promise((r) => attentes.set(n, r));
    },
  };
}

const navigateur = ouvrirCDP(await attendreCDP());
await navigateur.pret;

async function ouvrirOnglet() {
  const cible = await navigateur.envoyer('Target.createTarget', { url: 'about:blank' });
  const session = await navigateur.envoyer('Target.attachToTarget', {
    targetId: cible.result.targetId,
    flatten: true,
  });
  const sid = session.result.sessionId;
  await navigateur.envoyer('Page.enable', {}, sid);
  await navigateur.envoyer('Runtime.enable', {}, sid);
  const evaluer = async (expression) => {
    const rep = await navigateur.envoyer(
      'Runtime.evaluate',
      { expression, awaitPromise: true, returnByValue: true },
      sid
    );
    const details = rep.result?.exceptionDetails;
    if (details) throw new Error(details.exception?.description ?? 'erreur JS');
    return rep.result?.result?.value;
  };
  return {
    evaluer,
    async aller(url) {
      await navigateur.envoyer('Page.navigate', { url }, sid);
      await pause(2500);
    },
  };
}

/** Attend qu'une expression devienne vraie, sans deviner un délai fixe. */
async function attendre(onglet, expression, delaiMs) {
  const fin = Date.now() + delaiMs;
  while (Date.now() < fin) {
    if (await onglet.evaluer(expression)) return true;
    await pause(400);
  }
  return false;
}

const texte = (onglet) => onglet.evaluer('document.body.innerText');

try {
  // ===================== Page publique =====================
  titre('Page de suivi, sans compte');
  const page = await ouvrirOnglet();
  await page.aller(urlSuivi);

  const h1 = await page.evaluer(`document.querySelector('h1')?.textContent ?? ''`);
  verifier('la page s’ouvre sur le statut de la course', h1 === 'Un livreur arrive', `h1 = ${h1}`);
  verifier(
    'aucun formulaire de connexion (le lien suffit)',
    !(await page.evaluer(`!!document.querySelector('input[type=password]')`))
  );
  const t1 = await texte(page);
  verifier('le numéro de commande est affiché', t1.includes(cmd.json.numero));
  verifier('le nom de la compagnie est affiché', t1.includes(`Suivi UI ${suffixe}`));
  verifier('l’adresse de livraison est affichée', t1.includes('Zone du Bois'));
  verifier('l’heure de l’assignation est donnée par le journal', /\d{2}:\d{2}/.test(t1));
  verifier('la carte est présente', await attendre(page, `!!document.querySelector('.carte-suivi .leaflet-tile')`, 8000));
  verifier('le point de livraison est épinglé', await page.evaluer(`!!document.querySelector('.point-arrivee')`));

  // Dépôt réel d'une position par le livreur, socket ouverte.
  await pause(1500);
  const depot = await appel('POST', '/api/livreurs/me/positions', {
    jeton: jetonLivreur,
    corps: { positions: [{ latitude: 12.371, longitude: -1.52 }] },
  });
  verifier('le livreur dépose une position', depot.statut === 200 || depot.statut === 204, `statut ${depot.statut}`);
  verifier(
    'la position du livreur arrive sur la carte',
    await attendre(page, `!!document.querySelector('.halo-livreur')`, 8000)
  );
  verifier(
    'le badge passe « En direct »',
    await attendre(page, `document.body.innerText.includes('En direct')`, 4000)
  );

  const t2 = await texte(page);
  const html = await page.evaluer('document.documentElement.outerHTML');
  verifier('le nom du livreur n’apparaît nulle part', !t2.includes(NOM_LIVREUR) && !html.includes(NOM_LIVREUR));
  verifier('l’identifiant du livreur n’apparaît nulle part', !html.includes(liv.json.id));
  verifier('le nom du destinataire n’apparaît pas (le lien se transfère)', !t2.includes(NOM_DESTINATAIRE));
  verifier('l’adresse de retrait n’apparaît pas', !t2.includes(RETRAIT));

  // ===================== Bouton côté partenaire =====================
  titre('Envoi du lien depuis l’espace partenaire');
  const partenaire = await ouvrirOnglet();
  await partenaire.aller(PARTENAIRE);
  await partenaire.evaluer(
    `localStorage.setItem("fiyen_partenaire_token", ${JSON.stringify(jetonPartenaire)});` +
      `localStorage.setItem("fiyen_partenaire_refresh", ${JSON.stringify(cnxPartenaire.json.refresh_token ?? '')});`
  );
  await partenaire.aller(PARTENAIRE);
  const ouverte = await partenaire.evaluer(`
    (() => {
      const b = [...document.querySelectorAll('button.ligne-commande')]
        .find((e) => e.textContent.includes(${JSON.stringify(cmd.json.numero)}));
      if (!b) return 'commande introuvable';
      b.click();
      return 'ok';
    })()
  `);
  verifier('la commande s’ouvre', ouverte === 'ok', ouverte);
  await pause(1500);
  await partenaire.evaluer(`window.__ouvertures = []; window.open = (u) => { window.__ouvertures.push(u); return null; };`);
  const clic = await partenaire.evaluer(`
    (() => {
      const b = [...document.querySelectorAll('button')]
        .find((e) => e.textContent.trim() === 'Envoyer le suivi au destinataire');
      if (!b) return 'bouton absent';
      b.click();
      return 'ok';
    })()
  `);
  verifier('le bouton « Envoyer le suivi au destinataire » est présent', clic === 'ok', clic);
  await pause(1500);
  const ouverture = await partenaire.evaluer(`window.__ouvertures.at(-1) ?? null`);
  if (typeof ouverture === 'string') {
    const u = new URL(ouverture);
    const message = u.searchParams.get('text') ?? '';
    verifier('il ouvre wa.me sans numéro', u.hostname === 'wa.me' && u.pathname === '/', ouverture);
    verifier(
      'le message porte le même lien de suivi',
      message.includes(new URL(lien.json.url_suivi).pathname),
      message
    );
  } else {
    verifier('il ouvre wa.me', false, String(ouverture));
  }

  // ===================== Fin de course =====================
  titre('Fin de course');
  for (const statut of ['recuperee', 'en_route', 'livree']) {
    const r = await appel('PATCH', `/api/courses/${courseID}/statut`, { jeton: jetonLivreur, corps: { statut } });
    if (r.statut !== 200) throw new Error(`statut ${statut}: ${r.statut}`);
  }
  // Fermeture par le serveur (contrôle toutes les 10 s) ou rafraîchissement à
  // 20 s : l'un des deux doit l'emporter avant 30 s.
  verifier(
    'la page passe d’elle-même à « Colis livré »',
    await attendre(page, `document.querySelector('h1')?.textContent === 'Colis livré'`, 30000),
    await page.evaluer(`document.querySelector('h1')?.textContent`)
  );
  verifier('la carte disparaît une fois la course livrée', !(await page.evaluer(`!!document.querySelector('.carte-suivi')`)));

  // ===================== Lien invalide =====================
  titre('Lien invalide');
  await page.aller(`${CLIENT}/suivi/ceJetonNExistePasDuTout0000`);
  verifier(
    'un jeton inconnu affiche « Lien expiré ou invalide »',
    await attendre(page, `document.body.innerText.includes('Lien expiré ou invalide')`, 5000)
  );

  console.log('');
  console.log(`${reussis} réussis, ${echoues} échoués`);
  await terminer(echoues === 0 ? 0 : 1);
} catch (e) {
  console.error(e);
  await terminer(1);
}
