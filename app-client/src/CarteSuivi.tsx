import { useEffect, useRef, useState } from 'react';
import L from 'leaflet';
import 'leaflet/dist/leaflet.css';
import type { PositionLivreur } from './api';

/** Ouagadougou — vue par défaut avant la première position reçue. */
const CENTRE_DEFAUT: [number, number] = [12.3714, -1.5197];

const DELAI_RECONNEXION_MIN_MS = 1000;
const DELAI_RECONNEXION_MAX_MS = 15000;

/** Au-delà, la position affichée est dite ancienne plutôt que présentée comme
 *  actuelle : un livreur passé sous un tunnel de réseau n'est pas immobile. */
const POSITION_ANCIENNE_MS = 2 * 60 * 1000;

type Point = { latitude: number; longitude: number };

interface Props {
  /** Change quand la course suivie change : relance la connexion. */
  cle: string;
  /** Rend l'URL de la socket, ou null si elle ne peut pas s'ouvrir. Appelée à
   *  chaque (re)connexion : un jeton d'accès doit être frais *avant* le
   *  handshake, il ne se rattrape pas après. */
  ouvrirSocket: () => Promise<string | null>;
  /** Dernière position connue, pour ne pas montrer une carte vide en
   *  attendant le prochain envoi du livreur. */
  positionInitiale?: Point & { horodatage: string };
  /** Point de livraison, quand la commande a une épingle. */
  arrivee?: Point;
  /** Le serveur a refermé le suivi (course terminée) : inutile de se
   *  reconnecter, l'appelant relit l'état de la course. */
  onSuiviFerme?: () => void;
}

/**
 * Suivi en direct du livreur pour la course en cours.
 *
 * Le canal ne transporte qu'une position : le client voit *où* est son colis,
 * jamais *qui* le porte.
 */
export function CarteSuivi({ cle, ouvrirSocket, positionInitiale, arrivee, onSuiviFerme }: Props) {
  const [position, setPosition] = useState<Omit<PositionLivreur, 'livreur_id'> | null>(
    positionInitiale ?? null,
  );
  const [maintenant, setMaintenant] = useState(() => Date.now());
  const ouvrirRef = useRef(ouvrirSocket);
  const onFermeRef = useRef(onSuiviFerme);
  ouvrirRef.current = ouvrirSocket;
  onFermeRef.current = onSuiviFerme;
  const [connecte, setConnecte] = useState(false);

  const conteneurRef = useRef<HTMLDivElement | null>(null);
  const carteRef = useRef<L.Map | null>(null);
  const marqueurRef = useRef<L.Marker | null>(null);
  const wsRef = useRef<WebSocket | null>(null);
  const timerRef = useRef<number | null>(null);
  const delaiRef = useRef(DELAI_RECONNEXION_MIN_MS);
  const montéRef = useRef(true);

  useEffect(() => {
    if (carteRef.current || !conteneurRef.current) return;

    const carte = L.map(conteneurRef.current, {
      center: CENTRE_DEFAUT,
      zoom: 13,
      zoomControl: false,
      attributionControl: true,
    });

    // Tuiles claires et désaturées : elles laissent le marqueur terracotta
    // ressortir, là où les tuiles OSM standard (routes rouges et jaunes)
    // entreraient en concurrence avec lui.
    L.tileLayer('https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Light_Gray_Base/MapServer/tile/{z}/{y}/{x}', {
      maxNativeZoom: 16,
      maxZoom: 19,
      attribution: 'Fond de carte &copy; Esri, HERE, Garmin, &copy; contributeurs OpenStreetMap',
    }).addTo(carte);
    // Noms de quartiers et de voies, en couche séparée sur le fond gris.
    // (CARTO light_all ne sert plus qu'un filigrane « API KEY REQUIRED ».)
    L.tileLayer('https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Light_Gray_Reference/MapServer/tile/{z}/{y}/{x}', {
      maxNativeZoom: 16,
      maxZoom: 19,
    }).addTo(carte);

    carteRef.current = carte;

    return () => {
      carte.remove();
      carteRef.current = null;
      marqueurRef.current = null;
    };
  }, []);

  useEffect(() => {
    montéRef.current = true;

    async function connecter() {
      if (!montéRef.current) return;
      const url = await ouvrirRef.current();
      if (!montéRef.current) return;
      if (url === null) {
        programmerReconnexion();
        return;
      }

      let ws: WebSocket;
      try {
        ws = new WebSocket(url);
      } catch {
        programmerReconnexion();
        return;
      }
      wsRef.current = ws;

      ws.onopen = () => {
        delaiRef.current = DELAI_RECONNEXION_MIN_MS;
        if (montéRef.current) setConnecte(true);
      };

      ws.onmessage = (event) => {
        try {
          const p = JSON.parse(event.data) as PositionLivreur;
          // Seul le point et l'heure sont gardés, quoi que le canal porte.
          setPosition({ latitude: p.latitude, longitude: p.longitude, horodatage: p.horodatage });
        } catch {
          // message illisible : ignoré
        }
      };

      ws.onclose = (event) => {
        wsRef.current = null;
        if (montéRef.current) setConnecte(false);
        // 1000 = fermeture voulue par le serveur : la course n'est plus en
        // cours. Se reconnecter en boucle n'y changerait rien.
        if (event.code === 1000) {
          onFermeRef.current?.();
          return;
        }
        programmerReconnexion();
      };

      ws.onerror = () => ws.close();
    }

    function programmerReconnexion() {
      if (!montéRef.current || timerRef.current !== null) return;
      timerRef.current = window.setTimeout(() => {
        timerRef.current = null;
        void connecter();
      }, delaiRef.current);
      delaiRef.current = Math.min(delaiRef.current * 2, DELAI_RECONNEXION_MAX_MS);
    }

    void connecter();

    return () => {
      montéRef.current = false;
      if (timerRef.current !== null) clearTimeout(timerRef.current);
      if (wsRef.current) {
        wsRef.current.onclose = null;
        wsRef.current.close();
        wsRef.current = null;
      }
    };
  }, [cle]);

  // Point de livraison : posé une fois, il ne bouge pas. Dépendances sur les
  // coordonnées, pas sur l'objet : il est recréé à chaque rafraîchissement.
  const arriveeLat = arrivee?.latitude;
  const arriveeLon = arrivee?.longitude;
  useEffect(() => {
    const carte = carteRef.current;
    if (!carte || arriveeLat === undefined || arriveeLon === undefined) return;
    const marqueur = L.marker([arriveeLat, arriveeLon], {
      icon: L.divIcon({
        className: 'marqueur-arrivee',
        html: '<span class="point-arrivee"></span>',
        iconSize: [18, 18],
        iconAnchor: [9, 9],
      }),
      title: 'Point de livraison',
    }).addTo(carte);
    if (!marqueurRef.current) carte.setView([arriveeLat, arriveeLon], 14);
    return () => {
      marqueur.remove();
    };
  }, [arriveeLat, arriveeLon]);

  // L'âge de la position se recalcule sans attendre un nouveau message.
  useEffect(() => {
    const t = window.setInterval(() => setMaintenant(Date.now()), 30000);
    return () => clearInterval(t);
  }, []);
  const ageMs = position ? maintenant - new Date(position.horodatage).getTime() : 0;
  const ancienne = position !== null && ageMs > POSITION_ANCIENNE_MS;

  // Recentrage systématique : le client suit un seul livreur et n'a pas de
  // raison de naviguer sur la carte, contrairement à l'opérateur du dashboard.
  useEffect(() => {
    const carte = carteRef.current;
    if (!carte || !position) return;

    const point: [number, number] = [position.latitude, position.longitude];

    if (marqueurRef.current) {
      marqueurRef.current.setLatLng(point);
    } else {
      marqueurRef.current = L.marker(point, {
        icon: L.divIcon({
          className: 'marqueur-livreur',
          // Halo pulsant : un point fixe se perdrait parmi les rues.
          html: `<span class="halo-livreur"></span>`,
          iconSize: [20, 20],
          iconAnchor: [10, 10],
        }),
      }).addTo(carte);
      carte.setView(point, 15);
    }
    carte.panTo(point, { animate: true });
  }, [position]);

  return (
    <div className="carte apparition" style={{ animationDelay: '120ms' }}>
      <div className="entete" style={{ marginBottom: 14 }}>
        <h2 style={{ margin: 0 }}>Suivi en direct</h2>
        <span className={`badge ${connecte && position && !ancienne ? 'succes' : ''}`}>
          <span className={`pastille ${connecte && position && !ancienne ? 'vivante' : ''}`} />
          {!connecte ? 'Reconnexion' : position && !ancienne ? 'En direct' : 'En attente'}
        </span>
      </div>

      <div ref={conteneurRef} className="carte-suivi" />

      {ancienne && (
        <p className="attenue" style={{ marginTop: 12 }}>
          Dernière position reçue il y a {Math.round(ageMs / 60000)} min — le réseau du livreur
          peut être faible.
        </p>
      )}

      {!position && (
        <p className="attenue" style={{ marginTop: 12 }}>
          La position s’affichera dès que votre livreur sera en route.
        </p>
      )}
    </div>
  );
}
