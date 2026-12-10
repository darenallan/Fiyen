// Génère toutes les icônes Toolé à partir du logo officiel.
//
//   node marque/generer-icones.mjs
//
// Source : marque/logo-toole.jpeg (1600 × 1600, fourni par le client) — un
// disque bleu dégradé sur fond blanc. Chaque icône est une page HTML rendue par
// Chrome sans interface : le disque est découpé (clip-path) pour se débarrasser
// du blanc, puis posé sur le même dégradé que le logo quand le format exige un
// carré plein. Les PNG vont dans marque/sortie/ ; on les recopie ensuite dans
// app-livreur-mobile/assets/ et dans le public/ des apps web.

import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const ici = path.dirname(fileURLToPath(import.meta.url));
const sortie = path.join(ici, 'sortie');
const logo = pathToFileURL(path.join(ici, 'logo-toole.jpeg')).href;
const chrome = process.env.CHROME_PATH || 'C:/Program Files/Google/Chrome/Application/chrome.exe';

// Relevés dans le logo : coin haut-gauche du disque et coin bas-droit.
const DEGRADE = 'linear-gradient(135deg, #15017e 0%, #1d00b0 45%, #2b00fd 100%)';
// Le disque a un rayon de 722 px pour 1600 : 45,1 %. On découpe un peu en
// dedans pour ne pas garder le liseré blanc anticrénelé du JPEG.
const RAYON = 0.448;

// fond : 'degrade' (carré plein) | 'transparent' | 'blanc'
// disque : diamètre du disque en part du côté (1 = il touche les bords) ; 0 = aucun
// brut : le logo tel quel, sans découpe (écran de démarrage, fond blanc)
function page({ taille, fond, disque = 1, brut = false }) {
  const largeurImage = brut ? taille * disque : (taille * disque) / (2 * RAYON);
  const decoupe = brut ? 'none' : `circle(${RAYON * 100}% at 50% 50%)`;
  const arriere = fond === 'degrade' ? DEGRADE : fond === 'blanc' ? '#ffffff' : 'transparent';
  const image = disque > 0
    ? `<img src="${logo}" style="position:absolute;left:50%;top:50%;width:${largeurImage}px;height:${largeurImage}px;transform:translate(-50%,-50%);clip-path:${decoupe};">`
    : '';
  return `<!doctype html><html><head><meta charset="utf-8"><style>
html, body { margin: 0; width: ${taille}px; height: ${taille}px; overflow: hidden; background: ${arriere}; }
/* Sous ~500 px, Chrome sans interface met en page plus large que la fenêtre :
   centrer sur le corps, pas sur la vue, sinon le disque sort du cadre. */
body { position: relative; }
</style></head><body>${image}</body></html>`;
}

const ICONES = {
  // Expo / iOS / Android ancien : carré plein, le disque touche les bords et les
  // coins prennent le dégradé du logo — sans quoi iOS remplirait de noir.
  'icon.png': { taille: 1024, fond: 'degrade' },
  // Icône adaptative Android : le lanceur ne montre que les 2/3 centraux de la
  // couche (72 dp sur 108). Le disque y tient en entier, le fond prolonge le bleu.
  'android-icon-background.png': { taille: 1024, fond: 'degrade', disque: 0 },
  'android-icon-foreground.png': { taille: 1024, fond: 'transparent', disque: 0.66 },
  // Écran de démarrage : fond blanc par défaut d'Expo, le logo s'y pose tel quel.
  'splash-icon.png': { taille: 1024, fond: 'blanc', brut: true },
  'favicon.png': { taille: 48, fond: 'transparent' },
  // Web
  'favicon-32.png': { taille: 32, fond: 'transparent' },
  'apple-touch-icon.png': { taille: 180, fond: 'degrade' },
  'icone-192.png': { taille: 192, fond: 'degrade' },
  'icone-512.png': { taille: 512, fond: 'degrade' },
  // « maskable » : le navigateur peut rogner jusqu'au cercle central de 80 %.
  'icone-maskable-192.png': { taille: 192, fond: 'degrade', disque: 0.8 },
  'icone-maskable-512.png': { taille: 512, fond: 'degrade', disque: 0.8 },
  // Logo seul, fond transparent : en-têtes de pages (démos, documents).
  'logo-disque-320.png': { taille: 320, fond: 'transparent' },
};

fs.mkdirSync(sortie, { recursive: true });
// Hors du dépôt : une génération interrompue y laisserait ses pages HTML.
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'toole-icones-'));
try {
  for (const [nom, opts] of Object.entries(ICONES)) {
    const fichierHtml = path.join(tmp, nom + '.html');
    fs.writeFileSync(fichierHtml, page(opts));
    const cible = path.join(sortie, nom);
    fs.rmSync(cible, { force: true });
    execFileSync(chrome, [
      '--headless=new', '--disable-gpu', '--hide-scrollbars', '--force-device-scale-factor=1',
      '--allow-file-access-from-files',
      '--default-background-color=00000000',
      `--window-size=${opts.taille},${opts.taille}`,
      '--virtual-time-budget=3000',
      `--screenshot=${cible}`,
      pathToFileURL(fichierHtml).href,
    ], { stdio: 'ignore' });
    if (!fs.existsSync(cible)) throw new Error(`Chrome n'a pas produit ${nom}`);
    console.log('✓', nom);
  }
} finally {
  fs.rmSync(tmp, { recursive: true, force: true });
}
