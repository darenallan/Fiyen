import L from 'leaflet';

/**
 * Fond de carte commun aux cartes de l'application.
 *
 * Le fournisseur se règle **au build**, par variables d'environnement, pour
 * qu'une clé de tuiles se branche sans toucher au code :
 *
 * - `VITE_TUILES_URL` : gabarit `{z}/{x}/{y}` du fond, clé comprise ;
 * - `VITE_TUILES_NOMS_URL` : couche de noms posée par-dessus (facultative) ;
 * - `VITE_TUILES_TAILLE` : 256 (défaut) ou 512 ;
 * - `VITE_TUILES_ATTRIBUTION` : mention exigée par le fournisseur.
 *
 * Sans réglage : fond gris clair Esri **sans clé**. Il convient pour une démo,
 * pas pour la production (aucun contrat — voir HEBERGEMENT.md). CARTO
 * light_all, l'ancien fond, ne sert plus qu'un filigrane « API KEY REQUIRED ».
 *
 * Fichier recopié dans dashboard, app-client et app-partenaire : toute
 * évolution est à répercuter aux trois endroits.
 */
const ESRI_FOND =
  'https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Light_Gray_Base/MapServer/tile/{z}/{y}/{x}';
const ESRI_NOMS =
  'https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Light_Gray_Reference/MapServer/tile/{z}/{y}/{x}';
const ESRI_ATTRIBUTION = 'Fond de carte &copy; Esri, HERE, Garmin, &copy; contributeurs OpenStreetMap';

const env = import.meta.env;
const urlFond = (env.VITE_TUILES_URL as string | undefined)?.trim();

export function ajouterFondDeCarte(carte: L.Map): void {
  // Un fournisseur configuré remplace les deux couches Esri : sa couche de
  // noms n'est ajoutée que s'il en fournit une.
  const fond = urlFond || ESRI_FOND;
  const noms = urlFond ? (env.VITE_TUILES_NOMS_URL as string | undefined)?.trim() : ESRI_NOMS;
  const attribution = urlFond ? ((env.VITE_TUILES_ATTRIBUTION as string | undefined) ?? '') : ESRI_ATTRIBUTION;

  // Une tuile de 512 px couvre quatre tuiles classiques : Leaflet doit
  // décaler le zoom d'un cran, sinon la carte s'affiche à mi-échelle.
  const options: L.TileLayerOptions =
    urlFond && env.VITE_TUILES_TAILLE === '512'
      ? { tileSize: 512, zoomOffset: -1, maxNativeZoom: 18, maxZoom: 19 }
      : { maxNativeZoom: urlFond ? 18 : 16, maxZoom: 19 };

  L.tileLayer(fond, { ...options, attribution }).addTo(carte);
  if (noms) L.tileLayer(noms, options).addTo(carte);
}
