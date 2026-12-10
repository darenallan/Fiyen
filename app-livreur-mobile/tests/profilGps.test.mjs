// Profils GPS selon l'état du livreur — module pur, sans téléphone.
//
//   cd app-livreur-mobile && npm test
//
// Ce qui est vérifié : le choix du profil, et la contrainte qui lie
// l'intervalle de capture en attente à la présence côté serveur. Ce qui ne
// l'est pas : la consommation réelle de batterie, qui se mesure sur un
// téléphone (voir ESSAI-TERRAIN.md).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { profilPour, profilNomme, PROFIL_ATTENTE, PROFIL_COURSE } from '../src/profilGps.ts';

test('hors service : aucun suivi', () => {
  assert.equal(profilPour('offline'), null);
});

test('disponible : précision équilibrée ; en course : GPS haute précision', () => {
  assert.equal(profilPour('dispo').precision, 'equilibree');
  assert.equal(profilPour('en_course').precision, 'haute');
});

test('en course : capture dans la fourchette 3-5 s du cahier des charges', () => {
  assert.ok(PROFIL_COURSE.intervalleCaptureMs >= 3000 && PROFIL_COURSE.intervalleCaptureMs <= 5000);
});

// La présence expire après 30 s (POSITION_TTL_SECONDES) et tracking.ts force un
// envoi d'immobile au-delà de 20 s. La première capture après ces 20 s doit
// tomber avant 30 s, sinon le livreur disponible clignote « hors ligne ».
test('en attente : un immobile est retenu avant l’expiration de la présence', () => {
  const FORCAGE_MS = 20_000;
  const TTL_MS = 30_000;
  const premiereCaptureApresForcage =
    Math.ceil(FORCAGE_MS / PROFIL_ATTENTE.intervalleCaptureMs) * PROFIL_ATTENTE.intervalleCaptureMs;
  assert.ok(premiereCaptureApresForcage < TTL_MS, `retenue à ${premiereCaptureApresForcage} ms`);
});

test('le seuil de déplacement suit la précision', () => {
  assert.ok(PROFIL_ATTENTE.seuilDeplacementMetres > PROFIL_COURSE.seuilDeplacementMetres);
  assert.equal(PROFIL_COURSE.seuilDeplacementMetres, 15);
});

test('un nom de profil inconnu retombe sur le profil course (le plus prudent pour le suivi)', () => {
  assert.equal(profilNomme('attente'), PROFIL_ATTENTE);
  assert.equal(profilNomme(null), PROFIL_COURSE);
  assert.equal(profilNomme('inconnu'), PROFIL_COURSE);
});
