// Construit les démos autonomes : un fichier HTML par application, qui s'ouvre
// d'un double-clic, sans serveur ni compte. Seules les tuiles de carte
// demandent internet.
//
//   node livraison-demo/construire.mjs              # toutes
//   node livraison-demo/construire.mjs app-client   # une seule
//
// Chaque app est construite avec VITE_DEMO=1 : son `main.tsx` charge alors
// `src/demo/serveur.ts`, un faux serveur qui remplace fetch, WebSocket et la
// géolocalisation. Les réglages du build (un seul paquet, tout intégré) sont
// passés ici plutôt que dans chaque vite.config.ts.
import { execSync } from 'node:child_process';
import { copyFileSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const ici = fileURLToPath(new URL('.', import.meta.url));
const racine = join(ici, '..');

const APPS = {
  'app-livreur': { sortie: 'Toole-livreur-demo.html', titre: 'Toolé — App livreur (démonstration)' },
  'app-client': {
    sortie: 'Toole-destinataire-demo.html',
    titre: 'Toolé — Suivi destinataire (démonstration)',
    // Le lien « Boutiques » mène à la démo de la marketplace, posée à côté.
    env: { VITE_MARCHE_URL: './Toole-marche-demo.html' },
  },
  // Marketplace Toolé : son propre faux serveur (src/demo/serveur.ts), sans le
  // simulateur commun — elle parle à son API en chemins relatifs.
  marche: {
    dossier: 'marketplace/web',
    sortie: 'Toole-marche-demo.html',
    titre: 'Toolé — Marché (démonstration)',
    sansSimulateur: true,
  },
  'app-partenaire': { sortie: 'Toole-partenaire-demo.html', titre: 'Toolé — Espace partenaire (démonstration)' },
  // Même application, profil « particulier » : on arrive par le lien de la
  // compagnie et on demande un livreur sans avoir de compte.
  particulier: {
    dossier: 'app-partenaire',
    sortie: 'Toole-particulier-demo.html',
    titre: 'Toolé — Demander un livreur (démonstration)',
    env: { VITE_DEMO_PROFIL: 'particulier' },
  },
  // Profil « kg » : un grossiste facturé au kilo par la compagnie.
  kg: {
    dossier: 'app-partenaire',
    sortie: 'Toole-facturation-kg-demo.html',
    titre: 'Toolé — Facturation au kilo (démonstration)',
    env: { VITE_DEMO_PROFIL: 'kg' },
  },
  dashboard: { sortie: 'Toole-dashboard-demo.html', titre: null },
};

const demandees = process.argv.slice(2);
const aConstruire = demandees.length ? demandees : Object.keys(APPS);

for (const nom of aConstruire) {
  const app = APPS[nom];
  if (!app) throw new Error(`Application inconnue : ${nom}`);
  const dossier = join(racine, app.dossier ?? nom);
  console.log(`\n=== ${nom}`);

  if (nom === 'dashboard') {
    // Le dashboard a son propre script (antérieur), on le réutilise tel quel.
    execSync('node scripts/build-demo.mjs', { cwd: dossier, stdio: 'inherit' });
    copyFileSync(join(dossier, 'dist-demo', 'toole-demo.html'), join(ici, app.sortie));
    console.log(`→ ${app.sortie}`);
    continue;
  }

  // Le simulateur commun est recopié (projets Vite indépendants, pas de workspace).
  if (!app.sansSimulateur) {
    mkdirSync(join(dossier, 'src', 'demo'), { recursive: true });
    const source = readFileSync(join(ici, 'commun', 'simulateur.ts'), 'utf8');
    writeFileSync(
      join(dossier, 'src', 'demo', 'simulateur.ts'),
      '// COPIE GÉNÉRÉE depuis livraison-demo/commun/simulateur.ts — ne pas modifier ici.\n' + source,
    );
  }

  execSync('npx tsc -b', { cwd: dossier, stdio: 'inherit' });

  const dist = join(dossier, 'dist-demo');
  rmSync(dist, { recursive: true, force: true });
  process.env.VITE_DEMO = '1';
  for (const [cle, valeur] of Object.entries(app.env ?? {})) process.env[cle] = valeur;
  const { build } = await import(
    pathToFileURL(join(dossier, 'node_modules', 'vite', 'dist', 'node', 'index.js')).href
  );
  await build({
    root: dossier,
    configFile: join(dossier, 'vite.config.ts'),
    base: './',
    logLevel: 'warn',
    build: {
      outDir: dist,
      emptyOutDir: true,
      copyPublicDir: false,
      assetsInlineLimit: 100_000_000,
      cssCodeSplit: false,
      modulePreload: false,
      chunkSizeWarningLimit: 5000,
      // En file:// un second fichier JS ne se charge pas : paquet unique.
      rolldownOptions: { output: { codeSplitting: false } },
    },
  });
  delete process.env.VITE_DEMO;
  for (const cle of Object.keys(app.env ?? {})) delete process.env[cle];

  let html = readFileSync(join(dist, 'index.html'), 'utf8');
  const assets = join(dist, 'assets');
  const fichiers = readdirSync(assets);

  html = html.replace(/<link rel="stylesheet"[^>]*href="\.\/assets\/([^"]+)"[^>]*>/g, (_, f) =>
    `<style>${readFileSync(join(assets, f), 'utf8')}</style>`,
  );
  // « </script » dans le code fermerait la balise : on l'échappe.
  html = html.replace(/<script type="module"[^>]*src="\.\/assets\/([^"]+)"[^>]*><\/script>/g, (_, f) =>
    `<script type="module">${readFileSync(join(assets, f), 'utf8').replace(/<\/script/gi, '<\\/script')}</script>`,
  );
  // Icônes et manifeste PWA pointent vers public/, absent d'un fichier envoyé seul.
  html = html
    .replace(/<link rel="(icon|manifest|apple-touch-icon)"[^>]*>\s*/g, '')
    .replace(/<title>[^<]*<\/title>/, `<title>${app.titre}</title>`);

  const jsSepares = fichiers.filter((f) => f.endsWith('.js'));
  if (jsSepares.length > 1) throw new Error(`Plusieurs paquets JS : ${jsSepares.join(', ')}`);
  const restants = fichiers.filter((f) => !/\.(css|js)$/.test(f) || html.includes(`assets/${f}`));
  if (restants.length) throw new Error(`Fichiers non intégrés : ${restants.join(', ')}`);

  writeFileSync(join(ici, app.sortie), html);
  console.log(`→ ${app.sortie}  ${(html.length / 1024).toFixed(0)} Ko`);
}
