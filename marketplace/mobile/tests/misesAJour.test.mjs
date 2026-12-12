import { test } from 'node:test';
import assert from 'node:assert/strict';
import { doitVerifier, peutAppliquer, INTERVALLE_VERIFICATION_MS } from '../src/logique/misesAJour.ts';

const T0 = 1_800_000_000_000;

test('vérification : la première, puis au plus une par intervalle', () => {
  assert.equal(doitVerifier(null, T0), true);
  assert.equal(doitVerifier(T0, T0 + 1000), false);
  assert.equal(doitVerifier(T0, T0 + INTERVALLE_VERIFICATION_MS), true);
});

test('une horloge revenue en arrière ne bloque pas', () => {
  assert.equal(doitVerifier(T0, T0 - 60_000), true);
});

test('jamais de rechargement pendant une commande ni sur le panier', () => {
  assert.equal(peutAppliquer({ ecran: 'panier', envoiEnCours: false }), false);
  assert.equal(peutAppliquer({ ecran: 'suivi', envoiEnCours: true }), false);
  assert.equal(peutAppliquer({ ecran: 'accueil', envoiEnCours: false }), true);
});
