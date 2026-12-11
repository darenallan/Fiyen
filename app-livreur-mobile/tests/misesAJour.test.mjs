// Règles des mises à jour à distance — module pur, sans téléphone.
//
//   cd app-livreur-mobile && npm test
//
// Ce qui est vérifié : quand interroger le serveur, et quand recharger l'app.
// Ce qui ne l'est pas : le téléchargement réel, qui exige une build EAS sur un
// appareil.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { doitVerifier, peutAppliquer, INTERVALLE_VERIFICATION_MS } from '../src/misesAJourLogique.ts';

const T0 = 1_800_000_000_000;

test('première vérification : toujours', () => {
  assert.equal(doitVerifier(null, T0), true);
});

test('moins d’une demi-heure après la précédente : non', () => {
  assert.equal(doitVerifier(T0, T0 + INTERVALLE_VERIFICATION_MS - 1), false);
});

test('une demi-heure après : oui', () => {
  assert.equal(doitVerifier(T0, T0 + INTERVALLE_VERIFICATION_MS), true);
});

test('horloge revenue en arrière : on vérifie plutôt que de bloquer', () => {
  assert.equal(doitVerifier(T0, T0 - 60_000), true);
});

test('pas connecté : on peut recharger', () => {
  assert.equal(peutAppliquer({ connecte: false }), true);
});

test('hors service : on peut recharger', () => {
  assert.equal(peutAppliquer({ connecte: true, statut: 'offline' }), true);
});

test('en service ou en course : jamais', () => {
  assert.equal(peutAppliquer({ connecte: true, statut: 'dispo' }), false);
  assert.equal(peutAppliquer({ connecte: true, statut: 'en_course' }), false);
});

test('session pas encore relue, ou statut inconnu : on attend', () => {
  assert.equal(peutAppliquer({ connecte: null }), false);
  assert.equal(peutAppliquer({ connecte: true, statut: null }), false);
  assert.equal(peutAppliquer({ connecte: true }), false);
});
