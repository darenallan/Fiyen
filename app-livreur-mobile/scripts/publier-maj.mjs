// Publie une mise à jour à distance (EAS Update) pour un profil de build.
//
//   npm run maj:pilote -- "Couleur du bouton de remise"
//   npm run maj:demo   -- "Correction du chat"
//
// Pourquoi un script plutôt que `eas update` à la main : la mise à jour est
// recompilée sur ce poste, et elle ne reprend PAS les variables `env` du
// profil de build dans eas.json. Publiée sans elles, une mise à jour envoyée
// aux livreurs du pilote pointerait vers une autre API (ou passerait l'app en
// mode démo). Le script relit donc le profil — même source que la build — et
// publie sur son canal.
//
// Ne passe que ce qui est en JavaScript : un changement natif (permission,
// version d'Expo, icône, nom) exige une nouvelle build et d'incrémenter
// `version` dans app.json.
import { spawnSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

const racine = join(dirname(fileURLToPath(import.meta.url)), '..');
const [profil, ...mots] = process.argv.slice(2);
const message = mots.join(' ').trim();

const eas = JSON.parse(readFileSync(join(racine, 'eas.json'), 'utf8'));
const build = eas.build?.[profil];
if (!build) {
  console.error(`Profil inconnu : « ${profil ?? ''} ». Profils : ${Object.keys(eas.build).join(', ')}.`);
  process.exit(1);
}
if (!build.channel) {
  console.error(`Le profil « ${profil} » n'a pas de canal (channel) dans eas.json.`);
  process.exit(1);
}
if (!message) {
  // Le message est ce que l'on relira dans l'historique des mises à jour pour
  // savoir ce qui est parti chez les livreurs.
  console.error(`Donnez un message : npm run maj:${profil} -- "ce qui change"`);
  process.exit(1);
}

const env = { ...process.env, ...(build.env ?? {}) };
console.log(`Canal « ${build.channel} », variables du profil « ${profil} » :`);
for (const [cle, valeur] of Object.entries(build.env ?? {})) console.log(`  ${cle}=${valeur}`);

const args = ['eas-cli', 'update', '--channel', build.channel, '--message', message, '--non-interactive'];
// Sous Windows, npx est un .cmd que Node ne lance qu'à travers le shell ; le
// shell recolle alors les arguments, d'où les guillemets autour de chacun —
// sans eux, un message à plusieurs mots serait découpé.
const windows = process.platform === 'win32';
const resultat = windows
  ? spawnSync(['npx', ...args.map((a) => `"${a.replace(/"/g, '\\"')}"`)].join(' '), {
      cwd: racine,
      env,
      stdio: 'inherit',
      shell: true,
    })
  : spawnSync('npx', args, { cwd: racine, env, stdio: 'inherit' });
process.exit(resultat.status ?? 1);
