import { StatusBar } from 'expo-status-bar';
import { useEffect, useRef, useState } from 'react';
import { AppState, BackHandler, Pressable, Text, View } from 'react-native';
import { SafeAreaProvider, SafeAreaView } from 'react-native-safe-area-context';

import { Accueil, EcranArticle, EcranBoutique } from './src/ecrans/Catalogue';
import { EcranCommandes, EcranSuivi } from './src/ecrans/Commandes';
import { EcranPanier, envoiCommande } from './src/ecrans/Panier';
import { IconeBoutique, IconeListe, IconeSac } from './src/icones';
import { nombreArticles } from './src/logique/panier';
import { peutAppliquer } from './src/logique/misesAJour';
import { appliquerMiseAJourPrete, chercherMiseAJour } from './src/misesAJour';
import { FournisseurNavigation, useNav, type Onglet } from './src/navigation';
import { chargerPanier, usePanier } from './src/stockage';
import { couleurs } from './src/theme';

/** Navigation basse : l'onglet actif a la couleur ET un trait, jamais la
 *  couleur seule ; le nombre d'articles du panier est dit aux lecteurs d'écran. */
function NavBas() {
  const { onglet, basculer } = useNav();
  const n = nombreArticles(usePanier());
  const onglets: { cle: Onglet; libelle: string; Icone: typeof IconeBoutique }[] = [
    { cle: 'boutiques', libelle: 'Boutiques', Icone: IconeBoutique },
    { cle: 'panier', libelle: 'Panier', Icone: IconeSac },
    { cle: 'commandes', libelle: 'Commandes', Icone: IconeListe },
  ];
  return (
    <View style={{ flexDirection: 'row', backgroundColor: couleurs.vert, borderTopLeftRadius: 22, borderTopRightRadius: 22, paddingTop: 6 }} accessibilityRole="tablist">
      {onglets.map(({ cle, libelle, Icone }) => {
        const actif = cle === onglet;
        const c = actif ? couleurs.or : couleurs.texteSurVertMuet;
        return (
          <Pressable
            key={cle}
            accessibilityRole="tab"
            accessibilityState={{ selected: actif }}
            accessibilityLabel={cle === 'panier' && n > 0 ? `${libelle}, ${n} article${n > 1 ? 's' : ''}` : libelle}
            onPress={() => basculer(cle)}
            style={{ flex: 1, alignItems: 'center', paddingVertical: 8, minHeight: 56 }}
          >
            <View style={{ width: 28, height: 3, borderRadius: 2, backgroundColor: actif ? couleurs.or : 'transparent', marginBottom: 6 }} />
            <View>
              <Icone couleur={c} />
              {cle === 'panier' && n > 0 ? (
                <View style={{ position: 'absolute', top: -6, right: -12, minWidth: 20, height: 20, borderRadius: 10, backgroundColor: couleurs.rust, alignItems: 'center', justifyContent: 'center', paddingHorizontal: 4 }}>
                  <Text style={{ color: '#FFFFFF', fontSize: 11, fontWeight: '800' }}>{n}</Text>
                </View>
              ) : null}
            </View>
            <Text style={{ color: c, fontSize: 12, fontWeight: actif ? '800' : '600', marginTop: 4 }}>{libelle}</Text>
          </Pressable>
        );
      })}
    </View>
  );
}

function Ecran() {
  const { route, retour } = useNav();
  const routeRef = useRef(route);
  routeRef.current = route;

  // Bouton retour d'Android : dépiler avant de quitter.
  useEffect(() => {
    const s = BackHandler.addEventListener('hardwareBackPress', () => retour());
    return () => s.remove();
  }, [retour]);

  // Mises à jour à distance : vérifier au premier plan, appliquer quand
  // l'acheteur n'est pas en train de commander.
  useEffect(() => {
    void chercherMiseAJour();
    const a = AppState.addEventListener('change', (e) => {
      if (e !== 'active') return;
      void chercherMiseAJour();
      if (peutAppliquer({ ecran: routeRef.current.nom, envoiEnCours: envoiCommande.enCours })) void appliquerMiseAJourPrete();
    });
    return () => a.remove();
  }, []);

  switch (route.nom) {
    case 'accueil':
      return <Accueil />;
    case 'boutique':
      return <EcranBoutique key={route.id} id={route.id} />;
    case 'article':
      return <EcranArticle key={route.id} id={route.id} />;
    case 'panier':
      return <EcranPanier />;
    case 'commandes':
      return <EcranCommandes />;
    case 'suivi':
      return <EcranSuivi key={route.jeton} jeton={route.jeton} />;
  }
}

export default function App() {
  const [pret, setPret] = useState(false);
  useEffect(() => {
    void chargerPanier().finally(() => setPret(true));
  }, []);

  return (
    <SafeAreaProvider>
      <StatusBar style="light" />
      <SafeAreaView style={{ flex: 1, backgroundColor: couleurs.vert }} edges={['top']}>
        <View style={{ flex: 1, backgroundColor: couleurs.creme }}>
          {pret ? (
            <FournisseurNavigation>
              <View style={{ flex: 1 }}>
                <Ecran />
              </View>
              <SafeAreaView edges={['bottom']} style={{ backgroundColor: couleurs.vert }}>
                <NavBas />
              </SafeAreaView>
            </FournisseurNavigation>
          ) : null}
        </View>
      </SafeAreaView>
    </SafeAreaProvider>
  );
}
