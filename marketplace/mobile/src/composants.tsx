// Briques d'interface communes aux écrans.
import { type ReactNode, useEffect, useState } from 'react';
import { ActivityIndicator, Image, Pressable, Text, View, type StyleProp, type ViewStyle } from 'react-native';

import { appel } from './api';
import { couleurs, styles } from './theme';

/** Charge une ressource de l'API ; `chemin` nul = ne rien charger. */
export function useCharge<T>(chemin: string | null): { donnees?: T; erreur?: string; recharger: () => void } {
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

type Variante = 'plein' | 'contour' | 'discret';

export function Bouton({
  titre, onPress, variante = 'plein', desactive, style, surVert,
}: {
  titre: string;
  onPress: () => void;
  variante?: Variante;
  desactive?: boolean;
  style?: StyleProp<ViewStyle>;
  surVert?: boolean;
}) {
  const fond = variante === 'plein' ? couleurs.or : 'transparent';
  const texte = variante === 'plein' ? couleurs.vert : surVert ? couleurs.texteSurVert : couleurs.texte;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ disabled: !!desactive }}
      disabled={desactive}
      onPress={onPress}
      style={({ pressed }) => [
        {
          backgroundColor: fond,
          borderRadius: 14,
          minHeight: 52,
          paddingHorizontal: 18,
          alignItems: 'center',
          justifyContent: 'center',
          borderWidth: variante === 'contour' ? 1.5 : 0,
          borderColor: surVert ? couleurs.vert3 : couleurs.creme2,
          opacity: desactive ? 0.45 : pressed ? 0.85 : 1,
          transform: [{ scale: pressed ? 0.98 : 1 }],
        },
        style,
      ]}
    >
      <Text style={{ color: texte, fontSize: 16, fontWeight: '800' }}>{titre}</Text>
    </Pressable>
  );
}

/** Erreur : icône + texte, jamais la couleur seule. */
export function Erreur({ children, onReessayer }: { children: ReactNode; onReessayer?: () => void }) {
  return (
    <View
      accessibilityRole="alert"
      style={{ flexDirection: 'row', gap: 8, backgroundColor: '#FBE6DC', borderRadius: 12, padding: 12, marginVertical: 8, alignItems: 'center' }}
    >
      <Text style={{ color: couleurs.danger, fontWeight: '800' }}>!</Text>
      <Text style={{ color: couleurs.danger, flex: 1, fontSize: 14 }}>{children}</Text>
      {onReessayer && (
        <Pressable accessibilityRole="button" onPress={onReessayer} hitSlop={10}>
          <Text style={{ color: couleurs.danger, fontWeight: '800', textDecorationLine: 'underline' }}>Réessayer</Text>
        </Pressable>
      )}
    </View>
  );
}

export function Chargement() {
  return (
    <View style={{ padding: 32, alignItems: 'center' }} accessibilityLabel="Chargement">
      <ActivityIndicator color={couleurs.vert} />
    </View>
  );
}

export function Quantite({ valeur, onChange, min = 0 }: { valeur: number; onChange: (n: number) => void; min?: number }) {
  const rond = {
    width: 44, height: 44, borderRadius: 22, backgroundColor: couleurs.creme2, alignItems: 'center' as const, justifyContent: 'center' as const,
  };
  return (
    <View style={{ flexDirection: 'row', alignItems: 'center', gap: 10 }} accessibilityLabel="Quantité">
      <Pressable accessibilityRole="button" accessibilityLabel="Retirer un" style={rond} onPress={() => onChange(Math.max(min, valeur - 1))}>
        <Text style={{ fontSize: 22, fontWeight: '800', color: couleurs.vert }}>−</Text>
      </Pressable>
      <Text style={{ minWidth: 24, textAlign: 'center', fontSize: 17, fontWeight: '700', color: couleurs.texte }} accessibilityLiveRegion="polite">
        {valeur}
      </Text>
      <Pressable accessibilityRole="button" accessibilityLabel="Ajouter un" style={rond} onPress={() => onChange(Math.min(99, valeur + 1))}>
        <Text style={{ fontSize: 22, fontWeight: '800', color: couleurs.vert }}>+</Text>
      </Pressable>
    </View>
  );
}

/** Photo carrée, avec un fond crème tant qu'elle charge ou si elle manque. */
export function Photo({ uri, taille, rayon = 14 }: { uri?: string; taille: number | '100%'; rayon?: number }) {
  return (
    <View style={{ width: taille, aspectRatio: 1, borderRadius: rayon, overflow: 'hidden', backgroundColor: couleurs.creme2 }}>
      {uri ? <Image source={{ uri }} style={{ width: '100%', height: '100%' }} resizeMode="cover" accessibilityIgnoresInvertColors /> : null}
    </View>
  );
}

export function Badge({ texte }: { texte: string }) {
  return (
    <View style={{ alignSelf: 'flex-start', backgroundColor: couleurs.creme2, borderRadius: 999, paddingHorizontal: 10, paddingVertical: 3 }}>
      <Text style={[styles.meta, { color: couleurs.texte }]}>{texte}</Text>
    </View>
  );
}
