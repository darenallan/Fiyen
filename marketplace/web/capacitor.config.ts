import type { CapacitorConfig } from '@capacitor/cli';

/* L'APK embarque le build Vite (dist/) et appelle l'API à l'adresse fixée au
   build par VITE_API_URL.

   androidScheme 'http' + cleartext : pour la démonstration, l'API tourne en
   http sur le réseau local. Servie en https, la page refuserait d'appeler une
   API en http (contenu mixte). À retirer dès que l'API est en https. */
const config: CapacitorConfig = {
  appId: 'bf.toole.marche',
  appName: 'Toolé Marché',
  webDir: 'dist',
  server: {
    androidScheme: 'http',
    cleartext: true,
  },
};

export default config;
