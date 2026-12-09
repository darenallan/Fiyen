# Essai terrain de l'app livreur (J9)

Écrit pour la personne qui fera l'essai, téléphones en main. Une demi-journée
suffit pour les points 1 à 7 ; le point 8 demande une journée de service
réelle.

**Pourquoi cet essai.** L'app native n'existe que pour une chose : continuer à
transmettre la position quand l'écran est éteint. Rien de cela ne se vérifie
sans téléphone, et les téléphones économiques vendus au Burkina (Tecno, Itel,
Infinix…) ont des gestionnaires de batterie qui tuent les services en
arrière-plan bien plus que ceux des téléphones de référence.

## Ce qu'il faut avant de commencer

1. **Une API joignable depuis les téléphones.** Soit l'API déployée (J10),
   soit le PC de dev sur le même wifi : IP LAN dans `EXPO_PUBLIC_API_URL`
   (profil `preview` de `eas.json`) **et** dans `CORS_ORIGINS`.
2. **L'APK** :
   ```bash
   cd app-livreur-mobile
   eas build -p android --profile preview   # build dans le nuage Expo, APK à télécharger
   ```
   L'adresse de l'API est figée dans l'APK au moment du build : un APK
   construit pour le wifi du bureau ne marchera pas en ville.
3. **Le jeu de démo** chargé (`node backend/scripts/seed-demo.mjs --reset`) et le
   dashboard ouvert sur la vue flotte.
4. **2 ou 3 téléphones**, idéalement : un Tecno ou Itel d'entrée de gamme
   (Android 8 à 11, 2 Go de RAM), un Samsung milieu de gamme, et le téléphone
   d'un vrai livreur s'il accepte. Noter pour chacun marque, modèle, version
   d'Android, RAM.

## Les essais

Pour chaque téléphone, remplir le tableau de résultats en bas.

| # | Essai | Comment | Ce qui est attendu |
| --- | --- | --- | --- |
| 1 | Autorisations | Installer, se connecter, « Prendre mon service ». | L'app demande la position puis **« Toujours autoriser »**. Si on refuse « Toujours », un avertissement le dit. |
| 2 | Notification de service | Prendre son service. | Une notification permanente « Fiyen — service en cours » apparaît. Sans elle, Android tuera le suivi. |
| 3 | Écran éteint, en attente | Statut « disponible », écran éteint, téléphone posé **30 min**. | Le livreur reste « en ligne » sur la vue flotte (le point peut bouger de quelques dizaines de mètres : c'est la précision réseau, voulue). Requête A : pas de trou de plus de 30 s. |
| 4 | Passage en course | Assigner une course depuis le dashboard, écran éteint. | Au plus 20 s plus tard (rafraîchissement), la cadence passe à une position toutes les ~4 s. Requête A : l'intervalle chute. |
| 5 | Trajet réel | Faire 15 min de trajet en moto, écran éteint, en course. | Le rejeu du trajet (reçu → « Voir sur la carte ») suit les rues. |
| 6 | Coupure réseau | En course, mode avion **5 min** en roulant, puis réseau rétabli. | Les positions de la coupure arrivent après coup. Requête B : `retard` de plusieurs minutes sur ces lignes, et pas de trou dans le tracé. |
| 7 | Gestionnaire de batterie | Laisser le téléphone **1 h** écran éteint en service, sans toucher. | Toujours en ligne. Sinon : noter le réglage fautif (voir plus bas) et refaire après l'avoir changé. |
| 8 | Une journée | Un livreur fait sa journée normale avec l'app. | Noter la batterie en début et en fin de service, et la data consommée (Paramètres → Réseau → Utilisation des données → Fiyen). |

**Redémarrage du téléphone.** Le suivi ne repart pas seul après un
redémarrage : il faut rouvrir l'app. À vérifier une fois, et à dire aux
livreurs.

**Passage en course écran éteint (essai 4).** Le changement de profil GPS est
déclenché par l'écran de l'app, qui relit le statut toutes les 20 s. Si l'app
est complètement en arrière-plan, le passage peut n'avoir lieu qu'à la
prochaine ouverture : c'est précisément ce que l'essai 4 doit dire. Si c'est
le cas, la course est tout de même suivie, en précision réseau, jusqu'à ce que
le livreur ouvre l'app — ce qu'il fait pour la marquer récupérée.

### Gestionnaires de batterie à vérifier

Si l'essai 7 échoue, chercher dans les paramètres du téléphone (les noms
varient selon la marque et la version) :

- **Tecno / Infinix / Itel** : « Gestion de l'énergie » / « Power Marathon »,
  « Lancement automatique », « Geler les applications en arrière-plan ».
  Autoriser Fiyen à tourner en arrière-plan.
- **Samsung** : Batterie → « Applications en veille » : retirer Fiyen ;
  « Applications jamais mises en veille » : l'y ajouter.
- **Xiaomi** : « Économiseur de batterie » de l'app → « Aucune restriction ».

Ce qu'on retient sert à écrire la notice d'installation des livreurs.

## Mesures en base

`<id>` = identifiant du livreur (table `livreurs`). Requêtes à lancer sur la
base de l'essai.

**A — cadence et trous**, par tranche de 5 minutes :

```sql
SELECT date_trunc('minute', horodatage) - (extract(minute FROM horodatage)::int % 5) * interval '1 minute' AS tranche,
       count(*) AS positions,
       max(ecart) AS plus_long_trou
FROM (
  SELECT horodatage,
         horodatage - lag(horodatage) OVER (ORDER BY horodatage) AS ecart
  FROM traces_positions
  WHERE livreur_id = '<id>' AND horodatage > now() - interval '3 hours'
) t
GROUP BY 1 ORDER BY 1;
```

En attente à l'arrêt : peu de positions, aucun trou au-delà de ~30 s.
En course : autour de 15 positions par minute en mouvement.

**B — rattrapage après coupure** (positions arrivées en retard) :

```sql
SELECT horodatage, created_at, created_at - horodatage AS retard
FROM traces_positions
WHERE livreur_id = '<id>' AND created_at - horodatage > interval '1 minute'
ORDER BY horodatage;
```

## Résultats

| Téléphone (marque, modèle, Android, RAM) | 1 | 2 | 3 | 4 | 5 | 6 | 7 | Batterie / h (attente) | Batterie / h (course) | Data / h | Remarques |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| | | | | | | | | | | | |
| | | | | | | | | | | | |
| | | | | | | | | | | | |

## Réglages en jeu

Les deux profils sont dans `src/profilGps.ts`. Si l'essai montre qu'il faut
les changer, c'est là, et `tests/profilGps.test.mjs` garde la contrainte de
présence (une position retenue avant 30 s en attente).

| | En attente (disponible) | En course |
| --- | --- | --- |
| Précision | équilibrée (réseau/wifi, ~100 m) | haute (GPS, ~10 m) |
| Capture | toutes les 10 s | toutes les 4 s |
| Seuil de déplacement | 50 m | 15 m |
| Envoi forcé à l'arrêt | après 20 s | après 20 s |
