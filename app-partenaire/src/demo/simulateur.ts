// COPIE GÉNÉRÉE depuis livraison-demo/commun/simulateur.ts — ne pas modifier ici.
/**
 * Faux serveur Fiyen embarqué dans la page — partagé par les démos des apps.
 *
 * Source unique : `livraison-demo/commun/simulateur.ts`. `construire.mjs` le
 * recopie dans `src/demo/` de chaque app avant le build (projets Vite
 * indépendants, comme les jetons de design). Ne pas éditer les copies.
 *
 * Il remplace `fetch`, `WebSocket` et la géolocalisation, uniquement quand
 * l'app est construite avec VITE_DEMO=1. Rien ne quitte le navigateur, hormis
 * les tuiles de carte.
 */

export class ErreurDemo extends Error {
  status: number;
  constructor(message: string, status = 400) {
    super(message);
    this.status = status;
  }
}

export interface Requete {
  methode: string;
  chemin: string;
  params: URLSearchParams;
  corps: Record<string, unknown>;
}

/** Une route rend une valeur JSON, un Blob, `undefined` (204), ou lève ErreurDemo. */
export type Routeur = (r: Requete) => unknown | Promise<unknown>;

/** Côté « serveur » d'une socket simulée. */
export interface PriseServeur {
  url: URL;
  envoyer: (donnee: unknown) => void;
  fermer: () => void;
  surMessage: (cb: (donnee: unknown) => void) => void;
  surFermeture: (cb: () => void) => void;
}

export type Sockets = (prise: PriseServeur) => void;

export const attendre = (ms: number) => new Promise((r) => setTimeout(r, ms));
export const maintenant = () => new Date().toISOString();
export const ilYA = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();
export const nouvelId = () =>
  'demo-' + Math.random().toString(36).slice(2, 10) + Date.now().toString(36);
export const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v));

/** JWT non signé, lisible par `decodeRole` / `expirationJWT` des apps. Dure un an. */
export function jetonDemo(claims: Record<string, unknown>): string {
  const b64 = (o: object) =>
    btoa(unescape(encodeURIComponent(JSON.stringify(o))))
      .replace(/\+/g, '-')
      .replace(/\//g, '_')
      .replace(/=+$/, '');
  const exp = Math.floor(Date.now() / 1000) + 365 * 86_400;
  return `${b64({ alg: 'none', typ: 'JWT' })}.${b64({ ...claims, exp })}.demo`;
}

/** Position à `t` ∈ [0,1] sur une ligne brisée. */
export function surTrace(points: [number, number][], t: number): [number, number] {
  if (points.length === 1 || t <= 0) return points[0];
  if (t >= 1) return points[points.length - 1];
  const x = t * (points.length - 1);
  const i = Math.floor(x);
  const f = x - i;
  const [a, b] = [points[i], points[i + 1]];
  return [+(a[0] + (b[0] - a[0]) * f).toFixed(6), +(a[1] + (b[1] - a[1]) * f).toFixed(6)];
}

export function installer(options: {
  /** Préfixe des URL interceptées, ex. http://localhost:8090 */
  api: string;
  ws: string;
  routes: Routeur;
  sockets?: Sockets;
  /** Fausse géolocalisation : position courante à chaque lecture. */
  position?: () => [number, number];
  /** Bandeau « démonstration » en haut de page. */
  bandeau?: string;
}) {
  // ---------------------------------------------------------------- fetch
  const fetchReel = window.fetch.bind(window);
  window.fetch = async (entree: RequestInfo | URL, init: RequestInit = {}) => {
    const url = typeof entree === 'string' ? entree : entree instanceof URL ? entree.href : entree.url;
    if (!url.startsWith(options.api)) return fetchReel(entree, init);

    await attendre(110 + Math.random() * 170);
    const u = new URL(url);
    let corps: Record<string, unknown> = {};
    try {
      corps = typeof init.body === 'string' ? JSON.parse(init.body) : {};
    } catch {
      /* corps non JSON */
    }
    const json = (v: unknown, status = 200) =>
      v === undefined && status === 200
        ? new Response(null, { status: 204 })
        : new Response(JSON.stringify(v), { status, headers: { 'Content-Type': 'application/json' } });
    try {
      const rep = await options.routes({
        methode: (init.method ?? 'GET').toUpperCase(),
        chemin: u.pathname,
        params: u.searchParams,
        corps,
      });
      if (rep instanceof Blob) return new Response(rep, { status: 200 });
      return json(rep);
    } catch (err) {
      if (err instanceof ErreurDemo) return json({ erreur: err.message }, err.status);
      console.error('[démo]', err);
      return json({ erreur: 'Erreur de la démo' }, 500);
    }
  };

  // ---------------------------------------------------------------- WebSocket
  const WSReel = window.WebSocket;
  class FausseSocket extends EventTarget {
    static readonly CONNECTING = 0;
    static readonly OPEN = 1;
    static readonly CLOSING = 2;
    static readonly CLOSED = 3;
    readonly CONNECTING = 0;
    readonly OPEN = 1;
    readonly CLOSING = 2;
    readonly CLOSED = 3;
    readyState = 0;
    url: string;
    protocol = '';
    extensions = '';
    bufferedAmount = 0;
    binaryType: BinaryType = 'blob';
    onopen: ((e: Event) => void) | null = null;
    onmessage: ((e: MessageEvent) => void) | null = null;
    onclose: ((e: CloseEvent) => void) | null = null;
    onerror: ((e: Event) => void) | null = null;
    private abonnes: Array<(d: unknown) => void> = [];
    private fermetures: Array<() => void> = [];

    constructor(url: string | URL) {
      super();
      this.url = String(url);
      setTimeout(() => {
        if (this.readyState !== 0) return;
        this.readyState = 1;
        this.emettre('open', new Event('open'));
        options.sockets?.({
          url: new URL(this.url.replace(/^ws/, 'http')),
          envoyer: (d) => {
            if (this.readyState !== 1) return;
            const data = typeof d === 'string' ? d : JSON.stringify(d);
            this.emettre('message', new MessageEvent('message', { data }));
          },
          fermer: () => this.close(),
          surMessage: (cb) => this.abonnes.push(cb),
          surFermeture: (cb) => this.fermetures.push(cb),
        });
      }, 150);
    }

    private emettre(type: string, e: Event) {
      const h = (this as unknown as Record<string, ((e: Event) => void) | null>)['on' + type];
      h?.call(this, e);
      this.dispatchEvent(e);
    }

    send(data: string) {
      if (this.readyState !== 1) throw new DOMException('Socket fermée', 'InvalidStateError');
      let d: unknown = data;
      try {
        d = JSON.parse(data);
      } catch {
        /* texte brut */
      }
      setTimeout(() => this.abonnes.forEach((cb) => cb(d)), 60);
    }

    close() {
      if (this.readyState >= 2) return;
      this.readyState = 3;
      this.fermetures.forEach((cb) => cb());
      this.emettre('close', new CloseEvent('close', { code: 1000, wasClean: true }));
    }
  }
  window.WebSocket = new Proxy(WSReel, {
    construct(_cible, args) {
      const url = String(args[0]);
      if (url.startsWith(options.ws)) return new FausseSocket(url);
      return new WSReel(args[0], args[1]);
    },
    get(cible, cle) {
      if (cle in FausseSocket) return (FausseSocket as unknown as Record<PropertyKey, unknown>)[cle];
      return Reflect.get(cible, cle);
    },
  }) as typeof WebSocket;

  // ---------------------------------------------------------------- géolocalisation
  if (options.position) {
    const lire = options.position;
    const pos = (): GeolocationPosition => {
      const [latitude, longitude] = lire();
      const coords = {
        latitude,
        longitude,
        accuracy: 8,
        altitude: null,
        altitudeAccuracy: null,
        heading: null,
        speed: null,
      };
      return {
        coords: { ...coords, toJSON: () => coords },
        timestamp: Date.now(),
        toJSON: () => ({ coords }),
      } as unknown as GeolocationPosition;
    };
    const suivis = new Map<number, number>();
    let n = 1;
    const geo = {
      getCurrentPosition: (ok: PositionCallback) => void setTimeout(() => ok(pos()), 200),
      watchPosition: (ok: PositionCallback) => {
        const id = n++;
        setTimeout(() => ok(pos()), 200);
        suivis.set(id, window.setInterval(() => ok(pos()), 2000));
        return id;
      },
      clearWatch: (id: number) => {
        clearInterval(suivis.get(id));
        suivis.delete(id);
      },
    };
    Object.defineProperty(navigator, 'geolocation', { value: geo, configurable: true });
  }

  // ---------------------------------------------------------------- service worker
  // En file:// l'enregistrement échoue ; on le neutralise pour garder la console propre.
  if ('serviceWorker' in navigator) {
    Object.defineProperty(navigator, 'serviceWorker', {
      value: { register: () => new Promise(() => {}) },
      configurable: true,
    });
  }

  // ---------------------------------------------------------------- bandeau
  if (options.bandeau) {
    const b = document.createElement('div');
    b.textContent = options.bandeau;
    b.setAttribute('role', 'note');
    b.style.cssText =
      'position:fixed;top:0;left:50%;transform:translateX(-50%);z-index:99999;' +
      'background:#E0A526;color:#16332A;font:600 10px/1.2 "Space Mono",ui-monospace,monospace;' +
      'letter-spacing:.06em;text-transform:uppercase;padding:3px 10px;border-radius:0 0 8px 8px;' +
      'pointer-events:none;box-shadow:0 2px 6px rgba(0,0,0,.18);white-space:nowrap';
    const poser = () => document.body.appendChild(b);
    if (document.body) poser();
    else document.addEventListener('DOMContentLoaded', poser);
  }
}
