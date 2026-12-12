// Configuration dynamique, appliquée par Expo par-dessus app.json.
//
// 1. HTTP en clair : seulement pour joindre l'API du poste de développement
//    (profil « preview », http://192.168.x.x:8091). Une build « production »
//    (TOOLE_PRODUCTION=1, posé par eas.json) ne parle qu'en HTTPS : la règle
//    « TLS sur tous les échanges » de CLAUDE.md, et le numéro de l'acheteur
//    qui transiterait en clair sur le réseau mobile sinon.
// 2. Adresse des mises à jour à distance : déduite de l'identifiant du projet
//    EAS, que `npx eas-cli init` écrit dans app.json (extra.eas.projectId).
//    Tant qu'il n'y en a pas, pas d'adresse : expo-updates reste inerte.

const PRODUCTION = process.env.TOOLE_PRODUCTION === '1';

module.exports = ({ config }) => {
  const projectId = config.extra?.eas?.projectId;
  return {
    ...config,
    updates: projectId ? { ...config.updates, url: `https://u.expo.dev/${projectId}` } : config.updates,
    plugins: config.plugins.map((plugin) => {
      if (!Array.isArray(plugin) || plugin[0] !== 'expo-build-properties') return plugin;
      const [nom, options] = plugin;
      return [nom, { ...options, android: { ...options.android, usesCleartextTraffic: !PRODUCTION } }];
    }),
  };
};
