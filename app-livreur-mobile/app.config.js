// Configuration dynamique, appliquée par Expo par-dessus app.json.
//
// Une seule chose varie selon la build : le HTTP en clair. Il n'existe que pour
// joindre l'API de développement sur le wifi local (http://192.168.x.x:8090,
// profils « preview » et « demo »). Une build livrée à un client (profil
// « pilote », TOOLE_PRODUCTION=1) ne parle qu'en HTTPS : la règle « TLS sur
// tous les échanges » de CLAUDE.md, et un jeton d'accès qui transiterait en
// clair sur le réseau mobile sinon.
//
// La variable vient du bloc `env` du profil dans eas.json, que EAS expose au
// moment où il évalue ce fichier. Absente (développement local), on garde le
// clair : `expo run:android` doit continuer de joindre l'API du poste.

const PRODUCTION = process.env.TOOLE_PRODUCTION === '1';

module.exports = ({ config }) => ({
  ...config,
  plugins: config.plugins.map((plugin) => {
    if (!Array.isArray(plugin) || plugin[0] !== 'expo-build-properties') return plugin;
    const [nom, options] = plugin;
    return [nom, { ...options, android: { ...options.android, usesCleartextTraffic: !PRODUCTION } }];
  }),
});
