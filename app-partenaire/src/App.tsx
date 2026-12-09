import { lazy, Suspense, useEffect, useState } from 'react';
import {
  api,
  assurerJetonFrais,
  deconnexionServeur,
  decodeRole,
  getToken,
  setOnUnauthorized,
  setToken,
  type Commande,
  type Partenaire,
  type RolePartenaire,
} from './api';
import { Login } from './Login';
import { AccueilPublic } from './AccueilPublic';
import { codeCompagnieCourant } from './lienCompagnie';
import { EcranCommandes } from './EcranCommandes';
import { EcranCommander } from './EcranCommander';
// Le suivi embarque Leaflet : chargé à la première ouverture d'une commande,
// pas au démarrage de l'application.
const EcranSuivi = lazy(() => import('./EcranSuivi').then((m) => ({ default: m.EcranSuivi })));
import { EcranRecu } from './EcranRecu';
import { EcranProfil } from './EcranProfil';
import { NavBas, type Onglet } from './composants/NavBas';
import { Annonces } from './composants/Annonces';
import { useEvenements } from './useEvenements';

/**
 * Espace des entreprises clientes.
 *
 * Trois onglets, alignés sur ce qu'un partenaire fait réellement : suivre ses
 * livraisons, en commander une, gérer son compte. Pas d'onglet « Explorer » ni
 * « Panier » — il n'y a ni catalogue ni commerce dans ce produit.
 */

type Vue =
  | { nom: 'liste' }
  | { nom: 'commander' }
  | { nom: 'suivi'; id: string }
  | { nom: 'recu'; id: string };

function roleCourant(): RolePartenaire {
  const jeton = getToken();
  const role = jeton ? decodeRole(jeton) : null;
  return role === 'collaborateur' ? 'collaborateur' : 'partenaire';
}

function App() {
  const [connecte, setConnecte] = useState(() => getToken() !== null);
  const [onglet, setOnglet] = useState<Onglet>('commandes');
  const [vue, setVue] = useState<Vue>({ nom: 'liste' });
  const [role, setRole] = useState<RolePartenaire>(roleCourant);
  // Compteur de rechargement : un evenement l'incremente, ce qui fait
  // rejouer les listes sans que le hook connaisse leur contenu.
  const [version, setVersion] = useState(0);
  // Code de la compagnie du lien ouvert par un particulier. Sans lui, c'est
  // l'écran de connexion des entreprises, comme avant.
  const [codeCompagnie] = useState(codeCompagnieCourant);
  const [versConnexion, setVersConnexion] = useState(false);

  useEffect(() => {
    setOnUnauthorized(() => {
      setToken(null);
      setConnecte(false);
    });
  }, []);

  // Renouvellement proactif : au démarrage, toutes les 5 minutes, et au retour
  // au premier plan. Une WebSocket porte son jeton dans l'URL du handshake et
  // ne peut pas le rattraper après coup.
  useEffect(() => {
    if (!connecte) return;

    let actif = true;
    const verifier = async () => {
      const ok = await assurerJetonFrais();
      if (actif && !ok && getToken() === null) setConnecte(false);
    };

    void verifier();
    const timer = window.setInterval(verifier, 5 * 60 * 1000);
    // Un téléphone en veille gèle les minuteries : revenir sur l'onglet doit
    // relancer la vérification plutôt qu'attendre le prochain tour.
    document.addEventListener('visibilitychange', verifier);

    return () => {
      actif = false;
      clearInterval(timer);
      document.removeEventListener('visibilitychange', verifier);
    };
  }, [connecte]);

  function seConnecter() {
    setRole(roleCourant());
    setConnecte(true);
    setOnglet('commandes');
    setVue({ nom: 'liste' });
  }

  /** Inscription d'un particulier : il est venu pour commander, on y va. */
  function inscrit() {
    seConnecter();
    setVue({ nom: 'commander' });
  }

  function deconnecter() {
    void deconnexionServeur();
    setToken(null);
    setConnecte(false);
  }

  function commandeEnvoyee(commande: Commande) {
    // On enchaîne directement sur le suivi : ce que le partenaire veut savoir
    // juste après avoir commandé, c'est son numéro de course et où en est le
    // colis — pas revenir à une liste.
    setVue({ nom: 'suivi', id: commande.id });
    setOnglet('commandes');
  }

  if (!connecte) {
    if (codeCompagnie && !versConnexion) {
      return (
        <AccueilPublic
          code={codeCompagnie}
          onConnecte={inscrit}
          onDejaUnCompte={() => setVersConnexion(true)}
        />
      );
    }
    return (
      <Login
        onConnecte={seConnecter}
        onRetour={codeCompagnie ? () => setVersConnexion(false) : undefined}
      />
    );
  }

  return <EspacePartenaire
    role={role}
    onglet={onglet}
    setOnglet={setOnglet}
    vue={vue}
    setVue={setVue}
    version={version}
    onEvenement={() => setVersion((v) => v + 1)}
    onDeconnexion={deconnecter}
    onEnvoyee={commandeEnvoyee}
  />;
}

/**
 * Separe du composant racine pour que le hook d'evenements ne s'execute
 * qu'une fois connecte : ouvrir la socket sans jeton la ferait echouer en
 * boucle avec un backoff qui grandit pour rien.
 */
function EspacePartenaire({
  role, onglet, setOnglet, vue, setVue, version, onEvenement, onDeconnexion, onEnvoyee,
}: {
  role: RolePartenaire;
  onglet: Onglet;
  setOnglet: (o: Onglet) => void;
  vue: Vue;
  setVue: (v: Vue) => void;
  version: number;
  onEvenement: () => void;
  onDeconnexion: () => void;
  onEnvoyee: (c: Commande) => void;
}) {
  const { annonces, ecarter } = useEvenements(onEvenement);

  // Fiche de l'entreprise : sert à pré-remplir le point de retrait, qui est
  // presque toujours la boutique elle-même. Une panne de lecture ne bloque
  // rien, le champ reste simplement vide.
  const [fiche, setFiche] = useState<Partenaire | null>(null);
  useEffect(() => {
    api.monPartenaire().then(setFiche).catch(() => setFiche(null));
  }, []);
  // Un particulier n'a pas de boutique : son nom n'est pas une adresse de
  // retrait, et il n'a ni équipe ni réglages d'entreprise.
  const particulier = fiche?.type === 'particulier';

  return (
    <>
      {onglet === 'commandes' && vue.nom === 'liste' && (
        <EcranCommandes
          particulier={particulier}
          version={version}
          onOuvrir={(id) => setVue({ nom: 'suivi', id })}
          onCommander={() => setVue({ nom: 'commander' })}
        />
      )}

      {onglet === 'commandes' && vue.nom === 'commander' && (
        <EcranCommander
          adresseParDefaut={particulier ? '' : (fiche?.nom ?? '')}
          repereParDefaut={particulier ? '' : (fiche?.repere ?? '')}
          prixParKg={fiche?.prix_par_kg}
          onEnvoyee={onEnvoyee}
        />
      )}

      {onglet === 'commandes' && vue.nom === 'suivi' && (
        <Suspense fallback={<p className="attenue" style={{ padding: 24 }}>Chargement du suivi…</p>}>
          <EcranSuivi
            version={version}
            commandeID={vue.id}
            onRetour={() => setVue({ nom: 'liste' })}
            onRecu={() => setVue({ nom: 'recu', id: vue.id })}
          />
        </Suspense>
      )}

      {onglet === 'commandes' && vue.nom === 'recu' && (
        <EcranRecu commandeID={vue.id} onRetour={() => setVue({ nom: 'suivi', id: vue.id })} />
      )}

      {onglet === 'profil' && <EcranProfil role={role} particulier={particulier} onDeconnexion={onDeconnexion} />}

      <Annonces annonces={annonces} onEcarter={ecarter} />

      <NavBas
        actif={onglet}
        onChange={(o) => {
          setOnglet(o);
          if (o === 'commandes') setVue({ nom: 'liste' });
          if (o === 'commander') {
            setOnglet('commandes');
            setVue({ nom: 'commander' });
          }
        }}
      />
    </>
  );
}

export default App;
