// Génère toutes les icônes Toolé à partir d'un seul dessin.
//
//   node marque/generer-icones.mjs
//
// Le dessin est du HTML rendu par Chrome sans interface : c'est la seule façon
// d'utiliser la vraie police de la marque (Baloo 2, auto-hébergée dans
// app-client/src/polices) sans dépendance d'image. Les PNG produits vont dans
// marque/sortie/ ; ce sont eux qu'on recopie dans les applications.
//
// Le glyphe : un « T » moutarde surmonté d'un accent rust — le « é » de Toolé,
// et la seule touche de rust, comme dans la charte (accent, surface uniquement).

import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const ici = path.dirname(fileURLToPath(import.meta.url));
const sortie = path.join(ici, 'sortie');
const police = pathToFileURL(path.join(ici, '..', 'app-client', 'src', 'polices', 'baloo2-variable.woff2')).href;
const chrome = process.env.CHROME_PATH || 'C:/Program Files/Google/Chrome/Application/chrome.exe';

const VERT = '#16332A';
const OR = '#E0A526';
const RUST = '#D9581F';

// fond : 'plein' (vert, halo, balayage), 'transparent'
// glyphe : 'couleur' | 'blanc' | 'aucun' ; echelle : part du carré occupée par le glyphe
// arrondi : rayon du carré vert en % (0 = plein cadre)
function page({ taille, fond, glyphe = 'couleur', echelle = 0.62, arrondi = 0 }) {
  const t = glyphe === 'blanc' ? '#FFFFFF' : OR;
  const a = glyphe === 'blanc' ? '#FFFFFF' : RUST;
  const corps = Math.round(taille * echelle * 1.18);
  const plein = fond === 'plein';
  const dessin = glyphe === 'aucun' ? '' : '<span class="glyphe">T</span><span class="accent"></span>';
  return `<!doctype html><html><head><meta charset="utf-8"><style>
@font-face { font-family: 'Baloo 2'; src: url('${police}') format('woff2'); font-weight: 400 800; }
html, body { margin: 0; width: ${taille}px; height: ${taille}px; background: transparent; overflow: hidden; }
.carre {
  position: absolute; inset: 0; border-radius: ${arrondi}%; overflow: hidden;
  ${plein ? `background:
    linear-gradient(115deg, transparent 38%, rgba(245,239,225,.10) 50%, transparent 62%),
    radial-gradient(circle at 78% 18%, rgba(224,165,38,.28), transparent 55%),
    ${VERT};` : ''}
}
.glyphe {
  position: absolute; left: 50%; top: 50%;
  transform: translate(-50%, -46%);
  font: 800 ${corps}px/1 'Baloo 2', sans-serif; color: ${t};
}
.accent {
  position: absolute; left: 50%; top: 50%;
  width: ${Math.round(corps * 0.2)}px; height: ${Math.round(corps * 0.085)}px;
  border-radius: ${Math.round(corps * 0.05)}px; background: ${a};
  transform: translate(${Math.round(corps * 0.03)}px, ${Math.round(-corps * 0.43)}px) rotate(-28deg);
}
</style></head><body><div class="carre">${dessin}</div></body></html>`;
}

// nom -> options. Les tailles suivent les attentes de chaque plateforme.
const ICONES = {
  // Expo / Android / iOS
  'icon.png': { taille: 1024, fond: 'plein' },
  'android-icon-background.png': { taille: 1024, fond: 'plein', glyphe: 'aucun' },
  // Zone sûre des icônes adaptatives : le cercle central de 66 % ; le glyphe y tient.
  'android-icon-foreground.png': { taille: 1024, fond: 'transparent', echelle: 0.4 },
  'android-icon-monochrome.png': { taille: 1024, fond: 'transparent', glyphe: 'blanc', echelle: 0.4 },
  // Le fond d'écran de démarrage reste celui d'Expo (clair) : le badge entier
  // s'y lit, alors qu'un T moutarde seul sur clair tomberait à 1,9:1.
  'splash-icon.png': { taille: 1024, fond: 'plein', arrondi: 22 },
  'favicon.png': { taille: 48, fond: 'plein', arrondi: 22 },
  // Web (PWA, onglets)
  'icone-512.png': { taille: 512, fond: 'plein' },
  'icone-192.png': { taille: 192, fond: 'plein' },
  'apple-touch-icon.png': { taille: 180, fond: 'plein' },
  'favicon-32.png': { taille: 32, fond: 'plein', arrondi: 22 },
};

fs.mkdirSync(sortie, { recursive: true });
// Hors du dépôt : une génération interrompue y laisserait ses pages HTML.
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'toole-icones-'));
try {
  for (const [nom, opts] of Object.entries(ICONES)) {
    const fichierHtml = path.join(tmp, nom + '.html');
    fs.writeFileSync(fichierHtml, page(opts));
    const cible = path.join(sortie, nom);
    execFileSync(chrome, [
      '--headless=new', '--disable-gpu', '--hide-scrollbars', '--force-device-scale-factor=1',
      '--default-background-color=00000000',
      `--window-size=${opts.taille},${opts.taille}`,
      '--virtual-time-budget=2000',
      `--screenshot=${cible}`,
      pathToFileURL(fichierHtml).href,
    ], { stdio: 'ignore' });
    if (!fs.existsSync(cible)) throw new Error(`Chrome n'a pas produit ${nom}`);
    console.log('✓', nom);
  }
} finally {
  fs.rmSync(tmp, { recursive: true, force: true });
}
