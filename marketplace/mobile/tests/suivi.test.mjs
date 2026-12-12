import { test } from 'node:test';
import assert from 'node:assert/strict';
import { ETAPES, etatEtape, etapeCourante, estClose, suiviTermine } from '../src/logique/suivi.ts';
import { fcfa, dateCourte } from '../src/logique/format.ts';

test('chaque statut de livraison tombe sur une étape', () => {
  for (const s of ['recue', 'a_verifier', 'en_attente', 'assignee', 'recuperee', 'en_route', 'livree']) {
    assert.ok(etapeCourante(s) >= 0, s);
  }
  assert.equal(etapeCourante('annulee'), -1);
});

test('étapes passées faites, étape en cours signalée, livrée entièrement faite', () => {
  const etats = ETAPES.map((_, i) => etatEtape(i, 'recuperee'));
  assert.deepEqual(etats, ['faite', 'faite', 'faite', 'courante', 'a-venir', 'a-venir']);
  assert.ok(ETAPES.every((_, i) => etatEtape(i, 'livree') === 'faite'));
});

test('le suivi s’arrête quand plus rien ne peut bouger', () => {
  assert.equal(suiviTermine('livree'), true);
  assert.equal(suiviTermine('annulee'), true);
  assert.equal(suiviTermine('en_route'), false);
  assert.equal(estClose('echec_livraison'), true);
});

test('montants en FCFA, espaces insécables', () => {
  assert.equal(fcfa(357000), '357 000 FCFA');
  assert.equal(fcfa(800), '800 FCFA');
  assert.equal(fcfa(1500), '1 500 FCFA');
});

test('date courte lisible, et vide si illisible', () => {
  assert.equal(dateCourte('2026-12-11T10:00:00'), '11 décembre');
  assert.equal(dateCourte('n’importe quoi'), '');
});
