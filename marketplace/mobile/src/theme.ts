import { StyleSheet } from 'react-native';

/**
 * Charte Toolé (vert forêt & moutarde) — jetons recopiés de
 * app-client/src/index.css, la référence (voir CLAUDE.md « Système de
 * design »). Moutarde et rust : en SURFACE seulement ; comme texte sur crème,
 * passer par `orTexte` (4,82:1) — la moutarde brute n'y tient que 1,91:1.
 */
export const couleurs = {
  vert: '#16332A',
  vert2: '#1E4235',
  vert3: '#2C5646',
  creme: '#F5EFE1',
  creme2: '#EAE0C6',
  or: '#E0A526',
  orTexte: '#8A6114',
  rust: '#D9581F',
  rustTexte: '#F0834E',
  texte: '#16332A',
  texteMuet: '#55605A',
  texteSurVert: '#F5EFE1',
  texteSurVertMuet: '#A9BDB0',
  succes: '#3B6349',
  danger: '#A53F13',
  carte: '#FBF7EE',
};

export const styles = StyleSheet.create({
  ecran: { flex: 1, backgroundColor: couleurs.creme },
  contenu: { padding: 16, paddingBottom: 32 },
  heros: {
    backgroundColor: couleurs.vert,
    paddingHorizontal: 20,
    paddingTop: 18,
    paddingBottom: 24,
    borderBottomLeftRadius: 28,
    borderBottomRightRadius: 28,
    overflow: 'hidden',
  },
  eyebrow: {
    fontFamily: 'monospace',
    fontSize: 12,
    letterSpacing: 1.6,
    textTransform: 'uppercase',
    color: couleurs.or,
  },
  herosTitre: { fontSize: 26, lineHeight: 32, fontWeight: '800', color: couleurs.texteSurVert, marginTop: 8 },
  herosSous: { fontSize: 15, lineHeight: 21, color: couleurs.texteSurVertMuet, marginTop: 8 },
  titrePage: { fontSize: 24, fontWeight: '800', color: couleurs.texte, marginBottom: 4 },
  titreSection: { fontSize: 18, fontWeight: '800', color: couleurs.texte, marginBottom: 12, marginTop: 4 },
  muet: { fontSize: 14, lineHeight: 20, color: couleurs.texteMuet },
  meta: { fontFamily: 'monospace', fontSize: 12, color: couleurs.texteMuet },
  carte: {
    backgroundColor: couleurs.carte,
    borderColor: couleurs.creme2,
    borderWidth: 1,
    borderRadius: 18,
    padding: 16,
    marginBottom: 14,
  },
  libelle: { fontSize: 14, fontWeight: '600', color: couleurs.texte, marginTop: 12 },
  aide: { fontSize: 13, lineHeight: 18, color: couleurs.texteMuet, marginTop: 4 },
  champ: {
    borderColor: couleurs.creme2,
    borderWidth: 1,
    borderRadius: 12,
    paddingHorizontal: 14,
    paddingVertical: 12,
    fontSize: 16,
    color: couleurs.texte,
    backgroundColor: '#FFFDF8',
    marginTop: 6,
  },
  ligneRecap: { flexDirection: 'row', justifyContent: 'space-between', paddingVertical: 4 },
  rangee: { flexDirection: 'row', gap: 10 },
});
