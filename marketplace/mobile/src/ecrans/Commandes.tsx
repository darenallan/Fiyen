// Suivi d'une commande et liste des commandes passées sur ce téléphone.
import { useCallback, useEffect, useState } from 'react';
import { AppState, Linking, Pressable, ScrollView, Share, Text, TextInput, View } from 'react-native';

import { appel, type VueSuivi } from '../api';
import { Bouton, Chargement, Erreur } from '../composants';
import { lienSuivi } from '../config';
import { IconeCheck, IconeColis, IconeMoto } from '../icones';
import { dateCourte, fcfa } from '../logique/format';
import { ETAPES, estClose, etatEtape, phraseStatut, suiviTermine } from '../logique/suivi';
import { useNav } from '../navigation';
import { mesCommandes, type CommandeLocale } from '../stockage';
import { couleurs, styles } from '../theme';

/** 20 s, comme le reste de Toolé : chaque requête coûte des données. */
const RAFRAICHISSEMENT_MS = 20_000;

export function EcranSuivi({ jeton }: { jeton: string }) {
  const { retour } = useNav();
  const [v, setV] = useState<VueSuivi | null>(null);
  const [erreur, setErreur] = useState('');

  const charger = useCallback(
    () =>
      appel<VueSuivi>(`/api/suivi/${jeton}`)
        .then((d) => {
          setV(d);
          setErreur('');
        })
        .catch((e: Error) => setErreur(e.message)),
    [jeton],
  );

  useEffect(() => {
    void charger();
  }, [charger]);

  // On n'interroge que l'app au premier plan, et plus du tout une fois la
  // commande livrée ou close : plus rien ne bougera.
  const termine = v ? suiviTermine(v.statut) : false;
  useEffect(() => {
    if (termine) return;
    const t = setInterval(() => {
      if (AppState.currentState === 'active') void charger();
    }, RAFRAICHISSEMENT_MS);
    const a = AppState.addEventListener('change', (e) => {
      if (e === 'active') void charger();
    });
    return () => {
      clearInterval(t);
      a.remove();
    };
  }, [termine, charger]);

  if (!v) {
    return (
      <View style={styles.contenu}>
        {erreur ? <Erreur onReessayer={charger}>{erreur}</Erreur> : <Chargement />}
        {erreur ? <Bouton titre="Retour" variante="contour" onPress={retour} /> : null}
      </View>
    );
  }

  const partager = () => {
    const url = lienSuivi(jeton);
    void Share.share({ message: `Ma commande Toolé ${v.code} : ${url}` }).catch(() => {});
  };

  return (
    <ScrollView contentContainerStyle={{ paddingBottom: 32 }}>
      <View style={styles.heros}>
        <Text style={styles.eyebrow}>Commande · {v.boutique}</Text>
        <Text style={{ fontFamily: 'monospace', fontSize: 34, fontWeight: '700', color: couleurs.texteSurVert, marginTop: 6 }} accessibilityRole="header">
          {v.code}
        </Text>
        <Text style={styles.herosSous}>{phraseStatut(v.statut)}</Text>
        {v.url_suivi_direct ? (
          <Bouton
            titre="Suivre le livreur en direct"
            variante="contour"
            surVert
            style={{ marginTop: 14 }}
            onPress={() => void Linking.openURL(v.url_suivi_direct!)}
          />
        ) : null}
      </View>
      <View style={styles.contenu}>
        {erreur ? <Erreur>Mise à jour impossible : {erreur}</Erreur> : null}
        {!estClose(v.statut) && (
          <View style={styles.carte}>
            {ETAPES.map((e, i) => {
              const etat = etatEtape(i, v.statut);
              return (
                <View key={e.libelle} style={{ flexDirection: 'row', alignItems: 'center', gap: 12, paddingVertical: 8 }}>
                  <View
                    style={{
                      width: 26, height: 26, borderRadius: 13, alignItems: 'center', justifyContent: 'center',
                      backgroundColor: etat === 'a-venir' ? couleurs.creme2 : couleurs.or,
                      borderWidth: etat === 'courante' ? 4 : 0, borderColor: '#F3D99A',
                    }}
                  >
                    {etat === 'faite' ? <IconeCheck taille={15} couleur={couleurs.vert} /> : null}
                  </View>
                  <Text
                    style={{ flex: 1, fontSize: 15, color: etat === 'a-venir' ? couleurs.texteMuet : couleurs.texte, fontWeight: etat === 'courante' ? '800' : '500' }}
                    accessibilityLabel={`${e.libelle}${etat === 'faite' ? ', fait' : etat === 'courante' ? ', en cours' : ''}`}
                  >
                    {e.libelle}
                  </Text>
                </View>
              );
            })}
          </View>
        )}
        <View style={styles.carte}>
          <Text style={styles.titreSection} accessibilityRole="header">Détail</Text>
          {v.lignes.map((l) => (
            <View key={l.nom} style={[styles.ligneRecap, { gap: 12 }]}>
              <Text style={[styles.muet, { flex: 1, color: couleurs.texte }]}>{l.quantite} × {l.nom}</Text>
              <Text style={[styles.muet, { color: couleurs.texte }]}>{fcfa(l.prix_unitaire * l.quantite)}</Text>
            </View>
          ))}
          <View style={{ borderTopWidth: 1, borderTopColor: couleurs.creme2, marginTop: 8, paddingTop: 8 }}>
            <View style={styles.ligneRecap}><Text style={styles.muet}>Articles</Text><Text style={styles.muet}>{fcfa(v.sous_total)}</Text></View>
            <View style={styles.ligneRecap}><Text style={styles.muet}>Livraison{v.quartier ? ` · ${v.quartier}` : ''}</Text><Text style={styles.muet}>{fcfa(v.frais_livraison)}</Text></View>
            <View style={styles.ligneRecap}>
              <Text style={{ fontWeight: '800', color: couleurs.texte }}>À payer {v.paiement}</Text>
              <Text style={{ fontWeight: '800', color: couleurs.texte }}>{fcfa(v.total)}</Text>
            </View>
          </View>
          {v.numero_livraison ? <Text style={[styles.meta, { marginTop: 8 }]}>Livraison n° {v.numero_livraison}</Text> : null}
        </View>
        <Bouton titre="Partager le suivi" variante="contour" onPress={partager} />
      </View>
    </ScrollView>
  );
}

export function EcranCommandes() {
  const { aller, route } = useNav();
  const [liste, setListe] = useState<CommandeLocale[] | null>(null);
  const [code, setCode] = useState('');
  const [tel, setTel] = useState('');
  const [erreur, setErreur] = useState('');

  // Relue à chaque retour sur l'écran : une commande vient peut-être d'être passée.
  useEffect(() => {
    void mesCommandes.lire().then(setListe);
  }, [route]);

  const retrouver = async () => {
    setErreur('');
    try {
      const r = await appel<{ jeton_suivi: string }>('/api/suivi/retrouver', { methode: 'POST', corps: { code, telephone: tel } });
      aller({ nom: 'suivi', jeton: r.jeton_suivi });
    } catch (err) {
      setErreur((err as Error).message);
    }
  };

  return (
    <ScrollView contentContainerStyle={styles.contenu} keyboardShouldPersistTaps="handled">
      <Text style={[styles.titrePage, { marginBottom: 14 }]} accessibilityRole="header">Mes commandes</Text>
      {liste === null ? <Chargement /> : null}
      {liste?.length === 0 ? <Text style={[styles.muet, { marginBottom: 14 }]}>Aucune commande passée depuis ce téléphone.</Text> : null}
      {liste?.map((c) => (
        <Pressable
          key={c.jeton}
          accessibilityRole="button"
          onPress={() => aller({ nom: 'suivi', jeton: c.jeton })}
          style={({ pressed }) => [styles.carte, { flexDirection: 'row', alignItems: 'center', gap: 12, opacity: pressed ? 0.85 : 1 }]}
        >
          <IconeColis couleur={couleurs.vert} />
          <View style={{ flex: 1 }}>
            <Text style={{ fontWeight: '800', color: couleurs.texte }}>{c.code} · <Text style={{ fontWeight: '500' }}>{c.boutique}</Text></Text>
            <Text style={styles.meta}>{dateCourte(c.le)}</Text>
          </View>
          <Text style={{ fontWeight: '800', color: couleurs.texte }}>{fcfa(c.total)}</Text>
        </Pressable>
      ))}

      <View style={[styles.carte, { marginTop: 10 }]}>
        <Text style={styles.titreSection} accessibilityRole="header">Retrouver une commande</Text>
        <Text style={styles.libelle}>Code de commande</Text>
        <TextInput style={styles.champ} value={code} onChangeText={setCode} placeholder="TL-1042" placeholderTextColor={couleurs.texteMuet} autoCapitalize="characters" accessibilityLabel="Code de commande" />
        <Text style={styles.libelle}>Téléphone utilisé</Text>
        <TextInput style={styles.champ} value={tel} onChangeText={setTel} keyboardType="phone-pad" accessibilityLabel="Téléphone utilisé" />
        {erreur ? <Erreur>{erreur}</Erreur> : null}
        <Bouton titre="Retrouver" onPress={retrouver} desactive={!code.trim() || !tel.trim()} style={{ marginTop: 14 }} />
      </View>
      <View style={{ flexDirection: 'row', gap: 8, alignItems: 'center', marginTop: 4 }}>
        <IconeMoto taille={18} couleur={couleurs.texteMuet} />
        <Text style={[styles.aide, { flex: 1, marginTop: 0 }]}>Livraison par un livreur Toolé. Paiement à la remise du colis.</Text>
      </View>
    </ScrollView>
  );
}
