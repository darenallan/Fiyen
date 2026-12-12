# Toolé Marché

Mini marketplace Toolé : des boutiques, leurs articles, un panier, une commande
payée à la livraison. Chaque commande devient une **course** de l'API de
livraison Toolé, qu'elle commande comme un **compte partenaire**. Elle n'étend
pas son schéma.

| | Dossier | Port |
| --- | --- | --- |
| API (Go, Fiber, Postgres, Redis) | `api/` | 8091 |
| Site (React, Vite) : achat + espace gérant | `web/` | 5178 |
| App acheteur Android / iOS (Expo) | `mobile/` | — |

## Lancer

Pré-requis : les conteneurs `toole-postgres` (port 55020) et `toole-redis`
(port 6379) du volet livraison, et son API sur le port 8090.

```bash
cd api
cp .env.example .env               # puis remplir les secrets
GOTOOLCHAIN=local go run ./cmd/seed -demo   # compte admin, quartiers, boutique d'exemple
GOTOOLCHAIN=local go run ./cmd/api

cd ../web
npm install --include=dev
npm run dev                        # http://localhost:5178
```

L'espace admin est à `#/admin`. Le mot de passe est affiché une seule fois par
`cmd/seed`.

Le compte partenaire de la livraison (`LIVRAISON_TELEPHONE` et
`LIVRAISON_MOT_DE_PASSE`) se crée depuis le compte compagnie de la livraison.
Sans lui, les commandes restent au statut « reçue », et la boucle de fond les
retransmet dès que la livraison répond.

## Importer des photos

```bash
GOTOOLCHAIN=local go run ./cmd/seed -photos "C:/chemin/photos" -boutique "Nom de la boutique"
```

Le nom du fichier donne le nom de l'article, et un nombre à la fin donne le
prix (`Pagne wax 7500.jpg`). Sans prix, l'article est créé **indisponible** :
fixez le prix dans l'admin avant de l'ouvrir.

## App mobile (Expo)

`mobile/` : la partie **acheteur** (boutiques, panier, commande, suivi), en
Expo comme l'app livreur — une seule pile pour les apps natives Toolé, et les
corrections partent par **EAS Update** sans repasser par le Play Store.
L'**espace gérant reste sur le site** : il se tient depuis un ordinateur.

```bash
cd mobile
npm install --include=dev
npm test                          # règles du panier, du suivi, des mises à jour
npx expo start                    # essai avec Expo Go (développement seulement)
```

En développement, poser `EXPO_PUBLIC_API_URL=http://<IP du poste>:8091` dans
`mobile/.env.local` : depuis un téléphone, `localhost` n'est pas le poste.

| Profil `eas.json` | API | Pour |
| --- | --- | --- |
| `preview` | IP du poste sur le wifi, en http | essayer sur son téléphone |
| `production` | `https://toole-marche-api.onrender.com`, https seul | les acheteurs |

**Avant la première build** (une fois, par Daren, sur le compte EAS
`daren_allan`) : `npx eas-cli init` dans `mobile/`. Il crée le projet EAS et
écrit son identifiant dans `app.json` ; `app.config.js` en déduit l'adresse des
mises à jour. Puis :

```bash
npx eas-cli build -p android --profile production   # APK
npm run maj:production -- "ce qui change"            # mise à jour à distance
```

`npm run maj:*` relit les variables du profil dans `eas.json` : une mise à
jour publiée sans elles pointerait vers une autre API. Un changement natif
(permission, icône, version d'Expo) exige une nouvelle build et d'incrémenter
`version` dans `app.json`.

**Pas encore vérifié sur un téléphone.** Vérifié : types, tests, construction
du paquet Android par Metro, et tout le parcours (boutique → panier → devis du
serveur → commande → suivi) dans la version web d'Expo à 390 px.

> L'ancien APK Capacitor (`web/android/`, `web/capacitor.config.ts`,
> dépendances `@capacitor/*`) est **remplacé** par cette app et reste à
> supprimer du dépôt.

## Garanties

- **Les prix et les totaux sont recalculés côté serveur** (`commandes.Calculer`).
  Si le total vu par le client a changé, la réponse est un 409 qui porte les
  nouveaux montants.
- **Les frais de livraison viennent du barème de la livraison**
  (`/api/commandes/estimation`). Les deux volets ont donc les mêmes zones.
- **Le téléphone de l'acheteur** est stocké chiffré (AES-GCM) avec une
  empreinte HMAC. Il n'apparaît jamais sur les pages publiques. Seul l'admin le
  lit.
- **Le suivi public** (`#/suivi/:jeton`) n'affiche ni nom, ni téléphone, ni
  adresse.
- **Les images sont ré-encodées** en JPEG : les métadonnées EXIF disparaissent,
  le fichier reçoit un nom aléatoire, et la taille est bornée.
- **Les images sont en base** (table `images`, migration 0002), pas sur le
  disque : celui d'un service Render s'efface à chaque déploiement. Au
  démarrage, l'API reprend une fois le contenu d'un ancien dossier `uploads/`.
- **Limites de débit dans Redis** : commande, devis, recherche, suivi,
  connexion. Une même empreinte de téléphone ne peut pas passer plus de 5
  commandes par heure.

## Ouvert

- **Qui encaisse à la livraison**, et comment c'est reversé : pas tranché. La
  page affiche le montant, sans parler d'espèces ni de mobile money.
- **Le compte « boutique »** est prévu dans le schéma, mais seul l'admin se
  connecte en V1.
- **Mise en ligne** : décrite dans `render.yaml` / `render-essai.yaml` à la
  racine (`toole-marche-api`, `toole-marche`, base `toole-marche-db`), mode
  d'emploi dans `HEBERGEMENT.md` §0.
