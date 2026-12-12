// Boutiques, une boutique, un article : le catalogue public.
import { useEffect, useState } from 'react';
import { FlatList, Image, Pressable, ScrollView, Text, TextInput, useWindowDimensions, View } from 'react-native';

import { appel, urlImage, type ArticleDetail, type ArticleResume, type Boutique } from '../api';
import { Badge, Bouton, Chargement, Erreur, Photo, Quantite, useCharge } from '../composants';
import { IconeBoutique, IconeCheck, IconeLoupe, IconeRetour } from '../icones';
import { ajouter, vignetteDe } from '../logique/panier';
import { fcfa } from '../logique/format';
import { useNav } from '../navigation';
import { ecrirePanier, lirePanier, usePanier } from '../stockage';
import { couleurs, styles } from '../theme';

function Retour({ libelle, surVert }: { libelle: string; surVert?: boolean }) {
  const { retour } = useNav();
  const c = surVert ? couleurs.or : couleurs.orTexte;
  return (
    <Pressable accessibilityRole="button" onPress={retour} hitSlop={12} style={{ flexDirection: 'row', alignItems: 'center', gap: 2, marginBottom: 10 }}>
      <IconeRetour taille={20} couleur={c} />
      <Text style={{ color: c, fontWeight: '800', fontSize: 15 }}>{libelle}</Text>
    </Pressable>
  );
}

function GrilleArticles({ articles, entete }: { articles: ArticleResume[]; entete?: React.ReactElement }) {
  const { aller } = useNav();
  const { width } = useWindowDimensions();
  const cote = (width - 16 * 2 - 12) / 2;
  return (
    <FlatList
      data={articles}
      keyExtractor={(a) => a.id}
      numColumns={2}
      ListHeaderComponent={entete}
      columnWrapperStyle={{ gap: 12, paddingHorizontal: 16 }}
      contentContainerStyle={{ paddingBottom: 24 }}
      renderItem={({ item: a }) => (
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={`${a.nom}, ${fcfa(a.prix)}${a.disponible ? '' : ', épuisé'}`}
          onPress={() => aller({ nom: 'article', id: a.id })}
          style={({ pressed }) => ({ width: cote, marginBottom: 16, opacity: a.disponible ? (pressed ? 0.8 : 1) : 0.55 })}
        >
          <Photo uri={urlImage(a.vignette)} taille="100%" rayon={18} />
          <Text style={{ fontSize: 15, fontWeight: '700', color: couleurs.texte, marginTop: 8 }} numberOfLines={2}>{a.nom}</Text>
          <Text style={{ fontSize: 15, fontWeight: '800', color: couleurs.texte, marginTop: 2 }}>{fcfa(a.prix)}</Text>
          {!a.disponible && <Badge texte="Épuisé" />}
        </Pressable>
      )}
    />
  );
}

// ---------- Accueil ----------

export function Accueil() {
  const { aller } = useNav();
  const { donnees: boutiques, erreur, recharger } = useCharge<Boutique[]>('/api/boutiques');
  const [q, setQ] = useState('');
  const [resultats, setResultats] = useState<ArticleResume[] | null>(null);
  const [erreurRecherche, setErreurRecherche] = useState('');

  // Une requête par pause de frappe, pas par touche : chaque requête coûte
  // des données à l'acheteur.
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

  const entete = (
    <View>
      <View style={styles.heros}>
        <View style={{ flexDirection: 'row', alignItems: 'center', gap: 12 }}>
          <Image source={require('../../assets/logo-toole.png')} style={{ width: 48, height: 48, borderRadius: 12 }} accessibilityLabel="Toolé" />
          <Text style={styles.eyebrow}>Toolé · Marché</Text>
        </View>
        <Text style={styles.herosTitre} accessibilityRole="header">Les boutiques du quartier, livrées chez vous.</Text>
        <Text style={styles.herosSous}>Paiement à la livraison. Un livreur Toolé vous apporte votre commande.</Text>
        <View style={{ flexDirection: 'row', alignItems: 'center', gap: 8, backgroundColor: couleurs.creme, borderRadius: 14, paddingHorizontal: 14, marginTop: 16 }}>
          <IconeLoupe taille={20} couleur={couleurs.texteMuet} />
          <TextInput
            value={q}
            onChangeText={setQ}
            placeholder="Pagne, savon, téléphone…"
            placeholderTextColor={couleurs.texteMuet}
            maxLength={60}
            returnKeyType="search"
            accessibilityLabel="Rechercher un article"
            style={{ flex: 1, paddingVertical: 12, fontSize: 16, color: couleurs.texte }}
          />
        </View>
      </View>
      <View style={{ padding: 16, paddingBottom: 4 }}>
        {erreurRecherche ? <Erreur>{erreurRecherche}</Erreur> : null}
        <Text style={styles.titreSection} accessibilityRole="header">
          {resultats
            ? resultats.length
              ? `${resultats.length} article${resultats.length > 1 ? 's' : ''}`
              : 'Aucun article trouvé'
            : 'Boutiques'}
        </Text>
      </View>
    </View>
  );

  if (resultats) return <GrilleArticles articles={resultats} entete={entete} />;

  return (
    <ScrollView keyboardShouldPersistTaps="handled" contentContainerStyle={{ paddingBottom: 24 }}>
      {entete}
      <View style={{ paddingHorizontal: 16 }}>
        {erreur ? <Erreur onReessayer={recharger}>{erreur}</Erreur> : null}
        {!boutiques && !erreur ? <Chargement /> : null}
        {boutiques?.length === 0 ? <Text style={styles.muet}>Aucune boutique ouverte pour le moment.</Text> : null}
        {boutiques?.map((b) => (
          <Pressable
            key={b.id}
            accessibilityRole="button"
            onPress={() => aller({ nom: 'boutique', id: b.id })}
            style={({ pressed }) => [styles.carte, { flexDirection: 'row', gap: 14, alignItems: 'center', opacity: pressed ? 0.85 : 1 }]}
          >
            <View style={{ width: 64, height: 64, borderRadius: 16, backgroundColor: couleurs.vert, alignItems: 'center', justifyContent: 'center', overflow: 'hidden' }}>
              {b.logo ? <Image source={{ uri: urlImage(b.logo) }} style={{ width: 64, height: 64 }} /> : <IconeBoutique couleur={couleurs.or} />}
            </View>
            <View style={{ flex: 1 }}>
              <Text style={{ fontSize: 18, fontWeight: '800', color: couleurs.texte }}>{b.nom}</Text>
              {b.description ? <Text style={styles.muet} numberOfLines={2}>{b.description}</Text> : null}
              <Text style={[styles.meta, { marginTop: 4 }]}>
                {b.nb_articles} article{b.nb_articles > 1 ? 's' : ''}{b.zone ? ` · ${b.zone}` : ''}
              </Text>
            </View>
          </Pressable>
        ))}
      </View>
    </ScrollView>
  );
}

// ---------- Boutique ----------

export function EcranBoutique({ id }: { id: string }) {
  const { donnees, erreur, recharger } = useCharge<{ boutique: Boutique; articles: ArticleResume[] }>(`/api/boutiques/${id}`);
  const entete = (
    <View style={{ marginBottom: 16 }}>
      <View style={styles.heros}>
        <Retour libelle="Boutiques" surVert />
        {donnees ? (
          <View style={{ flexDirection: 'row', gap: 14, alignItems: 'center' }}>
            <View style={{ width: 72, height: 72, borderRadius: 18, borderWidth: 1, borderColor: couleurs.vert3, alignItems: 'center', justifyContent: 'center', overflow: 'hidden' }}>
              {donnees.boutique.logo
                ? <Image source={{ uri: urlImage(donnees.boutique.logo) }} style={{ width: 72, height: 72 }} />
                : <IconeBoutique couleur={couleurs.or} taille={28} />}
            </View>
            <View style={{ flex: 1 }}>
              <Text style={styles.eyebrow}>Boutique{donnees.boutique.zone ? ` · ${donnees.boutique.zone}` : ''}</Text>
              <Text style={[styles.herosTitre, { marginTop: 4 }]} accessibilityRole="header">{donnees.boutique.nom}</Text>
              {donnees.boutique.description ? <Text style={styles.herosSous}>{donnees.boutique.description}</Text> : null}
            </View>
          </View>
        ) : null}
      </View>
      <View style={{ paddingHorizontal: 16 }}>
        {erreur ? <Erreur onReessayer={recharger}>{erreur}</Erreur> : null}
        {!donnees && !erreur ? <Chargement /> : null}
        {donnees && !donnees.articles.length ? <Text style={styles.muet}>Cette boutique n'a pas encore d'article.</Text> : null}
      </View>
    </View>
  );
  return <GrilleArticles articles={donnees?.articles ?? []} entete={entete} />;
}

// ---------- Article ----------

export function EcranArticle({ id }: { id: string }) {
  const { aller, basculer } = useNav();
  const { width } = useWindowDimensions();
  const { donnees: a, erreur, recharger } = useCharge<ArticleDetail>(`/api/articles/${id}`);
  const p = usePanier();
  const [q, setQ] = useState(1);
  const [conflit, setConflit] = useState(false);
  const [ajoute, setAjoute] = useState(false);

  if (erreur) {
    return (
      <View style={styles.contenu}>
        <Retour libelle="Retour" />
        <Erreur onReessayer={recharger}>{erreur}</Erreur>
      </View>
    );
  }
  if (!a) return <Chargement />;

  const ligne = { articleId: a.id, nom: a.nom, prix: a.prix, vignette: vignetteDe(a.photos[0]) };
  const ajouterAuPanier = () => {
    const r = ajouter(lirePanier(), a.boutique, ligne, q);
    if (r.conflit) {
      setConflit(true);
      return;
    }
    ecrirePanier(r.panier);
    setAjoute(true);
  };

  return (
    <ScrollView contentContainerStyle={{ paddingBottom: 32 }}>
      <View style={{ padding: 16, paddingBottom: 8 }}>
        <Retour libelle={a.boutique.nom} />
      </View>
      <ScrollView
        horizontal
        pagingEnabled
        showsHorizontalScrollIndicator={false}
        accessibilityLabel="Photos de l'article"
      >
        {(a.photos.length ? a.photos : [undefined]).map((src, i) => (
          <View key={src ?? i} style={{ width, paddingHorizontal: 16 }}>
            <Photo uri={urlImage(src)} taille="100%" rayon={22} />
          </View>
        ))}
      </ScrollView>
      {a.photos.length > 1 ? <Text style={[styles.meta, { textAlign: 'center', marginTop: 8 }]}>{a.photos.length} photos · glissez pour voir</Text> : null}

      <View style={{ padding: 16 }}>
        <Text style={{ fontSize: 24, fontWeight: '800', color: couleurs.texte }} accessibilityRole="header">{a.nom}</Text>
        <Text style={{ fontSize: 22, fontWeight: '800', color: couleurs.texte, marginTop: 6 }}>{fcfa(a.prix)}</Text>
        {a.description ? <Text style={[styles.muet, { fontSize: 16, lineHeight: 23, marginTop: 10 }]}>{a.description}</Text> : null}

        <View style={{ marginTop: 20 }}>
          {!a.disponible ? (
            <View style={styles.carte}><Text style={styles.muet}>Cet article est épuisé pour le moment.</Text></View>
          ) : conflit ? (
            <View style={styles.carte}>
              <Text style={{ fontSize: 15, lineHeight: 21, color: couleurs.texte }}>
                Votre panier contient déjà des articles de <Text style={{ fontWeight: '800' }}>{p?.boutiqueNom}</Text>. Une commande ne part que d'une seule boutique.
              </Text>
              <View style={[styles.rangee, { marginTop: 14 }]}>
                <Bouton titre="Voir mon panier" variante="contour" style={{ flex: 1 }} onPress={() => basculer('panier')} />
                <Bouton
                  titre="Vider et ajouter"
                  style={{ flex: 1 }}
                  onPress={() => {
                    ecrirePanier(ajouter(null, a.boutique, ligne, q).panier);
                    setConflit(false);
                    setAjoute(true);
                  }}
                />
              </View>
            </View>
          ) : ajoute ? (
            <View style={styles.carte}>
              <View style={{ flexDirection: 'row', alignItems: 'center', gap: 8 }}>
                <IconeCheck couleur={couleurs.succes} />
                <Text style={{ fontSize: 16, fontWeight: '700', color: couleurs.succes }} accessibilityLiveRegion="polite">Ajouté au panier</Text>
              </View>
              <View style={[styles.rangee, { marginTop: 14 }]}>
                <Bouton titre="Continuer" variante="contour" style={{ flex: 1 }} onPress={() => aller({ nom: 'boutique', id: a.boutique.id })} />
                <Bouton titre="Voir le panier" style={{ flex: 1 }} onPress={() => basculer('panier')} />
              </View>
            </View>
          ) : (
            <View style={[styles.carte, { flexDirection: 'row', alignItems: 'center', gap: 12 }]}>
              <Quantite valeur={q} onChange={setQ} min={1} />
              <Bouton titre={`Ajouter · ${fcfa(a.prix * q)}`} style={{ flex: 1 }} onPress={ajouterAuPanier} />
            </View>
          )}
        </View>
      </View>
    </ScrollView>
  );
}
