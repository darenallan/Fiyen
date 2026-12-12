// Panier — module pur, sans téléphone.   cd marketplace/mobile && npm test
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  ajouter, changerQuantite, lignesPourServeur, nombreArticles, normaliser, vignetteDe, QUANTITE_MAX,
} from '../src/logique/panier.ts';

const unimall = { id: 'b1', nom: 'Unimall' };
const autre = { id: 'b2', nom: 'Autre' };
const tondeuse = { articleId: 'a1', nom: 'Tondeuse', prix: 9500 };
const rasoir = { articleId: 'a2', nom: 'Rasoir', prix: 4200 };

test('premier ajout : le panier prend la boutique de l’article', () => {
  const { panier, conflit } = ajouter(null, unimall, tondeuse, 2);
  assert.equal(conflit, false);
  assert.equal(panier.boutiqueNom, 'Unimall');
  assert.equal(nombreArticles(panier), 2);
});

test('un article déjà présent cumule sa quantité, sans dépasser 99', () => {
  let p = ajouter(null, unimall, tondeuse, 60).panier;
  p = ajouter(p, unimall, tondeuse, 60).panier;
  assert.equal(p.lignes.length, 1);
  assert.equal(p.lignes[0].quantite, QUANTITE_MAX);
});

test('un article d’une autre boutique est refusé, panier inchangé', () => {
  const p = ajouter(null, unimall, tondeuse).panier;
  const r = ajouter(p, autre, rasoir);
  assert.equal(r.conflit, true);
  assert.deepEqual(r.panier, p);
});

test('quantités absurdes ramenées dans les bornes', () => {
  assert.equal(ajouter(null, unimall, tondeuse, 0).panier.lignes[0].quantite, 1);
  assert.equal(ajouter(null, unimall, tondeuse, 2.7).panier.lignes[0].quantite, 2);
});

test('quantité à 0 : la ligne part ; dernière ligne : plus de panier', () => {
  let p = ajouter(null, unimall, tondeuse).panier;
  p = ajouter(p, unimall, rasoir).panier;
  p = changerQuantite(p, 'a1', 0);
  assert.deepEqual(p.lignes.map((l) => l.articleId), ['a2']);
  assert.equal(changerQuantite(p, 'a2', 0), null);
});

test('le serveur ne reçoit jamais de prix', () => {
  const p = ajouter(null, unimall, tondeuse, 3).panier;
  assert.deepEqual(lignesPourServeur(p), [{ article_id: 'a1', quantite: 3 }]);
  assert.deepEqual(lignesPourServeur(null), []);
});

test('un panier stocké abîmé ou vide est ignoré', () => {
  assert.equal(normaliser({ boutiqueId: 'b1', boutiqueNom: 'x', lignes: [] }), null);
  assert.equal(normaliser({ boutiqueId: 'b1', boutiqueNom: 'x' }), null);
});

test('vignette déduite de la photo pleine taille', () => {
  assert.equal(vignetteDe('/uploads/abc.jpg'), '/uploads/abc_v.jpg');
  assert.equal(vignetteDe(undefined), undefined);
});
