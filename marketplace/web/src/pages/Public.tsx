import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react';
import {
  appel, ErreurApi, fcfa, lienPublic, urlImage,
  type ArticleDetail, type ArticleResume, type Boutique, type Quartier, type Totaux, type VueSuivi,
} from '../api';
import logo from '../assets/logo-toole.png';
import { aller, coordonnees, mesCommandes, panier, usePanier } from '../etat';
import { IconeAlerte, IconeCheck, IconeColis, IconeMoto } from '../composants/Icones';

// ---------- Petits composants ----------

export function IconeSac({ className = 'icone' }: { className?: string }) {
  return (
    <svg className={className} viewBox="0 0 24 24" aria-hidden="true">
      <path d="M5 8h14l-1.2 11.2a2 2 0 0 1-2 1.8H8.2a2 2 0 0 1-2-1.8L5 8Z" />
      <path d="M9 8V6.5a3 3 0 0 1 6 0V8" />
    </svg>
  );
}

export function IconeBoutique({ className = 'icone' }: { className?: string }) {
  return (
    <svg className={className} viewBox="0 0 24 24" aria-hidden="true">
      <path d="M4 9.5 5.5 4h13L20 9.5" />
      <path d="M4 9.5a2.7 2.7 0 0 0 5.3 0 2.7 2.7 0 0 0 5.4 0 2.7 2.7 0 0 0 5.3 0" />
      <path d="M5.5 12v8h13v-8M10 20v-4.5h4V20" />
    </svg>
  );
}

function IconeLoupe() {
  return (
    <svg className="icone" viewBox="0 0 24 24" aria-hidden="true">
      <circle cx="11" cy="11" r="6.5" />
      <path d="m16 16 4 4" />
    </svg>
  );
}

export function Erreur({ children }: { children: ReactNode }) {
  return (
    <div className="bandeau-erreur" role="alert">
      <IconeAlerte className="icone-inline" />
      <span>{children}</span>
    </div>
  );
}

function Image({ src, alt, grande }: { src?: string; alt: string; grande?: boolean }) {
  if (!src) {
    return (
      <div className={grande ? 'photo-vide grande' : 'photo-vide'} aria-hidden="true">
        <IconeSac />
      </div>
    );
  }
  // Dimensions annoncées : la grille ne saute pas quand les images arrivent
  // une à une sur un réseau lent.
  return <img src={src} alt={alt} loading="lazy" decoding="async" width={400} height={400} />;
}

function useCharge<T>(chemin: string | null): { donnees?: T; erreur?: string; recharger: () => void } {
  const [etat, setEtat] = useState<{ donnees?: T; erreur?: string }>({});
  const [n, setN] = useState(0);
  useEffect(() => {
    if (!chemin) return;
    let vivant = true;
    setEtat({});
    appel<T>(chemin)
      .then((d) => vivant && setEtat({ donnees: d }))
      .catch((e: Error) => vivant && setEtat({ erreur: e.message }));
    return () => {
      vivant = false;
    };
  }, [chemin, n]);
  return { ...etat, recharger: () => setN((x) => x + 1) };
}

function Chargement() {
  return (
    <div className="grille-articles" aria-busy="true">
      {[0, 1, 2, 3].map((i) => (
        <div key={i} className="carte-article">
          <div className="squelette" style={{ aspectRatio: '1', borderRadius: 14 }} />
          <div className="squelette squelette-ligne" style={{ width: '70%', marginTop: 10 }} />
        </div>
      ))}
    </div>
  );
}

function GrilleArticles({ articles }: { articles: ArticleResume[] }) {
  return (
    <div className="grille-articles cascade">
      {articles.map((a) => (
        <a key={a.id} className={a.disponible ? 'carte-article' : 'carte-article epuise'} href={`#/a/${a.id}`}>
          <Image src={urlImage(a.vignette)} alt={a.nom} />
          <span className="article-nom">{a.nom}</span>
          <span className="article-prix">{fcfa(a.prix)}</span>
          {!a.disponible && <span className="badge">Épuisé</span>}
        </a>
      ))}
    </div>
  );
}

// ---------- Accueil ----------

export function Accueil() {
  const { donnees: boutiques, erreur, recharger } = useCharge<Boutique[]>('/api/boutiques');
  const [q, setQ] = useState('');
  const [resultats, setResultats] = useState<ArticleResume[] | null>(null);
  const [erreurRecherche, setErreurRecherche] = useState('');

  // Recherche différée : une requête par pause de frappe, pas par touche —
  // chaque requête coûte des données à l'acheteur.
  useEffect(() => {
    const t = q.trim();
    if (t.length < 2) {
      setResultats(null);
      return;
    }
    const h = setTimeout(() => {
      appel<ArticleResume[]>('/api/recherche?q=' + encodeURIComponent(t))
        .then((r) => {
          setResultats(r);
          setErreurRecherche('');
        })
        .catch((e: Error) => setErreurRecherche(e.message));
    }, 450);
    return () => clearTimeout(h);
  }, [q]);

  return (
    <>
      <header className="heros heros-marche">
        <div className="marque">
          <img src={logo} alt="Toolé" width="56" height="56" />
          <span className="eyebrow">Toolé · Marché</span>
        </div>
        <h1>Les boutiques du quartier, livrées chez vous.</h1>
        <p className="sous">Paiement à la livraison. Un livreur Toolé vous apporte votre commande.</p>
        <label className="recherche">
          <IconeLoupe />
          <span className="sr-only">Rechercher un article</span>
          <input
            type="search"
            placeholder="Pagne, savon, téléphone…"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            maxLength={60}
          />
        </label>
      </header>

      <main className="contenu">
        {erreurRecherche && <Erreur>{erreurRecherche}</Erreur>}
        {resultats ? (
          <section>
            <h2 className="titre-section">
              {resultats.length ? `${resultats.length} article${resultats.length > 1 ? 's' : ''}` : 'Aucun article trouvé'}
            </h2>
            <GrilleArticles articles={resultats} />
          </section>
        ) : (
          <section>
            <h2 className="titre-section">Boutiques</h2>
            {erreur && (
              <Erreur>
                {erreur} <button className="discret" onClick={recharger}>Réessayer</button>
              </Erreur>
            )}
            {!boutiques && !erreur && <Chargement />}
            {boutiques?.length === 0 && <p className="muet">Aucune boutique ouverte pour le moment.</p>}
            <div className="liste-boutiques cascade">
              {boutiques?.map((b) => (
                <a key={b.id} className="carte-boutique" href={`#/b/${b.id}`}>
                  <div className="logo-boutique">
                    {b.logo ? <img src={urlImage(b.logo)} alt="" width={64} height={64} loading="lazy" /> : <IconeBoutique />}
                  </div>
                  <div>
                    <h3>{b.nom}</h3>
                    {b.description && <p className="muet ligne-2">{b.description}</p>}
                    <span className="meta">
                      {b.nb_articles} article{b.nb_articles > 1 ? 's' : ''}
                      {b.zone && ` · ${b.zone}`}
                    </span>
                  </div>
                </a>
              ))}
            </div>
          </section>
        )}
      </main>
    </>
  );
}

// ---------- Boutique ----------

export function PageBoutique({ id }: { id: string }) {
  const { donnees, erreur } = useCharge<{ boutique: Boutique; articles: ArticleResume[] }>(`/api/boutiques/${id}`);
  return (
    <>
      <header className="heros heros-boutique">
        <a className="retour" href="#/">← Boutiques</a>
        {donnees ? (
          <div className="entete-boutique">
            <div className="logo-boutique grand">
              {donnees.boutique.logo ? <img src={urlImage(donnees.boutique.logo)} alt="" width={84} height={84} /> : <IconeBoutique />}
            </div>
            <div>
              <span className="eyebrow">Boutique{donnees.boutique.zone && ` · ${donnees.boutique.zone}`}</span>
              <h1>{donnees.boutique.nom}</h1>
              {donnees.boutique.description && <p className="sous">{donnees.boutique.description}</p>}
            </div>
          </div>
        ) : (
          <div className="squelette" style={{ height: 60, width: '70%', opacity: 0.3 }} />
        )}
      </header>
      <main className="contenu">
        {erreur && <Erreur>{erreur}</Erreur>}
        {!donnees && !erreur && <Chargement />}
        {donnees &&
          (donnees.articles.length ? (
            <GrilleArticles articles={donnees.articles} />
          ) : (
            <p className="muet">Cette boutique n'a pas encore d'article.</p>
          ))}
      </main>
    </>
  );
}

// ---------- Article ----------

function Quantite({ valeur, onChange, min = 0 }: { valeur: number; onChange: (n: number) => void; min?: number }) {
  return (
    <div className="quantite" role="group" aria-label="Quantité">
      <button type="button" className="icone-ronde" onClick={() => onChange(Math.max(min, valeur - 1))} aria-label="Retirer un">−</button>
      <span aria-live="polite">{valeur}</span>
      <button type="button" className="icone-ronde" onClick={() => onChange(Math.min(99, valeur + 1))} aria-label="Ajouter un">+</button>
    </div>
  );
}

export function PageArticle({ id }: { id: string }) {
  const { donnees: a, erreur } = useCharge<ArticleDetail>(`/api/articles/${id}`);
  const p = usePanier();
  const [q, setQ] = useState(1);
  const [conflit, setConflit] = useState(false);
  const [ajoute, setAjoute] = useState(false);

  if (erreur)
    return (
      <main className="contenu">
        <a className="retour sombre" href="#/">← Accueil</a>
        <Erreur>{erreur}</Erreur>
      </main>
    );
  if (!a) return <main className="contenu"><Chargement /></main>;

  const ligne = { articleId: a.id, nom: a.nom, prix: a.prix, vignette: a.photos[0]?.replace(/\.jpg$/, '_v.jpg') };
  const ajouter = () => {
    if (!panier.ajouter(a.boutique, ligne, q)) {
      setConflit(true);
      return;
    }
    setAjoute(true);
  };

  return (
    <main className="contenu page-article">
      <a className="retour sombre" href={`#/b/${a.boutique.id}`}>← {a.boutique.nom}</a>
      <div className="galerie" tabIndex={0} aria-label="Photos de l'article">
        {a.photos.length ? (
          a.photos.map((src, i) => (
            <img key={src} src={urlImage(src)} alt={`${a.nom}, photo ${i + 1}`} width={1024} height={1024} loading={i ? 'lazy' : 'eager'} />
          ))
        ) : (
          <Image alt={a.nom} grande />
        )}
      </div>
      {a.photos.length > 1 && <p className="meta centre">{a.photos.length} photos · glissez pour voir</p>}

      <h1 className="titre-article">{a.nom}</h1>
      <p className="prix-article">{fcfa(a.prix)}</p>
      {a.description && <p className="description">{a.description}</p>}

      {!a.disponible ? (
        <div className="bandeau-info">Cet article est épuisé pour le moment.</div>
      ) : conflit ? (
        <div className="carte fiche-action">
          <p>
            Votre panier contient déjà des articles de <strong>{p?.boutiqueNom}</strong>. Une commande ne part que d'une seule boutique.
          </p>
          <div className="rangee">
            <button className="contour" onClick={() => aller('panier')}>Voir mon panier</button>
            <button
              onClick={() => {
                panier.vider();
                panier.ajouter(a.boutique, ligne, q);
                setConflit(false);
                setAjoute(true);
              }}
            >
              Vider et ajouter
            </button>
          </div>
        </div>
      ) : ajoute ? (
        <div className="carte fiche-action apparition">
          <p><IconeCheck className="icone-inline" /> Ajouté au panier</p>
          <div className="rangee">
            <button className="contour" onClick={() => aller(`b/${a.boutique.id}`)}>Continuer</button>
            <button onClick={() => aller('panier')}>Voir le panier</button>
          </div>
        </div>
      ) : (
        <div className="barre-ajout">
          <Quantite valeur={q} onChange={setQ} min={1} />
          <button className="large" onClick={ajouter}>Ajouter · {fcfa(a.prix * q)}</button>
        </div>
      )}
    </main>
  );
}

// ---------- Panier et commande ----------

export function PagePanier() {
  const p = usePanier();
  const { donnees: quartiers } = useCharge<Quartier[]>('/api/quartiers');
  const memo = coordonnees.lire();
  const [nom, setNom] = useState(memo.nom ?? '');
  const [telephone, setTelephone] = useState(memo.telephone ?? '');
  const [adresse, setAdresse] = useState(memo.adresse ?? '');
  const [repere, setRepere] = useState(memo.repere ?? '');
  const [quartierId, setQuartierId] = useState(memo.quartierId ?? '');
  const [note, setNote] = useState('');
  const [position, setPosition] = useState<{ lat: number; lon: number } | null>(null);
  const [etatGps, setEtatGps] = useState('');
  const [devis, setDevis] = useState<Totaux | null>(null);
  const [erreurDevis, setErreurDevis] = useState('');
  const [erreur, setErreur] = useState('');
  const [envoi, setEnvoi] = useState(false);
  const piege = useRef<HTMLInputElement>(null);

  const lignes = p?.lignes.map((l) => ({ article_id: l.articleId, quantite: l.quantite })) ?? [];
  const localisation = position
    ? { latitude: position.lat, longitude: position.lon }
    : quartierId
      ? { quartier_id: quartierId }
      : null;
  const cleDevis = JSON.stringify([lignes, localisation]);

  // Le total affiché est celui du serveur : prix en base + frais du barème
  // de livraison. Jamais un calcul fait ici.
  useEffect(() => {
    const corps = JSON.parse(cleDevis) as [unknown[], object | null];
    if (!corps[0].length || !corps[1]) {
      setDevis(null);
      return;
    }
    let vivant = true;
    const h = setTimeout(() => {
      appel<Totaux>('/api/panier/devis', { methode: 'POST', corps: { lignes: corps[0], ...corps[1] } })
        .then((t) => {
          if (!vivant) return;
          setDevis(t);
          setErreurDevis('');
        })
        .catch((e: Error) => {
          if (!vivant) return;
          setDevis(null);
          setErreurDevis(e.message);
        });
    }, 300);
    return () => {
      vivant = false;
      clearTimeout(h);
    };
  }, [cleDevis]);

  if (!p) {
    return (
      <main className="contenu">
        <div className="etat-vide">
          <div className="illus"><IconeSac /></div>
          <h2>Votre panier est vide</h2>
          <p className="muet">Parcourez les boutiques et ajoutez ce qui vous plaît.</p>
          <button onClick={() => aller('')}>Voir les boutiques</button>
        </div>
      </main>
    );
  }

  const localiser = () => {
    if (!navigator.geolocation) {
      setEtatGps('Position indisponible sur cet appareil : choisissez votre quartier.');
      return;
    }
    setEtatGps('Recherche de votre position…');
    navigator.geolocation.getCurrentPosition(
      (pos) => {
        setPosition({ lat: pos.coords.latitude, lon: pos.coords.longitude });
        setEtatGps('Position enregistrée : le livreur viendra au bon endroit.');
      },
      () => setEtatGps('Position refusée ou introuvable : choisissez votre quartier.'),
      { enableHighAccuracy: true, timeout: 12000, maximumAge: 60000 },
    );
  };

  const commander = async (e: FormEvent) => {
    e.preventDefault();
    if (!devis) return;
    setErreur('');
    setEnvoi(true);
    try {
      const r = await appel<{ code: string; jeton_suivi: string; totaux: Totaux }>('/api/commandes', {
        methode: 'POST',
        corps: {
          lignes, ...localisation, nom, telephone, adresse, repere, note,
          total_attendu: devis.total,
          site_web: piege.current?.value ?? '',
        },
      });
      coordonnees.ecrire({ nom, telephone, adresse, repere, quartierId });
      mesCommandes.ajouter({ code: r.code, jeton: r.jeton_suivi, boutique: p.boutiqueNom, total: r.totaux.total, le: new Date().toISOString() });
      panier.vider();
      aller(`suivi/${r.jeton_suivi}`);
    } catch (err) {
      if (err instanceof ErreurApi && err.statut === 409 && err.corps.totaux) {
        setDevis(err.corps.totaux as Totaux);
        setErreur("Le total a changé depuis l'affichage. Vérifiez le nouveau montant, puis confirmez.");
      } else {
        setErreur((err as Error).message);
      }
    } finally {
      setEnvoi(false);
    }
  };

  return (
    <main className="contenu">
      <h1 className="titre-page">Mon panier</h1>
      <p className="meta">Boutique · {p.boutiqueNom}</p>

      <ul className="lignes-panier">
        {p.lignes.map((l) => (
          <li key={l.articleId}>
            <div className="mini-photo">{l.vignette ? <img src={urlImage(l.vignette)} alt="" width={56} height={56} /> : <IconeSac />}</div>
            <div className="ligne-texte">
              <strong>{l.nom}</strong>
              <span className="meta">{fcfa(l.prix)}</span>
            </div>
            <Quantite valeur={l.quantite} onChange={(n) => panier.quantite(l.articleId, n)} />
          </li>
        ))}
      </ul>

      <form className="carte formulaire" onSubmit={commander}>
        <h2>Livraison</h2>
        <label>
          Votre nom
          <input required minLength={2} maxLength={120} value={nom} onChange={(e) => setNom(e.target.value)} autoComplete="name" />
        </label>
        <label>
          Téléphone
          <input required type="tel" inputMode="tel" placeholder="70 00 00 00" value={telephone} onChange={(e) => setTelephone(e.target.value)} autoComplete="tel" />
          <span className="aide">Pour que le livreur vous joigne. Votre numéro ne lui est jamais montré.</span>
        </label>
        <label>
          Quartier
          <select value={quartierId} onChange={(e) => setQuartierId(e.target.value)} required={!position}>
            <option value="">Choisir…</option>
            {quartiers?.map((q) => <option key={q.id} value={q.id}>{q.nom}</option>)}
          </select>
        </label>
        <button type="button" className="contour" onClick={localiser}>
          <IconeMoto className="icone-inline" /> {position ? 'Position partagée' : 'Utiliser ma position (facultatif)'}
        </button>
        {etatGps && <p className="aide" aria-live="polite">{etatGps}</p>}
        <label>
          Adresse
          <input required minLength={3} maxLength={300} placeholder="Rue, secteur, couleur du portail…" value={adresse} onChange={(e) => setAdresse(e.target.value)} />
        </label>
        <label>
          Point de repère
          <input maxLength={300} placeholder="Derrière la pharmacie, près de la mosquée…" value={repere} onChange={(e) => setRepere(e.target.value)} />
        </label>
        <label>
          Note pour le livreur (facultatif)
          <input maxLength={500} value={note} onChange={(e) => setNote(e.target.value)} />
        </label>
        {/* Champ piège : hors écran et hors tabulation, rempli seulement par les robots. */}
        <input ref={piege} name="site_web" tabIndex={-1} autoComplete="off" className="piege" aria-hidden="true" defaultValue="" />

        <div className="recap" aria-live="polite">
          {devis ? (
            <>
              <div><span>Articles</span><span>{fcfa(devis.sous_total)}</span></div>
              <div><span>Livraison</span><span>{fcfa(devis.frais_livraison)}</span></div>
              <div className="total"><span>Total à payer à la livraison</span><span>{fcfa(devis.total)}</span></div>
            </>
          ) : erreurDevis ? (
            <Erreur>{erreurDevis}</Erreur>
          ) : (
            <p className="muet">Choisissez votre quartier pour voir le prix de la livraison.</p>
          )}
        </div>
        {erreur && <Erreur>{erreur}</Erreur>}
        <button type="submit" className="large" disabled={!devis || envoi}>
          {envoi ? 'Envoi…' : devis ? `Commander · ${fcfa(devis.total)}` : 'Commander'}
        </button>
        <p className="aide centre">Paiement à la livraison, à la remise du colis.</p>
      </form>
    </main>
  );
}

// ---------- Suivi ----------

const ETAPES: { cle: string[]; libelle: string }[] = [
  { cle: ['recue', 'a_verifier'], libelle: 'Commande reçue' },
  { cle: ['en_attente'], libelle: "Confirmée, livreur en cours d'attribution" },
  { cle: ['assignee'], libelle: 'Le livreur va à la boutique' },
  { cle: ['recuperee'], libelle: 'Colis récupéré' },
  { cle: ['en_route'], libelle: 'En route vers vous' },
  { cle: ['livree'], libelle: 'Livrée' },
];

export function PageSuivi({ jeton }: { jeton: string }) {
  const [v, setV] = useState<VueSuivi | null>(null);
  const [erreur, setErreur] = useState('');

  useEffect(() => {
    let vivant = true;
    const charger = () =>
      appel<VueSuivi>(`/api/suivi/${jeton}`)
        .then((d) => {
          if (!vivant) return;
          setV(d);
          setErreur('');
        })
        .catch((e: Error) => vivant && setErreur(e.message));
    charger();
    // 20 s, comme le reste de Toolé : chaque requête coûte des données.
    const t = setInterval(() => {
      if (document.visibilityState === 'visible') charger();
    }, 20000);
    return () => {
      vivant = false;
      clearInterval(t);
    };
  }, [jeton]);

  if (!v) return <main className="contenu">{erreur ? <Erreur>{erreur}</Erreur> : <Chargement />}</main>;

  const close = v.statut === 'annulee' || v.statut === 'echec_livraison';
  const iCourant = ETAPES.findIndex((e) => e.cle.includes(v.statut));
  const partager = () => {
    const url = lienPublic(`suivi/${jeton}`);
    const texte = `Ma commande Toolé ${v.code} : ${url}`;
    if (navigator.share) navigator.share({ title: 'Ma commande Toolé', text: texte, url }).catch(() => {});
    else window.open('https://wa.me/?text=' + encodeURIComponent(texte), '_blank', 'noopener');
  };

  return (
    <>
      <header className="heros">
        <span className="eyebrow">Commande · {v.boutique}</span>
        <h1 className="mono-grand">{v.code}</h1>
        <p className="sous">
          {close
            ? v.statut === 'annulee'
              ? 'Cette commande a été annulée.'
              : "La livraison n'a pas pu aboutir. La boutique vous recontactera."
            : v.statut === 'livree'
              ? 'Livrée. Merci pour votre commande !'
              : 'Gardez cette page : elle se met à jour toute seule.'}
        </p>
        {v.url_suivi_direct && (
          <a className="bouton-lien" href={v.url_suivi_direct} target="_blank" rel="noopener noreferrer">
            <IconeMoto className="icone-inline" /> Suivre le livreur en direct
          </a>
        )}
      </header>
      <main className="contenu">
        {erreur && <Erreur>Mise à jour impossible : {erreur}</Erreur>}
        {!close && (
          <section className="carte">
            <ol className="etapes">
              {ETAPES.map((e, i) => (
                <li key={e.libelle} className={`etape-ligne ${i < iCourant ? 'faite' : i === iCourant ? 'courante' : 'a-venir'}`}>
                  <span className="etape-pastille">
                    {i < iCourant || (i === iCourant && v.statut === 'livree') ? <IconeCheck className="etape-icone" /> : null}
                  </span>
                  <span className="etape-libelle">{e.libelle}</span>
                </li>
              ))}
            </ol>
          </section>
        )}
        <section className="carte">
          <h2>Détail</h2>
          <ul className="recap-lignes">
            {v.lignes.map((l) => (
              <li key={l.nom}>
                <span>{l.quantite} × {l.nom}</span>
                <span>{fcfa(l.prix_unitaire * l.quantite)}</span>
              </li>
            ))}
          </ul>
          <div className="recap">
            <div><span>Articles</span><span>{fcfa(v.sous_total)}</span></div>
            <div><span>Livraison{v.quartier && ` · ${v.quartier}`}</span><span>{fcfa(v.frais_livraison)}</span></div>
            <div className="total"><span>À payer {v.paiement}</span><span>{fcfa(v.total)}</span></div>
          </div>
          {v.numero_livraison && <p className="meta">Livraison n° {v.numero_livraison}</p>}
        </section>
        <button className="contour large" onClick={partager}>Partager le suivi</button>
      </main>
    </>
  );
}

// ---------- Mes commandes ----------

export function PageCommandes() {
  const liste = mesCommandes.lire();
  const [code, setCode] = useState('');
  const [tel, setTel] = useState('');
  const [erreur, setErreur] = useState('');

  const retrouver = async (e: FormEvent) => {
    e.preventDefault();
    setErreur('');
    try {
      const r = await appel<{ jeton_suivi: string }>('/api/suivi/retrouver', { methode: 'POST', corps: { code, telephone: tel } });
      aller(`suivi/${r.jeton_suivi}`);
    } catch (err) {
      setErreur((err as Error).message);
    }
  };

  return (
    <main className="contenu">
      <h1 className="titre-page">Mes commandes</h1>
      {liste.length ? (
        <ul className="liste-commandes cascade">
          {liste.map((c) => (
            <li key={c.jeton}>
              <a href={`#/suivi/${c.jeton}`}>
                <IconeColis className="icone-inline" />
                <span>
                  <strong>{c.code}</strong> · {c.boutique}
                  <br />
                  <span className="meta">{new Date(c.le).toLocaleDateString('fr-FR', { day: 'numeric', month: 'long' })}</span>
                </span>
                <span className="prix-liste">{fcfa(c.total)}</span>
              </a>
            </li>
          ))}
        </ul>
      ) : (
        <p className="muet">Aucune commande passée depuis ce téléphone.</p>
      )}
      <form className="carte formulaire" onSubmit={retrouver}>
        <h2>Retrouver une commande</h2>
        <label>
          Code de commande
          <input required placeholder="TL-1042" value={code} onChange={(e) => setCode(e.target.value)} />
        </label>
        <label>
          Téléphone utilisé
          <input required type="tel" inputMode="tel" value={tel} onChange={(e) => setTel(e.target.value)} />
        </label>
        {erreur && <Erreur>{erreur}</Erreur>}
        <button type="submit">Retrouver</button>
      </form>
    </main>
  );
}
