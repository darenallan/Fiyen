import { useCallback, useEffect, useState, type FormEvent, type ReactNode } from 'react';
import { appel, fcfa, lienPublic, sessionAdmin, urlImage } from '../api';
import { aller } from '../etat';
import { Erreur } from './Public';

// Espace admin : un seul rôle en V1. Le contrôle d'accès est côté serveur
// (chaque route /api/admin exige une session admin) ; l'écran ne fait que
// suivre ce que l'API autorise.

const LIBELLES: Record<string, string> = {
  recue: 'Reçue',
  a_verifier: 'À vérifier',
  en_attente: 'Attente livreur',
  assignee: 'Livreur assigné',
  recuperee: 'Récupérée',
  en_route: 'En route',
  livree: 'Livrée',
  annulee: 'Annulée',
  echec_livraison: 'Échec',
};

function Statut({ s }: { s: string }) {
  const classe = s === 'livree' ? 'succes' : s === 'a_verifier' || s === 'echec_livraison' ? 'erreur' : s === 'annulee' ? '' : 'actif';
  return <span className={`badge ${classe}`}>{LIBELLES[s] ?? s}</span>;
}

function useAdmin<T>(chemin: string): { d?: T; err?: string; recharger: () => void } {
  const [etat, setEtat] = useState<{ d?: T; err?: string }>({});
  const [n, setN] = useState(0);
  useEffect(() => {
    let vivant = true;
    appel<T>(chemin, { admin: true })
      .then((d) => vivant && setEtat({ d }))
      .catch((e: Error & { statut?: number }) => {
        if (!vivant) return;
        if (e.statut === 401) aller('admin');
        setEtat({ err: e.message });
      });
    return () => {
      vivant = false;
    };
  }, [chemin, n]);
  return { ...etat, recharger: useCallback(() => setN((x) => x + 1), []) };
}

// Réduit une photo de téléphone (souvent 4 Mo) avant l'envoi : l'admin
// publie depuis son téléphone, sur des données mobiles. Le serveur
// ré-encode de toute façon ; ceci ne sert qu'à économiser l'envoi.
async function reduire(f: File): Promise<File> {
  if (f.size < 600_000 || !/^image\/(jpeg|png|webp)$/.test(f.type)) return f;
  try {
    const img = await createImageBitmap(f);
    const k = Math.min(1, 1600 / Math.max(img.width, img.height));
    const c = document.createElement('canvas');
    c.width = Math.round(img.width * k);
    c.height = Math.round(img.height * k);
    c.getContext('2d')!.drawImage(img, 0, 0, c.width, c.height);
    const b = await new Promise<Blob | null>((r) => c.toBlob(r, 'image/jpeg', 0.85));
    return b ? new File([b], 'photo.jpg', { type: 'image/jpeg' }) : f;
  } catch {
    return f;
  }
}

// ---------- Connexion ----------

function Connexion() {
  const [identifiant, setIdentifiant] = useState('');
  const [mdp, setMdp] = useState('');
  const [erreur, setErreur] = useState('');
  const [envoi, setEnvoi] = useState(false);
  const valider = async (e: FormEvent) => {
    e.preventDefault();
    setEnvoi(true);
    setErreur('');
    try {
      const r = await appel<{ jeton: string }>('/api/admin/connexion', {
        methode: 'POST',
        corps: { identifiant, mot_de_passe: mdp },
      });
      sessionAdmin.ecrire(r.jeton);
      aller('admin/commandes');
    } catch (err) {
      setErreur((err as Error).message);
    } finally {
      setEnvoi(false);
    }
  };
  return (
    <>
      <header className="heros">
        <span className="eyebrow">Toolé · Marché</span>
        <h1>Espace admin</h1>
      </header>
      <main className="contenu">
        <form className="carte formulaire" onSubmit={valider}>
          <label>Identifiant<input required value={identifiant} onChange={(e) => setIdentifiant(e.target.value)} autoComplete="username" /></label>
          <label>Mot de passe<input required type="password" value={mdp} onChange={(e) => setMdp(e.target.value)} autoComplete="current-password" /></label>
          {erreur && <Erreur>{erreur}</Erreur>}
          <button type="submit" disabled={envoi}>{envoi ? 'Connexion…' : 'Se connecter'}</button>
        </form>
      </main>
    </>
  );
}

function Cadre({ onglet, children }: { onglet: string; children: ReactNode }) {
  const deconnecter = async () => {
    await appel('/api/admin/deconnexion', { methode: 'POST', admin: true }).catch(() => {});
    sessionAdmin.effacer();
    aller('admin');
  };
  return (
    <>
      <header className="entete-admin">
        <div>
          <span className="eyebrow">Toolé · Marché</span>
          <strong>Admin</strong>
        </div>
        <button className="discret" onClick={deconnecter}>Se déconnecter</button>
      </header>
      <nav className="onglets-admin" aria-label="Sections">
        {[
          ['commandes', 'Commandes'],
          ['boutiques', 'Boutiques'],
          ['quartiers', 'Quartiers'],
        ].map(([cle, lib]) => (
          <a key={cle} href={`#/admin/${cle}`} className={onglet === cle ? 'actif' : ''} aria-current={onglet === cle ? 'page' : undefined}>
            {lib}
          </a>
        ))}
      </nav>
      <main className="contenu admin">{children}</main>
    </>
  );
}

// ---------- Commandes ----------

interface LigneCommande {
  id: string;
  code: string;
  statut: string;
  boutique: string;
  acheteur: string;
  quartier?: string;
  total: number;
  cree_le: string;
  numero_course?: string;
  erreur_transmission?: string;
}

function Commandes() {
  const [filtre, setFiltre] = useState('');
  const { d, err, recharger } = useAdmin<LigneCommande[]>('/api/admin/commandes' + (filtre ? `?statut=${filtre}` : ''));
  useEffect(() => {
    const t = setInterval(recharger, 20000);
    return () => clearInterval(t);
  }, [recharger]);
  return (
    <>
      <div className="rangee entre">
        <h1 className="titre-page">Commandes</h1>
        <select value={filtre} onChange={(e) => setFiltre(e.target.value)} aria-label="Filtrer par statut">
          <option value="">Toutes</option>
          {Object.entries(LIBELLES).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
        </select>
      </div>
      {err && <Erreur>{err}</Erreur>}
      {d?.length === 0 && <p className="muet">Aucune commande.</p>}
      <ul className="liste-admin">
        {d?.map((c) => (
          <li key={c.id}>
            <a href={`#/admin/commandes/${c.id}`}>
              <div>
                <strong className="mono">{c.code}</strong> · {c.boutique}
                <div className="meta">
                  {c.acheteur}{c.quartier && ` · ${c.quartier}`} · {new Date(c.cree_le).toLocaleString('fr-FR', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })}
                </div>
                {c.erreur_transmission && <div className="erreur petit">{c.erreur_transmission}</div>}
              </div>
              <div className="droite">
                <Statut s={c.statut} />
                <span className="prix-liste">{fcfa(c.total)}</span>
              </div>
            </a>
          </li>
        ))}
      </ul>
    </>
  );
}

interface DetailCommande extends LigneCommande {
  telephone: string;
  adresse: string;
  repere: string;
  latitude?: number;
  longitude?: number;
  note: string;
  sous_total: number;
  frais_livraison: number;
  jeton_suivi: string;
  lignes: { nom: string; prix_unitaire: number; quantite: number }[];
}

function Commande({ id }: { id: string }) {
  const { d, err, recharger } = useAdmin<DetailCommande>(`/api/admin/commandes/${id}`);
  const [msg, setMsg] = useState('');
  const [erreur, setErreur] = useState('');
  const action = async (chemin: string, ok: string) => {
    setMsg('');
    setErreur('');
    try {
      await appel(`/api/admin/commandes/${id}/${chemin}`, { methode: 'POST', admin: true });
      setMsg(ok);
      recharger();
    } catch (e) {
      setErreur((e as Error).message);
    }
  };
  if (err) return <Erreur>{err}</Erreur>;
  if (!d) return <p className="muet">Chargement…</p>;
  const lienSuivi = lienPublic(`suivi/${d.jeton_suivi}`);
  const ouverte = !['livree', 'annulee', 'echec_livraison'].includes(d.statut);
  return (
    <>
      <a className="retour sombre" href="#/admin/commandes">← Commandes</a>
      <div className="rangee entre">
        <h1 className="titre-page">{d.code}</h1>
        <Statut s={d.statut} />
      </div>
      {d.numero_course && <p className="meta">Course de livraison {d.numero_course}</p>}
      {d.erreur_transmission && <Erreur>{d.erreur_transmission}</Erreur>}
      <section className="carte">
        <h2>{d.acheteur}</h2>
        <p><a className="lien-tel" href={`tel:${d.telephone}`}>{d.telephone}</a></p>
        <p>{d.adresse}{d.quartier && `, ${d.quartier}`}</p>
        {d.repere && <p className="muet">Repère : {d.repere}</p>}
        {d.note && <p className="muet">Note : {d.note}</p>}
        {d.latitude != null && (
          <p className="meta">Position GPS partagée ({d.latitude.toFixed(5)}, {d.longitude?.toFixed(5)})</p>
        )}
      </section>
      <section className="carte">
        <h2>{d.boutique}</h2>
        <ul className="recap-lignes">
          {d.lignes.map((l) => <li key={l.nom}><span>{l.quantite} × {l.nom}</span><span>{fcfa(l.prix_unitaire * l.quantite)}</span></li>)}
        </ul>
        <div className="recap">
          <div><span>Articles</span><span>{fcfa(d.sous_total)}</span></div>
          <div><span>Livraison</span><span>{fcfa(d.frais_livraison)}</span></div>
          <div className="total"><span>Total (à la livraison)</span><span>{fcfa(d.total)}</span></div>
        </div>
      </section>
      {msg && <p className="succes-texte">{msg}</p>}
      {erreur && <Erreur>{erreur}</Erreur>}
      <div className="pile">
        {!d.numero_course && ouverte && (
          <button onClick={() => action('transmettre', 'Course de livraison créée.')}>Envoyer à la livraison</button>
        )}
        <button className="contour" onClick={() => navigator.clipboard?.writeText(lienSuivi).then(() => setMsg('Lien de suivi copié.'))}>
          Copier le lien de suivi
        </button>
        {ouverte && (
          <button className="discret danger" onClick={() => action('annuler', 'Commande annulée.')}>Annuler la commande</button>
        )}
      </div>
    </>
  );
}

// ---------- Boutiques ----------

interface BoutiqueAdmin {
  id: string;
  nom: string;
  description: string;
  logo?: string;
  adresse: string;
  repere: string;
  latitude?: number | null;
  longitude?: number | null;
  zone: string;
  active: boolean;
  nb_articles: number;
}

const BOUTIQUE_VIDE: Omit<BoutiqueAdmin, 'id' | 'nb_articles'> = {
  nom: '', description: '', adresse: '', repere: '', latitude: null, longitude: null, zone: '', active: true,
};

function FormBoutique({ initiale, onValider }: { initiale: Omit<BoutiqueAdmin, 'id' | 'nb_articles'>; onValider: (b: typeof initiale) => Promise<void> }) {
  const [b, setB] = useState(initiale);
  const [erreur, setErreur] = useState('');
  const [ok, setOk] = useState('');
  const champ = (k: keyof typeof b) => (e: { target: { value: string } }) => setB({ ...b, [k]: e.target.value });
  const nombre = (v: string) => (v.trim() === '' ? null : Number(v.replace(',', '.')));
  return (
    <form
      className="carte formulaire"
      onSubmit={async (e) => {
        e.preventDefault();
        setErreur('');
        setOk('');
        try {
          await onValider(b);
          setOk('Enregistré.');
        } catch (err) {
          setErreur((err as Error).message);
        }
      }}
    >
      <label>Nom de la boutique<input required maxLength={80} value={b.nom} onChange={champ('nom')} /></label>
      <label>Description<textarea maxLength={600} rows={2} value={b.description} onChange={champ('description')} /></label>
      <label>Adresse (retrait des colis)<input required maxLength={300} value={b.adresse} onChange={champ('adresse')} /></label>
      <label>Repère<input maxLength={300} value={b.repere} onChange={champ('repere')} /></label>
      <label>Zone / quartier<input maxLength={80} value={b.zone} onChange={champ('zone')} /></label>
      <div className="rangee">
        <label>Latitude<input inputMode="decimal" value={b.latitude ?? ''} onChange={(e) => setB({ ...b, latitude: nombre(e.target.value) })} /></label>
        <label>Longitude<input inputMode="decimal" value={b.longitude ?? ''} onChange={(e) => setB({ ...b, longitude: nombre(e.target.value) })} /></label>
      </div>
      <button
        type="button"
        className="contour"
        onClick={() =>
          navigator.geolocation?.getCurrentPosition((p) => setB({ ...b, latitude: +p.coords.latitude.toFixed(6), longitude: +p.coords.longitude.toFixed(6) }))
        }
      >
        Je suis à la boutique : prendre ma position
      </button>
      <p className="aide">Sans position, le prix de livraison ne peut pas être calculé.</p>
      <label className="case">
        <input type="checkbox" checked={b.active} onChange={(e) => setB({ ...b, active: e.target.checked })} /> Boutique visible et ouverte aux commandes
      </label>
      {erreur && <Erreur>{erreur}</Erreur>}
      {ok && <p className="succes-texte">{ok}</p>}
      <button type="submit">Enregistrer</button>
    </form>
  );
}

function Boutiques() {
  const { d, err, recharger } = useAdmin<BoutiqueAdmin[]>('/api/admin/boutiques');
  const [creation, setCreation] = useState(false);
  return (
    <>
      <div className="rangee entre">
        <h1 className="titre-page">Boutiques</h1>
        <button onClick={() => setCreation(!creation)}>{creation ? 'Fermer' : '+ Nouvelle'}</button>
      </div>
      {creation && (
        <FormBoutique
          initiale={BOUTIQUE_VIDE}
          onValider={async (b) => {
            const r = await appel<{ id: string }>('/api/admin/boutiques', { methode: 'POST', corps: b, admin: true });
            aller(`admin/boutiques/${r.id}`);
          }}
        />
      )}
      {err && <Erreur>{err}</Erreur>}
      <ul className="liste-admin">
        {d?.map((b) => (
          <li key={b.id}>
            <a href={`#/admin/boutiques/${b.id}`}>
              <div className="rangee">
                <div className="logo-boutique petit">{b.logo ? <img src={urlImage(b.logo)} alt="" width={40} height={40} /> : null}</div>
                <div>
                  <strong>{b.nom}</strong>
                  <div className="meta">{b.nb_articles} article(s){b.zone && ` · ${b.zone}`}{b.latitude == null && ' · sans position'}</div>
                </div>
              </div>
              <span className={`badge ${b.active ? 'succes' : ''}`}>{b.active ? 'Active' : 'Inactive'}</span>
            </a>
          </li>
        ))}
      </ul>
      <button className="discret" onClick={recharger}>Actualiser</button>
    </>
  );
}

interface ArticleAdmin {
  id: string;
  nom: string;
  description: string;
  prix: number;
  disponible: boolean;
  photos: { id: string; url: string }[];
}

function Boutique({ id }: { id: string }) {
  const { d: boutiques, recharger: rechargerB } = useAdmin<BoutiqueAdmin[]>('/api/admin/boutiques');
  const { d: articles, err, recharger } = useAdmin<ArticleAdmin[]>(`/api/admin/boutiques/${id}/articles`);
  const [erreurLogo, setErreurLogo] = useState('');
  const b = boutiques?.find((x) => x.id === id);
  if (!b) return <p className="muet">Chargement…</p>;
  return (
    <>
      <a className="retour sombre" href="#/admin/boutiques">← Boutiques</a>
      <div className="rangee">
        <label className="logo-boutique grand televersement" title="Changer le logo">
          {b.logo ? <img src={urlImage(b.logo)} alt="Logo" width={84} height={84} /> : <span>Logo</span>}
          <input
            type="file"
            accept="image/jpeg,image/png,image/webp"
            className="sr-only"
            onChange={async (e) => {
              const f = e.target.files?.[0];
              if (!f) return;
              setErreurLogo('');
              try {
                await appel(`/api/admin/boutiques/${id}/logo`, { methode: 'POST', fichier: await reduire(f), admin: true });
                rechargerB();
              } catch (er) {
                setErreurLogo((er as Error).message);
              }
            }}
          />
        </label>
        <h1 className="titre-page">{b.nom}</h1>
      </div>
      {erreurLogo && <Erreur>{erreurLogo}</Erreur>}
      <details className="carte">
        <summary>Informations de la boutique</summary>
        <FormBoutique
          initiale={b}
          onValider={async (x) => {
            await appel(`/api/admin/boutiques/${id}`, { methode: 'PUT', corps: x, admin: true });
            rechargerB();
          }}
        />
      </details>

      <h2 className="titre-section">Articles</h2>
      <NouvelArticle boutiqueId={id} onCree={recharger} />
      {err && <Erreur>{err}</Erreur>}
      <div className="pile">
        {articles?.map((a) => <EditionArticle key={a.id} a={a} onChange={recharger} />)}
      </div>
    </>
  );
}

function NouvelArticle({ boutiqueId, onCree }: { boutiqueId: string; onCree: () => void }) {
  const [nom, setNom] = useState('');
  const [prix, setPrix] = useState('');
  const [erreur, setErreur] = useState('');
  return (
    <form
      className="carte formulaire ligne-ajout"
      onSubmit={async (e) => {
        e.preventDefault();
        setErreur('');
        try {
          await appel('/api/admin/articles', {
            methode: 'POST',
            corps: { boutique_id: boutiqueId, nom, prix: Number(prix) },
            admin: true,
          });
          setNom('');
          setPrix('');
          onCree();
        } catch (er) {
          setErreur((er as Error).message);
        }
      }}
    >
      <label>Nouvel article<input required maxLength={120} placeholder="Nom" value={nom} onChange={(e) => setNom(e.target.value)} /></label>
      <label>Prix (FCFA)<input required inputMode="numeric" pattern="[0-9]+" placeholder="7500" value={prix} onChange={(e) => setPrix(e.target.value.replace(/\D/g, ''))} /></label>
      <button type="submit">Ajouter</button>
      {erreur && <Erreur>{erreur}</Erreur>}
    </form>
  );
}

function EditionArticle({ a, onChange }: { a: ArticleAdmin; onChange: () => void }) {
  const [x, setX] = useState({ nom: a.nom, description: a.description, prix: String(a.prix), disponible: a.disponible });
  const [erreur, setErreur] = useState('');
  const [etat, setEtat] = useState('');
  const modifie = x.nom !== a.nom || x.description !== a.description || x.prix !== String(a.prix) || x.disponible !== a.disponible;

  const enregistrer = async () => {
    setErreur('');
    try {
      await appel(`/api/admin/articles/${a.id}`, { methode: 'PUT', corps: { ...x, prix: Number(x.prix) }, admin: true });
      setEtat('Enregistré');
      onChange();
    } catch (er) {
      setErreur((er as Error).message);
    }
  };
  const envoyerPhotos = async (fichiers: FileList | null) => {
    if (!fichiers) return;
    setErreur('');
    for (const [i, f] of [...fichiers].entries()) {
      setEtat(`Envoi de la photo ${i + 1}/${fichiers.length}…`);
      try {
        await appel(`/api/admin/articles/${a.id}/photos`, { methode: 'POST', fichier: await reduire(f), admin: true });
      } catch (er) {
        setErreur((er as Error).message);
        break;
      }
    }
    setEtat('');
    onChange();
  };

  return (
    <article className="carte article-admin">
      <div className="photos-admin">
        {a.photos.map((p) => (
          <figure key={p.id}>
            <img src={urlImage(p.url)} alt="" width={72} height={72} loading="lazy" />
            <button
              className="icone-ronde mini"
              aria-label="Supprimer la photo"
              onClick={async () => {
                await appel(`/api/admin/photos/${p.id}`, { methode: 'DELETE', admin: true }).catch((e: Error) => setErreur(e.message));
                onChange();
              }}
            >
              ×
            </button>
          </figure>
        ))}
        {a.photos.length < 6 && (
          <label className="ajout-photo">
            + Photo
            <input type="file" accept="image/jpeg,image/png,image/webp" multiple className="sr-only" onChange={(e) => envoyerPhotos(e.target.files)} />
          </label>
        )}
      </div>
      <div className="formulaire">
        <label>Nom<input maxLength={120} value={x.nom} onChange={(e) => setX({ ...x, nom: e.target.value })} /></label>
        <label>Prix (FCFA)<input inputMode="numeric" value={x.prix} onChange={(e) => setX({ ...x, prix: e.target.value.replace(/\D/g, '') })} /></label>
        <label>Description<textarea rows={2} maxLength={1000} value={x.description} onChange={(e) => setX({ ...x, description: e.target.value })} /></label>
        <label className="case">
          <input type="checkbox" checked={x.disponible} onChange={(e) => setX({ ...x, disponible: e.target.checked })} /> Disponible
        </label>
      </div>
      {erreur && <Erreur>{erreur}</Erreur>}
      <div className="rangee entre">
        <span className="meta">{etat}</span>
        <div className="rangee">
          <button
            className="discret danger"
            onClick={async () => {
              try {
                await appel(`/api/admin/articles/${a.id}`, { methode: 'DELETE', admin: true });
                onChange();
              } catch (er) {
                setErreur((er as Error).message);
              }
            }}
          >
            Supprimer
          </button>
          <button disabled={!modifie} onClick={enregistrer}>Enregistrer</button>
        </div>
      </div>
    </article>
  );
}

// ---------- Quartiers ----------

interface QuartierAdmin {
  id: string;
  nom: string;
  latitude: number;
  longitude: number;
  actif: boolean;
}

function Quartiers() {
  const { d, err, recharger } = useAdmin<QuartierAdmin[]>('/api/admin/quartiers');
  const [q, setQ] = useState({ nom: '', latitude: '', longitude: '' });
  const [erreur, setErreur] = useState('');
  return (
    <>
      <h1 className="titre-page">Quartiers</h1>
      <p className="muet">
        Le point central d'un quartier sert à calculer le prix de livraison quand l'acheteur ne partage pas sa
        position. Le tarif lui-même vient du barème de la livraison Toolé : il est le même dans les deux applications.
      </p>
      <form
        className="carte formulaire"
        onSubmit={async (e) => {
          e.preventDefault();
          setErreur('');
          try {
            await appel('/api/admin/quartiers', {
              methode: 'POST',
              corps: { nom: q.nom, latitude: Number(q.latitude.replace(',', '.')), longitude: Number(q.longitude.replace(',', '.')) },
              admin: true,
            });
            setQ({ nom: '', latitude: '', longitude: '' });
            recharger();
          } catch (er) {
            setErreur((er as Error).message);
          }
        }}
      >
        <label>Nom<input required maxLength={80} value={q.nom} onChange={(e) => setQ({ ...q, nom: e.target.value })} /></label>
        <div className="rangee">
          <label>Latitude<input required inputMode="decimal" value={q.latitude} onChange={(e) => setQ({ ...q, latitude: e.target.value })} /></label>
          <label>Longitude<input required inputMode="decimal" value={q.longitude} onChange={(e) => setQ({ ...q, longitude: e.target.value })} /></label>
        </div>
        {erreur && <Erreur>{erreur}</Erreur>}
        <button type="submit">Ajouter le quartier</button>
      </form>
      {err && <Erreur>{err}</Erreur>}
      <ul className="liste-admin">
        {d?.map((x) => (
          <li key={x.id}>
            <div className="rangee entre plein">
              <div>
                <strong>{x.nom}</strong>
                <div className="meta mono">{x.latitude.toFixed(4)}, {x.longitude.toFixed(4)}</div>
              </div>
              <label className="case">
                <input
                  type="checkbox"
                  checked={x.actif}
                  onChange={async (e) => {
                    await appel(`/api/admin/quartiers/${x.id}`, {
                      methode: 'PUT',
                      corps: { nom: x.nom, latitude: x.latitude, longitude: x.longitude, actif: e.target.checked },
                      admin: true,
                    }).catch((er: Error) => setErreur(er.message));
                    recharger();
                  }}
                />
                Proposé
              </label>
            </div>
          </li>
        ))}
      </ul>
    </>
  );
}

// ---------- Aiguillage ----------

export function Admin({ route }: { route: string[] }) {
  if (!sessionAdmin.lire() || route.length === 0) return <Connexion />;
  const [section, id] = route;
  return (
    <Cadre onglet={section}>
      {section === 'commandes' && (id ? <Commande id={id} /> : <Commandes />)}
      {section === 'boutiques' && (id ? <Boutique id={id} /> : <Boutiques />)}
      {section === 'quartiers' && <Quartiers />}
    </Cadre>
  );
}
