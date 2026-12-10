# Toolé Marché

Mini marketplace Toolé : des boutiques, leurs articles, un panier, une commande
payée à la livraison. Chaque commande devient une **course** de l'API de
livraison Toolé, qu'elle commande comme un **compte partenaire**. Elle n'étend
pas son schéma.

| | Dossier | Port |
| --- | --- | --- |
| API (Go, Fiber, Postgres, Redis) | `api/` | 8091 |
| Site + APK (React, Vite, Capacitor) | `web/` | 5178 |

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

## Construire l'APK

1. Copier `web/.env.apk.example` en `web/.env.apk.local` et y mettre l'IP
   Wi-Fi de la machine qui sert l'API.
2. Vérifier que le téléphone est sur le même réseau, et que le pare-feu
   Windows laisse passer le port 8091.
3. Lancer `npm run apk`.

Le fichier produit est `web/android/app/build/outputs/apk/debug/app-debug.apk`.

Il faut le SDK Android dans `%LOCALAPPDATA%\Android\Sdk` (plateforme 37,
build-tools 37) et un JDK 21.

L'APK appelle l'API en **http**, d'où `cleartext` dans `capacitor.config.ts`.
C'est un réglage de démonstration : à retirer dès que l'API est servie en https.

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
- **Limites de débit dans Redis** : commande, devis, recherche, suivi,
  connexion. Une même empreinte de téléphone ne peut pas passer plus de 5
  commandes par heure.

## Ouvert

- **Qui encaisse à la livraison**, et comment c'est reversé : pas tranché. La
  page affiche le montant, sans parler d'espèces ni de mobile money.
- **Le compte « boutique »** est prévu dans le schéma, mais seul l'admin se
  connecte en V1.
- **Accès depuis app-client** (volet livraison) : un lien ou un onglet vers ce
  site, à ajouter une fois le renommage terminé là-bas.
