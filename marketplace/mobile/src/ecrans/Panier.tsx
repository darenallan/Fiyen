// Panier et commande. Le total affiché est toujours celui du serveur (prix en
// base + frais du barème de livraison), jamais un calcul fait ici.
import * as Location from 'expo-location';
import { useEffect, useMemo, useState } from 'react';
import { KeyboardAvoidingView, Platform, Pressable, ScrollView, Text, TextInput, View } from 'react-native';

import { appel, ErreurApi, urlImage, type Quartier, type Totaux } from '../api';
import { Bouton, Erreur, Photo, Quantite, useCharge } from '../composants';
import { IconeMoto, IconeSac } from '../icones';
import { changerQuantite, lignesPourServeur } from '../logique/panier';
import { fcfa } from '../logique/format';
import { useNav } from '../navigation';
import { coordonnees, ecrirePanier, mesCommandes, usePanier } from '../stockage';
import { couleurs, styles } from '../theme';

/** Signalé à App : pas de rechargement (mise à jour) pendant un envoi. */
export const envoiCommande = { enCours: false };

function Champ(props: {
  libelle: string;
  valeur: string;
  onChange: (v: string) => void;
  aide?: string;
  max: number;
  placeholder?: string;
  clavier?: 'phone-pad' | 'default';
  autoComplete?: 'name' | 'tel';
}) {
  return (
    <View>
      <Text style={styles.libelle}>{props.libelle}</Text>
      <TextInput
        style={styles.champ}
        value={props.valeur}
        onChangeText={props.onChange}
        maxLength={props.max}
        placeholder={props.placeholder}
        placeholderTextColor={couleurs.texteMuet}
        keyboardType={props.clavier ?? 'default'}
        autoComplete={props.autoComplete}
        accessibilityLabel={props.libelle}
      />
      {props.aide ? <Text style={styles.aide}>{props.aide}</Text> : null}
    </View>
  );
}

export function EcranPanier() {
  const { basculer } = useNav();
  const p = usePanier();
  const { donnees: quartiers } = useCharge<Quartier[]>(p ? '/api/quartiers' : null);
  const [nom, setNom] = useState('');
  const [telephone, setTelephone] = useState('');
  const [adresse, setAdresse] = useState('');
  const [repere, setRepere] = useState('');
  const [quartierId, setQuartierId] = useState('');
  const [note, setNote] = useState('');
  const [position, setPosition] = useState<{ lat: number; lon: number } | null>(null);
  const [etatGps, setEtatGps] = useState('');
  const [devis, setDevis] = useState<Totaux | null>(null);
  const [erreurDevis, setErreurDevis] = useState('');
  const [erreur, setErreur] = useState('');
  const [envoi, setEnvoi] = useState(false);

  // Coordonnées de la dernière commande, pour ne pas tout ressaisir.
  useEffect(() => {
    coordonnees.lire().then((c) => {
      setNom((v) => v || c.nom || '');
      setTelephone((v) => v || c.telephone || '');
      setAdresse((v) => v || c.adresse || '');
      setRepere((v) => v || c.repere || '');
      setQuartierId((v) => v || c.quartierId || '');
    });
  }, []);

  const lignes = useMemo(() => lignesPourServeur(p), [p]);
  const localisation = position
    ? { latitude: position.lat, longitude: position.lon }
    : quartierId
      ? { quartier_id: quartierId }
      : null;
  const cleDevis = JSON.stringify([lignes, localisation]);

  useEffect(() => {
    const [l, loc] = JSON.parse(cleDevis) as [unknown[], object | null];
    if (!l.length || !loc) {
      setDevis(null);
      return;
    }
    let vivant = true;
    const h = setTimeout(() => {
      appel<Totaux>('/api/panier/devis', { methode: 'POST', corps: { lignes: l, ...loc } })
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
      <View style={[styles.contenu, { alignItems: 'center', paddingTop: 64 }]}>
        <View style={{ width: 88, height: 88, borderRadius: 44, backgroundColor: couleurs.creme2, alignItems: 'center', justifyContent: 'center' }}>
          <IconeSac taille={40} couleur={couleurs.vert} />
        </View>
        <Text style={[styles.titreSection, { marginTop: 18 }]} accessibilityRole="header">Votre panier est vide</Text>
        <Text style={[styles.muet, { textAlign: 'center', marginBottom: 20 }]}>Parcourez les boutiques et ajoutez ce qui vous plaît.</Text>
        <Bouton titre="Voir les boutiques" onPress={() => basculer('boutiques')} />
      </View>
    );
  }

  const localiser = async () => {
    setEtatGps('Recherche de votre position…');
    try {
      const { status } = await Location.requestForegroundPermissionsAsync();
      if (status !== 'granted') {
        setEtatGps('Position refusée : choisissez votre quartier.');
        return;
      }
      const pos = await Location.getCurrentPositionAsync({ accuracy: Location.Accuracy.High });
      setPosition({ lat: pos.coords.latitude, lon: pos.coords.longitude });
      setEtatGps('Position enregistrée : le livreur viendra au bon endroit.');
    } catch {
      setEtatGps('Position introuvable : choisissez votre quartier.');
    }
  };

  const formulaireComplet = nom.trim().length >= 2 && telephone.trim().length >= 8 && adresse.trim().length >= 3;

  const commander = async () => {
    if (!devis || envoi) return;
    setErreur('');
    setEnvoi(true);
    envoiCommande.enCours = true;
    try {
      const r = await appel<{ code: string; jeton_suivi: string; totaux: Totaux }>('/api/commandes', {
        methode: 'POST',
        corps: {
          lignes, ...localisation, nom, telephone, adresse, repere, note,
          total_attendu: devis.total,
          site_web: '',
        },
      });
      await coordonnees.ecrire({ nom, telephone, adresse, repere, quartierId });
      await mesCommandes.ajouter({ code: r.code, jeton: r.jeton_suivi, boutique: p.boutiqueNom, total: r.totaux.total, le: new Date().toISOString() });
      ecrirePanier(null);
      basculer('commandes', { nom: 'suivi', jeton: r.jeton_suivi });
    } catch (err) {
      if (err instanceof ErreurApi && err.statut === 409 && err.corps.totaux) {
        setDevis(err.corps.totaux as Totaux);
        setErreur("Le total a changé depuis l'affichage. Vérifiez le nouveau montant, puis confirmez.");
      } else {
        setErreur((err as Error).message);
      }
    } finally {
      setEnvoi(false);
      envoiCommande.enCours = false;
    }
  };

  return (
    <KeyboardAvoidingView style={{ flex: 1 }} behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
      <ScrollView contentContainerStyle={styles.contenu} keyboardShouldPersistTaps="handled">
        <Text style={styles.titrePage} accessibilityRole="header">Mon panier</Text>
        <Text style={[styles.meta, { marginBottom: 12 }]}>Boutique · {p.boutiqueNom}</Text>

        {p.lignes.map((l) => (
          <View key={l.articleId} style={[styles.carte, { flexDirection: 'row', alignItems: 'center', gap: 12, padding: 12 }]}>
            <Photo uri={urlImage(l.vignette)} taille={56} rayon={12} />
            <View style={{ flex: 1 }}>
              <Text style={{ fontSize: 15, fontWeight: '700', color: couleurs.texte }} numberOfLines={2}>{l.nom}</Text>
              <Text style={styles.meta}>{fcfa(l.prix)}</Text>
            </View>
            <Quantite valeur={l.quantite} onChange={(n) => ecrirePanier(changerQuantite(p, l.articleId, n))} />
          </View>
        ))}

        <View style={[styles.carte, { marginTop: 6 }]}>
          <Text style={styles.titreSection} accessibilityRole="header">Livraison</Text>
          <Champ libelle="Votre nom" valeur={nom} onChange={setNom} max={120} autoComplete="name" />
          <Champ
            libelle="Téléphone"
            valeur={telephone}
            onChange={setTelephone}
            max={20}
            placeholder="70 00 00 00"
            clavier="phone-pad"
            autoComplete="tel"
            aide="Pour que le livreur vous joigne. Votre numéro ne lui est jamais montré."
          />

          <Text style={styles.libelle}>Quartier</Text>
          <View style={{ flexDirection: 'row', flexWrap: 'wrap', gap: 8, marginTop: 8 }} accessibilityRole="radiogroup">
            {quartiers?.map((q) => {
              const choisi = q.id === quartierId && !position;
              return (
                <Pressable
                  key={q.id}
                  accessibilityRole="radio"
                  accessibilityState={{ checked: choisi }}
                  onPress={() => {
                    setPosition(null);
                    setEtatGps('');
                    setQuartierId(q.id);
                  }}
                  style={{
                    paddingHorizontal: 14, paddingVertical: 10, borderRadius: 999, minHeight: 44, justifyContent: 'center',
                    backgroundColor: choisi ? couleurs.vert : couleurs.creme2,
                    borderWidth: choisi ? 2 : 0, borderColor: couleurs.or,
                  }}
                >
                  <Text style={{ color: choisi ? couleurs.texteSurVert : couleurs.texte, fontWeight: choisi ? '800' : '500' }}>{q.nom}</Text>
                </Pressable>
              );
            })}
          </View>
          <Pressable
            accessibilityRole="button"
            onPress={localiser}
            style={{ flexDirection: 'row', alignItems: 'center', gap: 8, marginTop: 12, minHeight: 48, borderRadius: 14, borderWidth: 1.5, borderColor: couleurs.creme2, paddingHorizontal: 14 }}
          >
            <IconeMoto taille={20} couleur={couleurs.vert} />
            <Text style={{ color: couleurs.texte, fontWeight: '700' }}>{position ? 'Position partagée' : 'Utiliser ma position (facultatif)'}</Text>
          </Pressable>
          {etatGps ? <Text style={styles.aide} accessibilityLiveRegion="polite">{etatGps}</Text> : null}

          <Champ libelle="Adresse" valeur={adresse} onChange={setAdresse} max={300} placeholder="Rue, secteur, couleur du portail…" />
          <Champ libelle="Point de repère" valeur={repere} onChange={setRepere} max={300} placeholder="Derrière la pharmacie, près de la mosquée…" />
          <Champ libelle="Note pour le livreur (facultatif)" valeur={note} onChange={setNote} max={500} />

          <View style={{ marginTop: 16, backgroundColor: couleurs.creme, borderRadius: 14, padding: 14 }} accessibilityLiveRegion="polite">
            {devis ? (
              <>
                <View style={styles.ligneRecap}><Text style={styles.muet}>Articles</Text><Text style={styles.muet}>{fcfa(devis.sous_total)}</Text></View>
                <View style={styles.ligneRecap}><Text style={styles.muet}>Livraison</Text><Text style={styles.muet}>{fcfa(devis.frais_livraison)}</Text></View>
                <View style={[styles.ligneRecap, { borderTopWidth: 1, borderTopColor: couleurs.creme2, marginTop: 6, paddingTop: 8 }]}>
                  <Text style={{ fontWeight: '800', color: couleurs.texte, flex: 1 }}>Total à payer à la livraison</Text>
                  <Text style={{ fontWeight: '800', color: couleurs.texte }}>{fcfa(devis.total)}</Text>
                </View>
              </>
            ) : erreurDevis ? (
              <Erreur>{erreurDevis}</Erreur>
            ) : (
              <Text style={styles.muet}>Choisissez votre quartier pour voir le prix de la livraison.</Text>
            )}
          </View>

          {erreur ? <Erreur>{erreur}</Erreur> : null}
          <Bouton
            titre={envoi ? 'Envoi…' : devis ? `Commander · ${fcfa(devis.total)}` : 'Commander'}
            desactive={!devis || envoi || !formulaireComplet}
            onPress={commander}
            style={{ marginTop: 14 }}
          />
          {!formulaireComplet && devis ? <Text style={[styles.aide, { textAlign: 'center' }]}>Indiquez votre nom, votre téléphone et votre adresse.</Text> : null}
          <Text style={[styles.aide, { textAlign: 'center' }]}>Paiement à la livraison, à la remise du colis.</Text>
        </View>
      </ScrollView>
    </KeyboardAvoidingView>
  );
}
