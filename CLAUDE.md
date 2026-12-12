# Toolé Delivery — plateforme de livraison B2B (Burkina Faso)

Ce fichier sert de contexte permanent pour Claude Code sur ce projet. Il résume les décisions déjà actées — ne pas les redemander, les appliquer.

## Contexte

Plateforme B2B (SaaS) destinée aux **compagnies de livraison existantes** au Burkina Faso, inspirée de Glovo. Objectif : leur donner un outil pour suivre leur flotte de livreurs en temps réel et sécuriser la relation client-livreur, sans qu'elles aient à développer leur propre outil.

Ce projet est indépendant de mes autres projets (Sanhia, BarkaPay, etc.) — ne pas mélanger le code, les conventions ou l'infra.

> **Nom : Toolé (anciennement Fiyen, renommé le 10/12/2026).** Toolé est la marque d'ensemble : **ce dépôt en est le volet livraison**, et la **marketplace Toolé** vit dans `marketplace/` (sa propre API Go sur :8091, son site sur :5178, son app acheteur **Expo** dans `marketplace/mobile` — même pile que l'app livreur, mises à jour par EAS Update —, sa propre base `marketplace` ; voir `marketplace/README.md`). Ses photos sont **en base**, pas sur disque : le disque d'un service Render s'efface à chaque déploiement. Elle commande ses livraisons ici **comme un compte partenaire** (`POST /api/commandes`, `GET /api/commandes/estimation`), sans étendre ce schéma. L'app client y mène par le lien « Boutiques » de sa navigation (`VITE_MARCHE_URL`) : un lien, pas des tables de catalogue ici.
>
> Dans le code, l'identifiant est `toole` (sans accent : paquets, conteneurs, `bf.toole.livreur`). **Trois « fiyen » restent volontairement** : les libellés de dérivation `fiyen/telephone/...` (`util/telephone.go`, `seed-demo.mjs`) — les changer rendrait illisibles tous les hashes et numéros chiffrés existants — et le `slug` Expo `fiyen-livreur`, lié au projet EAS.

> **⚠️ Ce dépôt n'est PAS une marketplace.** Il n'y a ni commerce, ni catalogue de produits, ni panier, ni checkout, ni promotions — et il n'y en aura pas en V1. **C'est la compagnie qui crée la course pour le client**, lequel ne commande pas depuis l'application. Toute demande de refonte inspirée d'Uber Eats / DoorDash doit être confrontée à ce point avant d'être appliquée : ces écrans n'existent pas et les inventer supposerait des données fictives.

## Modèle économique

Hybride :
- Abonnement mensuel par compagnie partenaire (accès dashboard + nombre de livreurs inclus)
- Commission sur chaque course livrée via la plateforme

Le barème précis n'est pas encore fixé — ne pas coder de valeurs en dur. Table `config_tarifaire`, versionnée par `active_a_partir`, lue via `GET /api/dashboard/config-tarifaire`. Pas encore d'API d'écriture : le barème est inséré en SQL (voir le script de seed).

## Plateformes cibles

- **App livreur** : native Android **et** web app (PWA), les deux dès le départ — le parc de téléphones économiques au Burkina Faso impose de ne pas dépendre uniquement du natif.
  - Le natif se fait en **Expo (React Native)**, pas en Kotlin — décision révisée. Motifs : tout le reste du projet est en React/TypeScript, le seul besoin réellement natif (GPS en arrière-plan) est couvert par `expo-location` + foreground service, et EAS Update permet de corriger une flotte sans passer par le Play Store.
  - La PWA reste indispensable : Expo SDK 57 exige Android 7+ (API 24), la contrainte du parc économique tient toujours.
- **App / interface client** : web (PWA)
- **Dashboard compagnie** : back-office web (React)

## Périmètre du MVP

| # | Priorité | État |
| --- | --- | --- |
| 1 | Authentification par rôle (compagnie / livreur / destinataire) | ✅ |
| 2 | Commandes : création, assignation manuelle, suivi de statut | ✅ |
| 3 | Tracking temps réel de la position des livreurs | ✅ |
| 4 | Masquage du numéro (aucun numéro réel échangé) | ✅ chat texte ; voix WebRTC et repli PSTN non faits |
| 5 | Dashboard compagnie : flotte temps réel, livreurs, stats | ✅ |

Statuts de course : `en_attente → assignee → recuperee → en_route → livree`, plus deux clôtures sans livraison — `annulee` (jusqu'à `recuperee`) et `echec_livraison` (depuis `recuperee` ou `en_route`). Les transitions invalides sont rejetées côté backend (`internal/models.TransitionValide`), et **qui** peut demander laquelle est fixé par `TransitionPourRole` — voir « Cycle de vie d'une course ».

Hors périmètre V1 (Phase 2+) : attribution automatique intelligente, notation, API publique. Le **paiement mobile money** a été remonté en V1 (décision du 09/12 : pas de cash) — voir « Paiement mobile money » ; le modèle et la sécurité sont faits, aucun agrégateur n'est encore branché.

## Stack technique

| Composant | Choix | Dossier |
| --- | --- | --- |
| Backend | Go (Fiber), API REST + WebSocket | `backend/` |
| Base de données | PostgreSQL + PostGIS | conteneur `toole-postgres` |
| Cache / pub-sub temps réel | Redis | conteneur `toole-redis` |
| Dashboard compagnie | React + Vite + Leaflet | `dashboard/` |
| App livreur (PWA) | React + Vite | `app-livreur/` |
| App livreur (natif) | Expo / React Native | `app-livreur-mobile/` |
| App client | React + Vite + Leaflet | `app-client/` |
| App partenaire | React + Vite + Leaflet | `app-partenaire/` |
| Hébergement | Render, par blueprint (API + Postgres + Key Value + 4 sites statiques, Francfort) — voir « Déploiement » | `render.yaml` |

## Démarrage local

**Ports non standards, et c'est délibéré** : cette machine a déjà des PostgreSQL natifs sur 5432/5433 et un service sur 8080.

```bash
cd backend && docker compose up -d && go run ./cmd/api   # API sur :8090, Postgres sur :55020
cd dashboard     && npm run dev    # :5173
cd app-livreur   && npm run dev    # :5175
cd app-client    && npm run dev    # :5176
cd app-partenaire && npm run dev  # :5177
```

`CORS_ORIGINS` (dans `backend/.env`) doit lister les origines des fronts, sinon le navigateur bloque tout.

`URL_PUBLIQUE` (dans `backend/.env`) préfixe les liens de reçu partagés par WhatsApp — voir « Lien de reçu partageable » plus bas. C'est l'API elle-même qui rend cette page, il n'y a pas de front séparé à viser.

`URL_SUIVI` préfixe le lien de suivi en direct (`/suivi/:jeton`) : c'est l'adresse d'**app-client**, pas de l'API — voir « Suivi en direct par lien ».

### Points de contrôle

| Route | Question | Où la brancher |
| --- | --- | --- |
| `GET /health` | Postgres et Redis répondent-ils ? | sonde de **readiness** |
| `GET /health/live` | le processus tourne-t-il ? | sonde de **liveness** |

`/health` rend 503 en **nommant** le service en défaut — un 503 nu obligerait à
deviner lequel des deux est tombé. Il ne reprend jamais le message d'erreur
brut : l'endpoint est public et l'erreur de pgx contient l'utilisateur, la base
et l'hôte. Un cache d'une seconde évite qu'un flood de `/health` devienne un
flood de la base.

**Ne pas les confondre** : un orchestrateur branché sur `/health` pour la
liveness redémarrerait le service parce que Postgres est tombé, ce qui ne
répare rien et ajoute une panne à la panne.

### Jeu de démonstration

```bash
node backend/scripts/seed-demo.mjs --reset
```

Mot de passe commun : `motdepasse123`.

| Rôle | Téléphone |
| --- | --- |
| Compagnie « Toolé Démo » | `+22670001000` |
| Livreur Salif Traoré (a une course assignée) | `+22670001001` |
| Livreur Aminata Zongo | `+22670001002` |
| Cliente Awa Ouédraogo | `+22670001003` |

> Le script est en **Node et non en shell** : sous Git Bash sur Windows, les accents des chaînes littérales sont corrompus avant d'atteindre `curl`, ce qui produisait des « March**�** de Rood Woko » en base.

## Base de données

Le schéma vit dans `backend/migrations/*.sql`, appliqué par `go run ./cmd/migrate` (suivi dans `schema_migrations`).

| Origine | Tables |
| --- | --- |
| MVP | `compagnies`, `utilisateurs`, `livreurs`, `destinataires`, `courses`, `positions_livreurs`, `sessions_masquage`, `messages_masques`, `config_tarifaire` |
| Sessions longues | `sessions_refresh` |
| V2 — partenaires | `partenaires`, `invitations_collaborateurs` |
| V2 — notifications | `jetons_push`, `notifications_desactivees` |
| V2 — traçabilité | `evenements_course`, `traces_positions` |
| V2 — preuve | `preuves_livraison` |
| V2 — lien partagé | `liens_partages_recu` |
| V1 — paiement | `paiements` |

> **`clients` a été renommé `destinataires`** (migration `0006`), et le rôle
> `client` est devenu `destinataire`. En V1 le mot était sans ambiguïté ;
> depuis que la compagnie a des entreprises **clientes**, il ne disait plus de
> qui on parlait. Les jetons émis avant le renommage restent compris —
> `middleware.Claims.normaliser()` reprend l'ancien claim `client_id` et
> l'ancien rôle. **Ce code est temporaire** : à retirer une fois les trente
> jours de vie des jetons de renouvellement écoulés (voir D2 dans ROADMAP.md).
> Le dossier `app-client/` garde son nom : le renommer casserait les chemins
> sans rien apporter.

Le schéma initial du cahier des charges a été étendu : ajout de `compagnies` (tenants), `utilisateurs` (comptes multi-rôles nécessaires à l'auth) et rattachement de tout à `compagnie_id`.

## Partenaires et commande en autonomie (V2)

Vocabulaire, à ne jamais confondre :

| | Qui | Ce qu'il fait |
| --- | --- | --- |
| **compagnie** | la société de livraison | locataire de la plateforme, gère sa flotte |
| **partenaire** | une entreprise cliente de cette compagnie | commande des livraisons, gère ses collaborateurs |
| **collaborateur** | un employé du partenaire | commande au nom de son entreprise, ne gère rien |
| **destinataire** | le particulier qui reçoit le colis | suit sa livraison, dialogue avec le livreur |

Le parcours de commande (`app-partenaire/`, port 5177) reprend l'**envoi de
colis** de Glovo : quatre temps guidés (retrait → livraison → colis →
récapitulatif), épingle facultative sur carte, carnet de destinataires, numéro
court, suivi en direct. Il ne reprend **ni catalogue, ni panier, ni paiement** —
voir l'avertissement en tête de fichier.

- **Le carnet de destinataires n'est pas une table** : c'est une lecture de
  l'historique des courses (`DISTINCT ON (client_id)`). Une table séparée se
  désynchroniserait — une adresse corrigée sur une course n'y remonterait pas.
- **Le numéro court** (`FY-1042`) est séquentiel **par compagnie**, via
  `compagnies.compteur_courses` incrémenté dans la transaction de création. Un
  UUID ne se dicte pas au téléphone ; une suite partagée laisserait deviner le
  volume d'affaires d'une autre compagnie.
- **Aucun prix n'est affiché** à la commande : `config_tarifaire` porte un
  abonnement et une commission, pas un tarif par course. Il n'y a rien à
  calculer, et inventer un chiffre serait pire que de n'en montrer aucun.
- **Adresse en texte libre + repère**, le point GPS restant facultatif : à
  Ouagadougou l'adresse utile est verbale, et exiger une épingle bloquerait la
  commande d'un quartier mal cartographié.
- La **portée de visibilité** d'un collaborateur (ses courses ou toutes celles
  de son entreprise) vit en base par partenaire, faute d'arbitrage du client.
- L'invitation d'un collaborateur produit un **code à 6 chiffres**, stocké
  haché et borné à 5 tentatives. **La plateforme ne l'envoie pas** : il n'y a
  pas de passerelle SMS, et en simuler une donnerait l'illusion d'un envoi.

Pièges de routage rencontrés, à ne pas réintroduire :

- `app.Group("/commandes", …)` filtre par **préfixe de chaîne**, pas par
  segment : il capturait aussi `/commandes-entrantes`. Cette route vit
  désormais sous `/api/dashboard/`.
- `app.Group("/api", AuthRequis)` pose son middleware sur **tout le préfixe**
  `/api` : une route publique sous `/api/` déclarée *après* lui rend 401. Les
  routes `/api/public/...` sont donc déclarées avant ce groupe dans `main.go`.
  Un test Go qui monte la route seul ne le voit pas — `test-suivi-public-ui.mjs`
  l'a attrapé.
- `/commandes/carnet` doit être déclaré **avant** `/commandes/:id`, sinon
  « carnet » est capturé comme identifiant.

Tests : `node backend/scripts/test-partenaires.mjs` (comptes, invitations,
cloisonnement) et `test-commandes.mjs` (commande, carnet, file, annulation).

## Notifications push

Service Expo, contrat repris de sa documentation : `POST` sur
`https://exp.host/--/api/v2/push/send`, lots de **100 messages au plus**,
verdicts rendus **dans l'ordre des messages envoyés**. Aucune authentification
n'est nécessaire tant que la sécurité push n'est pas activée côté EAS
(`EXPO_ACCESS_TOKEN` sinon).

- L'envoi part dans une **goroutine avec son propre contexte**. Celui de la
  requête ne convient pas : Fiber l'annule dès la réponse envoyée, ce qui
  couperait l'appel à peine commencé. Et une assignation ne doit pas attendre
  un service tiers — mesuré à 54 ms côté opérateur pendant que l'envoi suit.
- Un verdict `DeviceNotRegistered` **supprime le jeton** ; tout autre échec n'y
  touche pas. Supprimer sur un incident passager priverait le livreur de toutes
  ses notifications suivantes.
- Une réponse de longueur incohérente est **refusée** plutôt qu'interprétée :
  associer un verdict au mauvais jeton ferait supprimer celui d'un livreur en
  service.
- L'unicité de `jetons_push` porte sur le **jeton**, pas sur le couple : un
  téléphone réinstallé ou prêté garde son jeton Expo, et sans réattribution
  l'ancien porteur recevrait les courses du nouveau.

### Quel canal pour quel évènement

`internal/notifications/politique.go` porte une **table explicite** (évènement
× cible). Un couple absent ne déclenche rien : ajouter une notification est une
décision prise là, pas un effet de bord d'un appel oublié ailleurs.

| Cible | Canal | Pourquoi |
| --- | --- | --- |
| livreur | push | il a l'application, le joindre est gratuit |
| partenaire | push | il suit son écran en direct |
| destinataire | **2 SMS au plus** | il n'a pas l'application ; chaque SMS coûte une fraction de la commission |

Les deux SMS sont « en route » (se rendre disponible) et « livrée » (clôt
l'échange). Le garde-fou vit dans l'envoyeur et non chez l'appelant : un
handler qui oublierait la vérification enverrait des messages hors budget.

### Préférences par partenaire

`notifications_desactivees` est une table d'**exclusions**, pas d'activations :
ligne absente = on prévient. Stocker les activations aurait exigé d'écrire une
ligne par évènement à la création de chaque partenaire, et un oubli aurait
rendu quelqu'un silencieusement sourd.

Les préférences ne peuvent que **restreindre** ce que la politique autorise,
jamais l'élargir — sinon le plafond de SMS serait contournable par un réglage.
La lecture est ouverte au collaborateur, l'écriture réservée au compte
principal.

**Non fait** : la partie application mobile — demander la permission, obtenir
le jeton, l'enregistrer. Elle ne se vérifie qu'avec un appareil réel.

**Non fait non plus** : la passerelle SMS. `SMSNonConfigure` échoue
explicitement plutôt que de simuler, comme le repli PSTN du masquage.

### Évènements en direct côté partenaire

`GET /ws/partenaire/evenements` — un canal Redis **par entreprise**, qui
annonce les changements de statut de ses commandes.

- Complète le rafraîchissement à 20 s plutôt que de le remplacer : la socket
  tombe sur un réseau instable, le sondage rattrape.
- **La règle de visibilité s'y applique** : un collaborateur en visibilité
  « personnelle » ne reçoit que ses propres commandes. La portée est relue à la
  connexion, pas prise du jeton — un jeton vit trente minutes, le réglage a pu
  changer entre-temps.
- L'auteur d'une commande circule sur Redis pour ce filtrage mais est retiré
  avant d'atteindre le front.

## Traçabilité

`evenements_course` répond à « quand, et par qui » ; `traces_positions` à
« par où ». Ni l'un ni l'autre ne se reconstitue après coup.

- Les deux tables sont **immuables par la base** : un trigger refuse tout
  `UPDATE`. Une convention de code ne survit pas au premier script de
  correction lancé à la main.
- La **suppression** reste permise — la cascade depuis `courses` en a besoin,
  et la rétention aussi. Ce qui compte, c'est qu'une ligne ne soit pas altérée.
- Le rôle de l'auteur est **recopié** dans le journal, pas joint : un compte
  peut changer de rôle, et le journal doit dire ce qui était vrai à l'instant.
- `traces_positions` est rattachée au **livreur**, pas à la course : le trajet
  d'une course se reconstitue en croisant avec les bornes du journal. Index
  unique sur `(livreur_id, horodatage)` — l'app mobile réémet un lot après une
  coupure, et un doublon ferait un aller-retour fantôme sur le tracé.
- **Le volume impose une rétention** : ~7 000 lignes par livreur et par jour.
  `tracking.PurgerTracesPeriodiquement` supprime les positions de plus de
  `TRACES_RETENTION_JOURS` (90 par défaut), par lots de 20 000, sous un verrou
  consultatif **de session** — il doit couvrir tous les lots. Une durée ≤ 0 est
  refusée (elle viderait la table) et retombe sur 90. Le journal et les preuves
  ne sont pas purgés. Le rejeu d'un trajet de plus de 90 jours n'a donc plus de
  points.

## Cycle de vie d'une course

`TransitionPourRole(role, de, vers)` est la seule table de droits ; tout
handler qui change un statut la consulte.

| Rôle | Peut demander |
| --- | --- |
| livreur | `recuperee`, `en_route`, `livree`, `echec_livraison` |
| compagnie | `assignee` (dont réassignation), `annulee`, retour `en_attente` (retrait du livreur), `echec_livraison` |
| partenaire / collaborateur | `annulee`, **seulement** depuis `en_attente` |

Routes compagnie : `POST /api/courses/:id/annuler`, `/echec`,
`/retirer-livreur` (corps `{motif}`), et `PATCH …/assigner` qui réassigne
désormais une course `assignee`. Côté livreur, l'échec passe par le même
`PATCH …/statut` que le reste, avec un `motif`.

- **Motif obligatoire** (300 caractères au plus) pour annuler, retirer ou
  déclarer un échec : la compagnie doit pouvoir répondre « pourquoi ? » à son
  client. Il est stocké dans `courses.motif_cloture` et recopié au journal.
- **La réassignation n'est possible qu'avant `recuperee`** : une fois le colis
  en main, changer de livreur ne déplace pas le colis. Le livreur évincé est
  **libéré** (`en_course → dispo`), sa session de masquage **expire**
  aussitôt — sinon il continuerait à écrire au destinataire — et il reçoit un
  push.
- `livreur_retire` au journal porte l'identifiant de l'ancien livreur ;
  `assignee` porte `remplace` en cas de réassignation. Le rejeu du trajet part
  donc de la **dernière** assignation (`MAX(created_at)`), pas de la première.
- **Pas de « retour expéditeur »** : `echec_livraison` est terminal. Si le
  colis doit repartir, la compagnie crée une nouvelle course. Un statut de plus
  supposerait un second trajet dont on ne sait encore rien.
- Notifications : `course_echec` → partenaire (push), `course_retiree` →
  livreur (push). Aucun SMS de plus pour le destinataire : le plafond de deux
  tient.

**Fuite antérieure trouvée en écrivant ces tests** : le reçu du partenaire
exposait le nom du livreur via `auteur_nom` des évènements qu'il avait
journalisés, et son identifiant via les `details`. `journalSansLivreur`
(dans `recu.go`) retire l'un et réduit l'autre à une liste blanche (`motif`).
`TestRecu_LeJournalDuPartenaireNIdentifiePasLeLivreur` le garde ; il échouait
avant le correctif.

Tests : 8 tests Go (`cycle_de_vie_test.go`) + `recu_journal_test.go` + deux
tests de table dans `models`. Mutation vérifiée : retirer la libération du
livreur à la réassignation fait tomber le test correspondant.

## Paiement mobile money

`internal/paiements` + `handlers/paiement.go`, table `paiements` (0018). Le
commanditaire (partenaire, collaborateur, particulier) paie depuis l'écran de
sa commande ; la compagnie lit l'état dans le reçu.

| Route | Qui |
| --- | --- |
| `GET` / `POST /api/commandes/:id/paiement` | partenaire, collaborateur — lire, ouvrir la page de paiement |
| `GET /api/courses/:id/paiement` | compagnie — lecture seule, sans l'adresse de la page |
| `POST /api/public/paiements/notification` | l'agrégateur — publique, déclarée avant le groupe `/api` |

**Règle centrale : une notification n'est jamais une preuve.** Sa signature
est vérifiée (HMAC-SHA256 en temps constant, `SignatureHMACValide`), puis
l'agrégateur est **consulté avec nos identifiants** ; seule cette réponse
change l'état. Une notification forgée ne marque donc rien « payé », et une
notification perdue est rattrapée par `RapprocherPeriodiquement` (toutes les
`PAIEMENT_RAPPROCHEMENT_SECONDES`, verrou consultatif comme les purges).

- **Aucun agrégateur n'est branché.** `PAIEMENT_AGREGATEUR` vide →
  `NonConfigure`, qui refuse tout explicitement (503) ; le bloc de paiement
  reste invisible côté partenaire. Une valeur inconnue **empêche le
  démarrage**. Même doctrine que le PSTN et les SMS : jamais de simulation.
- Pour en brancher un : implémenter `paiements.Agregateur` (`Initier`,
  `ReferenceNotifiee`, `Consulter`) et l'ajouter à `choisirAgregateur`
  dans `main.go`. **Le format de signature se lit dans la documentation de
  marchand**, pas de mémoire — celle de CinetPay était injoignable au moment
  d'écrire ce code.
- **Montant figé sur la course** (`prix_final` sinon `prix_estime`), recopié
  sur le paiement. Pas de prix → pas de paiement en ligne : inventer un montant
  serait pire. Course annulée ou en échec → pas de paiement : facturer une
  course non livrée est une décision de la compagnie.
- **Une ligne par tentative**, une seule ouverte et une seule réussie par
  course (index uniques partiels). Deux clics rendent la même page.
- `anomalie` : encaissé mais pas comme prévu (montant, devise, double
  paiement). Jamais « réglé » en silence — un humain tranche.
- `expire` (après `PAIEMENT_EXPIRATION_MINUTES`) n'est **pas** définitif :
  une confirmation tardive l'emporte, l'argent étant encaissé. Toutes les
  autres issues sont figées par un trigger, comme le montant et la référence.
- Référence `FYP` + 20 hex aléatoires, pas le numéro de course : elle circule
  chez l'agrégateur, et un numéro séquentiel y trahirait le volume d'affaires.
- Un paiement réussi s'inscrit au journal (`paiement_recu`, auteur nul : c'est
  le système qui constate).
- On ne stocke **pas** le corps des notifications : il porte souvent le
  numéro du payeur en clair.

**Décisions ouvertes** : quel agrégateur (CinetPay couvre Orange Money BF et
Moov Money BF ; LigdiCash est burkinabè ; PayDunya aussi annoncé) ; **à qui
va l'argent** — un compte marchand par compagnie (recommandé : Toolé n'a pas
à détenir les fonds de ses clients, ce qui relèverait d'un agrément BCEAO) ou
un compte Toolé reversé ; paiement par le **destinataire** à la remise
(l'équivalent du paiement à la livraison), non fait.

Tests : 9 tests d'intégration (`paiement_test.go`, agrégateur factice signant
en HMAC) + 3 unitaires. Mutations vérifiées : retirer la comparaison des
montants, ou le refus de signature, fait tomber le test correspondant.

## Reçu imprimable

Un seul document, deux audiences : `GET /api/courses/:id/recu` (compagnie) et
`GET /api/commandes/:id/recu` (partenaire). Il est **générique et volontairement
pauvre** tant que le client n'a pas dit quels papiers il remplace.

- **Pas de numéro à lui** : c'est celui de la course, `FY-1042`. Une seconde
  numérotation obligerait à demander « lequel des deux ? » à chaque appel.
- **Aucun montant**, comme partout ailleurs — `config_tarifaire` porte un
  abonnement et une commission, pas un tarif par course. Sur un justificatif, un
  chiffre inventé est pire qu'aucun.
- **Le partenaire n'y lit jamais le nom du livreur.** Le retrait se fait dans
  `chargerRecu`, à un seul endroit ; `recu_test.go` le verrouille dans les deux
  sens — le reçu de la compagnie, lui, **doit** le nommer, sinon la garantie ne
  prouverait rien.
- `emis_le` est distinct de `cree_le` : il dit quand la copie a été tirée. Deux
  impressions portent des instants différents, et c'est voulu.
- Le titre suit l'avancement : « Bon de commande » avant la livraison, « Reçu de
  livraison » après. C'est le seul endroit où le document varie.

Côté impression, le CSS **rend tout le corps invisible puis seulement le
document**, au lieu de masquer une liste d'éléments. Une liste d'exceptions se
périme au premier bandeau ajouté au-dessus du reçu ; et côté dashboard le reçu
vit dans un `<dialog>` ouvert en `showModal()`, donc dans le *top layer*, que
masquer ses ancêtres emporterait avec eux. Le `display: none` qui suit sur la
navigation retire en plus leur boîte : le reçu étant sorti du flux, ce qui y
reste fixe la hauteur du document.

Tests : 5 tests Go, `test-recu.mjs` (37, parcours complet contre l'API) et
`test-recu-ui.mjs` (46) — ce dernier bascule Chrome en média « print », vérifie
que **rien hors du reçu ne reste visible** sur l'arbre entier, et compte les
pages du PDF produit.

## Preuve de livraison

`preuves_livraison` : une ligne par course, **immuable par la base** comme le
journal. Nom du réceptionnaire, et une signature ou une photo — l'un des deux
suffit.

- **Découplée du passage à « livrée ».** La course se clôt d'abord ; la preuve
  part ensuite et attend dans une file locale (`app-livreur/src/filePreuves.ts`)
  si le réseau lâche. Conditionner la clôture à la montée d'une image
  laisserait un livreur bloqué devant un portail.
- **Tout y est facultatif.** Exiger la preuve ne la ferait pas apparaître : elle
  créerait une incitation à la fabriquer. Un reçu sans preuve n'est pas une
  anomalie, et le champ est **omis** plutôt que nul.
- **Une seule, définitive.** Un second dépôt rend 409, et un `UPDATE` est refusé
  par un trigger. Une pièce qu'on peut réécrire ne prouve rien. Le corollaire :
  l'app recueille tout sur **un seul écran** et n'envoie qu'une fois.
- `capture_le` (la porte) ≠ `created_at` (le serveur). Une date *future* est
  ignorée — une horloge déréglée daterait la signature de demain sur le papier.
- Image bornée à **512 Ko**, allowlist MIME (`png`/`jpeg`/`webp`), servie avec
  `nosniff` et un type relu **en base** : le renvoyer depuis la requête
  laisserait un appelant choisir sous quel type son contenu sera interprété.
- Elle voyage **hors du reçu** (`GET …/preuve/media`) : jointe, elle serait
  retéléchargée à chaque ouverture au lieu de passer par le cache. Le front la
  charge en blob puis en URL d'objet — un `<img src>` ne porte pas d'en-tête
  d'authentification.
- Le **rôle** décide quel claim fait autorité dans le contrôle d'accès, jamais
  la seule présence d'un identifiant : un jeton de partenaire porte aussi le
  `compagnie_id` de sa compagnie, et s'y fier laissait n'importe quel partenaire
  lire la preuve d'une entreprise concurrente servie par le même transporteur.
  `TestPreuve_UnPartenaireVoisinNAtteintPasLImage` garde ce point.

Côté livreur, la signature est un canevas piloté en **pointer events**, avec
`touch-action: none` — sans quoi le geste est pris pour un défilement et rien ne
s'écrit. Les photos sont redimensionnées à 1024 px / JPEG 0,7 avant l'envoi.

**Piège de test** : un canevas vide exporte un PNG parfaitement valide. Comparer
un format, ou même comparer les octets envoyés et reçus, ne dit donc rien.
`test-remise-ui.mjs` **compte les pixels opaques** du PNG arrivé en base ; c'est
la seule assertion qui tombe si le tracé ne s'écrit pas.

## Lien de reçu partageable par WhatsApp

`GET /r/:jeton` — une page HTML publique, sans authentification, générée par
`POST /api/courses/:id/lien-partage` (compagnie) ou
`POST /api/commandes/:id/lien-partage` (partenaire).

- **Un seul lien actif par course**, réutilisé tant qu'il n'a pas expiré (90
  jours) : `liens_partages_recu`. Le jeton n'est **pas haché**, à la
  différence du jeton de renouvellement — sa portée est un reçu en lecture
  seule, pas un compte entier, et il doit pouvoir être ressorti tel quel pour
  qu'un second clic sur « Partager » redonne le même lien.
- **La page est rendue en HTML côté serveur** (`html/template`, jamais de
  concaténation) : c'est le seul document du produit consommé directement par
  un navigateur plutôt que par une application React, et le seul dont le
  contenu — adresses, noms — est du texte libre injecté dans du HTML servi à
  un inconnu.
- **La garantie de masquage s'applique sans condition de rôle** : la page
  réutilise `chargerRecu(..., avecLivreur=false)`, comme le reçu du
  partenaire, y compris quand c'est la compagnie qui a généré le lien.
- **`wa.me/?text=...` sans numéro** : la plateforme ne connaît que
  `telephone_hash`, jamais le numéro en clair du destinataire. C'est la
  personne qui partage qui choisit le contact depuis son propre téléphone.
- Jeton inconnu et jeton expiré rendent le **même** 404.

Tests : 7 tests Go, `test-partage-ui.mjs` (14 — les deux applications,
`window.open` espionné plutôt qu'une vraie navigation vers wa.me).
**Mutation trouvée en vérifiant** : la génération côté compagnie n'avait pas de
test sur le cloisonnement entre compagnies — n'importe laquelle pouvait générer
le lien d'une course qui n'était pas la sienne. Comblé par
`TestLienPartage_UneAutreCompagnieNePeutPasEnGenererUn`.

## Suivi en direct par lien (sans compte)

`/suivi/:jeton` dans **app-client** — ce que reçoit le destinataire d'une
commande partenaire, par WhatsApp. Il n'a pas l'application, souvent pas de
compte, et ne peut pas toujours en créer un (numéro déjà connu, pas de
vérification SMS) : avant ce lien, le suivi client était inutilisable dans le
flux réel.

- **Même jeton que le reçu** (`liens_partages_recu`) : même audience, même
  portée. `POST …/lien-partage` renvoie désormais `url` (reçu) **et**
  `url_suivi`. Les boutons « Partager par WhatsApp » envoient le suivi tant
  que la course est en cours, le reçu après ; l'espace partenaire a en plus
  « Envoyer le suivi au destinataire » sur l'écran de la commande.
- Deux routes publiques : `GET /api/public/suivi/:jeton` (état) et
  `GET /ws/public/suivi/:jeton` (positions). Le jeton est résolu **avant**
  l'upgrade : un jeton inconnu rend un vrai 404, pas une socket muette.
- **Plus étroit que le reçu** : ni nom du destinataire, ni adresse de retrait,
  ni description, ni auteurs du journal (`EtapeSuivi` = type + heure). Un
  message WhatsApp se transfère ; ne reste que ce qui sert à attendre son colis.
- Position **toujours anonymisée**, et seulement pendant
  `assignee`/`recuperee`/`en_route` : le relais (`relayerPositionCourse`) est
  le même que pour le suivi authentifié, contrôle de fin de course compris. À
  la livraison, le serveur ferme en 1000 et la page relit l'état.
- La carte est la même composante que l'écran connecté (`CarteSuivi`, source
  de socket injectée). Une position de plus de 2 min est dite ancienne plutôt
  que présentée comme actuelle.
- **Pas de messagerie** sur cette page : le canal masqué exige de savoir qui
  parle, ce qu'un lien transférable ne garantit pas.
- **Pas d'envoi automatique à la création** : il n'y a pas de passerelle SMS
  (voir « Notifications push »). C'est la personne qui partage qui choisit le
  contact, comme pour le reçu.

Tests : 6 tests Go (`suivi_public_test.go` — dont relais anonyme réel par
Redis, fermeture à la livraison, 404 avant upgrade),
`test-suivi-public-ui.mjs` (22, Chrome, sans compte) et `test-partage-ui.mjs`
mis à jour (17).

## Rejeu du trajet sur la carte

`GET /api/courses/:id/trajet` (compagnie) et `GET /api/commandes/:id/trajet`
(partenaire), dans le panneau/écran du reçu — chargé au clic sur « Voir sur la
carte », pas à l'ouverture.

- **Reconstitution par croisement**, pas par une table dédiée :
  `traces_positions` est rattachée au livreur, pas à la course (voir
  « Traçabilité » plus haut). La fenêtre à extraire vient des bornes du
  journal — `assignee` jusqu'à `livree`/`annulee`, ou jusqu'à `now()` si la
  course est encore en cours. Une course n'a qu'un seul livreur, jamais
  réassignée une fois `assignee` (`TransitionValide` ne l'autorise pas), donc
  pas d'ambiguïté sur quel livreur filtrer.
- **Aucune identité n'y circule** : un point GPS n'est jamais nommé. La même
  fonction (`chargerTrajet`) sert donc les deux audiences sans variante
  `avecLivreur`, contrairement au reçu.
- **Volontairement absent de la page publique partagée** (5.6) : Leaflet et
  ses tuiles coûteraient des données sur une page pensée pour rester légère
  sur un réseau mobile quelconque ; le journal y porte déjà les horodatages en
  texte, qui racontent la même histoire sans carte.
- Le tracé est dessiné en **pointillés**, pas en ligne pleine : ce sont des
  positions GPS espacées de plusieurs secondes, pas un relevé routier — une
  ligne pleine suggérerait une précision qu'il n'a pas.

Tests : 7 tests Go, `test-trajet-ui.mjs` (13 — dépôt de positions réel via
`POST /api/livreurs/me/positions`, rendu Leaflet vérifié dans les deux apps).
**Piège rencontré en écrivant le test** : des positions horodatées « il y a 8
minutes » tombaient hors fenêtre, parce que l'assignation et la livraison, dans
un script automatisé, se suivent en quelques secondes réelles — pas en minutes.
Le correctif est dans le test, pas dans le produit : horodatage omis à chaque
dépôt, laissé à `now()` côté serveur.

## Tracking temps réel

## Tracking temps réel

- Le livreur pousse sa position toutes les 3-5 s. **Deux canaux d'entrée** :
  - `GET /ws/livreur/position` (WebSocket) — utilisé par la PWA.
  - `POST /api/livreurs/me/positions` (lot) — utilisé par l'app mobile, dont la tâche Android d'arrière-plan est réveillée par lots et ne peut pas tenir une socket ouverte. Plus économe en données.
- Chaque position est publiée sur **deux canaux Redis** : `course:{livreur_id}:position` (le client qui suit sa course) et `compagnie:{compagnie_id}:positions` (la vue flotte). Le canal porté par la compagnie évite au dashboard de s'abonner livreur par livreur.
- Chaque position porte son **horodatage de capture**, pas d'envoi. Une position rejouée après une coupure est diffusée mais **pas persistée** si elle est plus ancienne que celle en base — sinon un rattrapage tardif écraserait une position récente.
- TTL de présence : `livreur:last_seen:{id}` expire après 30 s. `GET /api/livreurs/` renvoie `en_ligne`, la présence **réelle**, à distinguer du statut déclaré.
- Le canal Redis transporte le `livreur_id` — la vue flotte en a besoin. Mais `/ws/courses/:id/position` **ré-encode la position sans cet identifiant** pour le destinataire et le partenaire : eux voient *où en est* le colis, jamais *qui* le porte. C'est le seul endroit où cette frontière se franchit, et `internal/handlers/tracking_test.go` la garde.
- **Le suivi d'une course se ferme avec elle.** Le canal relayé est celui du *livreur* : il émet encore après la livraison. `/ws/courses/:id/position` n'ouvre donc que sur `assignee`/`recuperee`/`en_route`, et relit le statut toutes les 10 s pour couper le relais (`suiviOuvert`, `courseEncoreSuivie`, `suivi_test.go`). Sans ça, un destinataire suivait son ancien livreur jusque chez lui.

## Masquage du numéro

Garantie centrale : aucun numéro réel n'est échangé, et le client ne connaît jamais le `livreur_id`. Seul le `session_id` circule côté front (`backend/internal/masquage`).

- **Fait et testé** : chat texte via `GET /ws/masquage/:sessionId`. Les messages sont **persistés puis relayés** — sur un réseau instable, un simple relais perdrait tout message envoyé pendant que l'autre partie est déconnectée.
- **Fait, non exploité** : le relais de signaling WebRTC (`offre` / `reponse` / `ice`) est en place et relayé sans être conservé. Il ne manque que la couche voix côté front.
- **Non fait** : le repli PSTN. `internal/masquage/pstn.go` définit l'interface ; l'implémentation par défaut **échoue explicitement** plutôt que de simuler un numéro — un faux numéro donnerait l'illusion d'un canal de secours. Pour l'activer : brancher Africa's Talking **et vérifier la couverture voix exacte au Burkina Faso**, qui varie selon les pays.

Contrôles d'accès : seules les deux extrémités de la course accèdent au canal — **la compagnie elle-même en est exclue** ; « introuvable » et « accès refusé » renvoient le même 404 ; l'expiration est revérifiée **à chaque envoi**, pas seulement à la connexion ; le rôle de l'expéditeur vient de la session, jamais du message.

### Tests

| | Quoi | Comment |
| --- | --- | --- |
| `go test ./...` | 42 tests du protocole | intégration : vraie base, vrai Redis, vraie WebSocket |
| `node backend/scripts/test-masquage-ui.mjs` | 21 garanties **à l'écran** | Chrome headless, les deux apps, une vraie conversation |

Les tests Go sont des tests **d'intégration**, pas des tests à bouchons : les
garanties d'accès sont portées par le SQL lui-même, qu'un faux dépôt ne
prouverait pas. Sans base ni Redis ils s'**ignorent** pour que `go test ./...`
reste exécutable partout ; `TOOLE_TESTS_INTEGRATION=1` rend cette absence
fatale — à poser dans la CI, sinon elle passerait au vert sans rien vérifier.

Le script d'interface commence par **s'auto-contrôler** : il vérifie que son
détecteur de numéros trouve un vrai numéro et ignore horodatages et UUID. Un
détecteur cassé ferait sinon passer toutes les garanties « aucun numéro à
l'écran » au vert. Il exige l'API et les deux apps démarrées, plus le jeu de
démonstration.

## Système de design

Direction : **vert forêt & moutarde**, registre chaleureux-populaire, avec brillance.
Source : la maquette `toole-v3-vert-moutarde.html` à la racine, fournie par le client — s'y référer avant toute évolution visuelle.

Référence d'implémentation : **`app-client/src/index.css`**. Les jetons sont **recopiés** dans `app-livreur/`, `dashboard/` et `app-livreur-mobile/src/theme.ts` (projets Vite indépendants) — toute évolution doit être répercutée aux quatre endroits. Un workspace npm réglerait cette dette si le projet grandit.

| Rôle | Couleur |
| --- | --- |
| Vert forêt (surfaces sombres) | `#16332A`, `#1E4235`, `#2C5646` |
| Crème (surfaces claires) | `#F5EFE1` / `#EAE0C6` |
| Moutarde | `#E0A526` — **surface uniquement** |
| Rust (accent) | `#D9581F` — surface uniquement |
| Texte sur vert | `#F5EFE1` / `#A9BDB0` |
| Texte sur crème | `#16332A` / `#55605A` |

**Contraintes de contraste à respecter.** Les accords signature passent largement (moutarde sur vert 6,22:1 ; crème sur vert 11,89 ; vert sur moutarde 6,22). Mais trois couleurs de la maquette ne tiennent pas comme **texte** et ont des variantes dérivées :

| N'utiliser comme texte que via | Variante | Ratio |
| --- | --- | --- |
| moutarde sur crème (1,91 ✗) | `--or-texte-clair` `#8A6114` | 4,82 |
| rust sur vert (3,48 ✗) | `--rust-texte` `#F0834E` | 5,23 |
| muet sur crème (3,82 ✗) | `--tx-clair-muet` `#55605A` | 5,71 |
| succès sur crème (4,28 ✗) | `--succes-texte` `#3B6349` | 5,97 |

Typographie **auto-hébergée** (`src/polices/`, 132 Ko) : **Baloo 2** (titres, boutons, grands chiffres — ronde et chaleureuse), **Work Sans** (corps), **Space Mono** (sur-titres, horodatages, libellés de statistiques — c'est la signature de la direction). Dépendre d'un CDN ajouterait un aller-retour qui retarde le premier rendu sur réseau lent.

Gestes visuels qui font la direction :

- **Un bloc vert forêt posé sur le crème** ouvre chaque écran principal. L'inversion crée la hiérarchie mieux qu'une carte claire de plus.
- **Halo moutarde** en radial dans les blocs sombres, et **balayage lumineux oblique** (`linear-gradient(115deg, …)`) sur les surfaces sombres et les boutons — c'est la « brillance » demandée.
- **Aucun état ne repose sur la seule couleur** : trait sur l'onglet actif, halo + gras sur l'étape en cours, icône sur les bandeaux d'erreur, légende chiffrée sous la barre de répartition.
- **Icônes en SVG inline**, ni emoji (rendu variable, ne prend pas la couleur du texte) ni librairie.
- Cartes sur fond **gris clair désaturé** (Esri par défaut, `fondDeCarte.ts`) — les routes colorées d'OSM concurrenceraient les marqueurs.
- Le **balayage lumineux des boutons passe sous le libellé** (`isolation: isolate` + `z-index: -1` sur `button::after`) : posé dessus, il ramenait le texte à ~2,7:1 au milieu du bouton. Ne pas retirer l'un sans l'autre.
- Animations 160–520 ms, courbe `Expo.out`, entrée en cascade, neutralisées par `prefers-reduced-motion` sans perte d'information.

Navigation basse à 3 onglets sur les deux apps mobiles : Suivi/Commandes/Profil côté client, Service/Courses/Profil côté livreur. **Pas d'onglet « Explorer » ni « Panier »** — voir l'avertissement en tête de fichier. Côté client, une 4ᵉ entrée « Boutiques » s'intercale : c'est un **lien** vers la marketplace (`marketplace/`), sans état actif, pas un écran de catalogue.

> La maquette montre un encart livreur avec nom, plaque et **bouton d'appel**, ainsi que des données (ETA, gains du jour, ponctualité) qui n'existent pas dans le produit. Ne pas les reprendre : le bouton d'appel **contredirait la garantie de masquage**, et le reste demanderait des données fictives. Le contact passe par la messagerie masquée.

### Icônes et marque

**Source : le logo officiel du client**, `marque/logo-toole.jpeg` (disque bleu
`#15017e` → `#2b00fd`, scooter, « Toolé » blanc et jaune). `node
marque/generer-icones.mjs` le découpe en disque et le rend par Chrome sans
interface dans toutes les tailles, vers `marque/sortie/` ; les coins des formats
carrés reprennent le dégradé du logo. Les PNG sont ensuite **recopiés** dans
`app-livreur-mobile/assets/` et dans le `public/` des quatre apps web — à
refaire à chaque nouvelle version du logo. Les icônes de modèle (Expo, Vite)
ont été retirées le 10/12/2026 ; n'en réintroduire aucune.

- **Pas d'icône monochrome Android** (icônes à thème d'Android 13) : un logo
  photographique ne se réduit pas proprement en silhouette ; le système
  retombe sur l'icône normale.
- **Le logo porte une faute** : « Express *livairson* by 2AS ». Elle est dans
  l'image ; une version corrigée est à demander au graphiste.
- **Le logo est bleu/jaune, l'interface vert forêt/moutarde** (maquette
  client). La palette de l'interface n'a pas été changée : décision de marque
  en attente. `theme-color` et couleurs des manifestes restent donc vertes.

- Les manifestes PWA d'`app-client` et `app-partenaire` n'ont **pas** de
  service worker : un cache hors ligne servirait un suivi de livraison périmé.
- Toucher aux icônes d'`app-livreur` impose d'incrémenter `CACHE` dans son
  `sw.js`, sinon les livreurs installés gardent les anciennes.

## Builds de l'app livreur (EAS)

| Profil | API | HTTP en clair | Pour |
| --- | --- | --- | --- |
| `preview` | IP du poste sur le wifi | oui | essayer sur son téléphone |
| `demo` | aucune (`EXPO_PUBLIC_DEMO=1`) | oui | démonstration hors ligne |
| `pilote` | `https://toole-api.onrender.com` | **non** | les livreurs du client |

`app.config.js` coupe `usesCleartextTraffic` quand `TOOLE_PRODUCTION=1`
(posé par le profil `pilote`) : une build livrée ne parle qu'en HTTPS. Le
profil `pilote` produit un **APK** (pas de Play Store au pilote) et incrémente
le numéro de version tout seul. **Il ne sert à rien tant que l'API n'est pas
déployée** à cette adresse.

### Mises à jour à distance (EAS Update)

Couleurs, textes, écrans, corrections : publiés sans repasser par un store.
Chaque profil a son canal (`preview`, `demo`, `pilote` → `production`).

```bash
cd app-livreur-mobile && npm run maj:pilote -- "ce qui change"
```

- **Toujours par `npm run maj:<profil>`**, jamais `eas update` à la main : une
  mise à jour ne reprend pas les `env` du profil de build, et publiée sans
  elles elle enverrait les livreurs vers une autre API.
  `scripts/publier-maj.mjs` les relit dans `eas.json`.
- **`runtimeVersion` suit `version`** (politique `appVersion`). Tout
  changement natif (permission, montée d'Expo, icône, nom, bibliothèque
  native) impose d'incrémenter `version` dans `app.json` **et** une nouvelle
  build : sinon une mise à jour atteindrait une app incapable de l'exécuter.
- **Jamais de rechargement en service.** Au démarrage, expo-updates télécharge
  sans faire attendre l'écran et applique au démarrage suivant. Le suivi GPS
  gardant l'app vivante des jours, on revérifie au retour au premier plan (au
  plus toutes les 30 min) et on applique seulement hors session ou hors
  service (`misesAJourLogique.ts`, testé).
- Une build faite **avant** ce branchement (11/12/2026) ne recevra jamais de
  mise à jour : la réinstaller.
- Gratuit jusqu'à 1 000 utilisateurs mis à jour par mois (offre Free d'EAS).
- Non vérifié sur un appareil : le premier essai fait partie de l'essai
  terrain.

## Déploiement

`render.yaml` à la racine, mode d'emploi dans `HEBERGEMENT.md` §0. **Rien
n'est encore déployé** : la création du compte et des secrets revient à Daren.

- **Migrations au déploiement** : `preDeployCommand: ./bin/migrate`, réservé
  aux offres payantes. Un échec annule le déploiement, l'ancienne version
  continue. `cmd/migrate` retrouve `migrations/` à côté de son binaire si le
  dossier courant ne le contient pas (`MIGRATIONS_DIR` sinon) : la doc Render
  ne dit pas d'où tourne cette commande.
- **Sonde Render sur `/health/live`** : Render redémarre une instance après
  60 s d'échec — la brancher sur `/health` redémarrerait l'API à chaque panne
  de Postgres.
- `autoDeployTrigger: checksPass` : seul un commit dont la CI est verte part.
- Base et Key Value fermées à l'extérieur ; Redis par le réseau privé
  (`REDIS_ADDR` = `connectionString`, une URL `redis://…` ; Render refuse `hostport` pour une base Key Value).
- `CLE_TELEPHONE` est saisie à la main (`sync: false`) : Render ne génère que
  du base64, l'API exige 64 caractères hexadécimaux.
- Noms de service et adresses `*.onrender.com` sont écrits en dur dans le
  blueprint : si Render ajoute un suffixe, corriger CORS, `URL_*` et `VITE_*`.

## Intégration continue

`.github/workflows/ci.yml` — deux travaux, sur chaque pull request et sur `main`.

| Travail | Ce qu'il fait |
| --- | --- |
| Backend | Postgres **PostGIS** + Redis en services, migrations, `gofmt`, `go vet`, `go test -race` |
| Fronts | matrice des 5 projets : `npm ci`, `tsc -b --noEmit`, `npm run build` |

Deux réglages sans lesquels la CI serait décorative :

- **`TOOLE_TESTS_INTEGRATION=1`** : sans lui, les tests d'intégration
  s'ignorent quand la base manque et tout passe au vert sans rien vérifier.
- **`tsc -b`** et non `tsc --noEmit` : le `tsconfig.json` de ces projets Vite
  déclare `"files": []` et délègue à des *project references*. Sans `-b`, `tsc`
  ne compile **rien** et rend 0 quoi qu'il arrive.

`-race` est nécessaire : notifications, évènements et purge publient en
goroutine, et une course y est invisible autrement.

**Le workflow n'a été envoyé sur GitHub que le 10/12/2026** : le `.gitignore`
racine (local, non suivi) excluait `.github`. Sa première exécution a trouvé
une course réelle : les goroutines des sockets lisaient ou écrivaient encore
sur la connexion après le retour du handler, alors que gofiber la recycle pour
un autre client — sur le canal masqué, un message pouvait partir chez la
mauvaise personne. Règle depuis : **toute goroutine qui touche une socket est
attendue avant le retour** (`handlers/ws_fermeture.go`). Elle ne se reproduit
pas sous Windows ; seule la CI Linux l'a vue.

## Sécurité (non négociable)

- TLS sur tous les échanges
- `telephone_hash`, jamais le numéro en clair, transmis au client ou stocké en clair
- **Numéros de téléphone** (`internal/util/telephone.go`) : normalisés en `+226XXXXXXXX` avant tout calcul ; `telephone_hash` = `v2:` + HMAC-SHA256 avec une clé dérivée de `CLE_TELEPHONE` (un SHA-256 nu se renverse en secondes sur 10⁸ numéros). Le numéro du **destinataire et du livreur** est aussi stocké **chiffré** (AES-256-GCM, `telephone_chiffre`, migration 0016) pour le futur relais d'appel/SMS — **jamais renvoyé par l'API, jamais donné au livreur** (décision du 09/12/2026). Les hashes d'avant (sans préfixe) sont convertis par `cmd/rehash` et, à défaut, à la connexion (`migrerHashHerite`, à retirer quand plus aucune ligne n'en porte). `seed-demo.mjs` recalcule le même HMAC en Node.
- JWT courte durée + contrôle d'accès par rôle
- Respect OWASP Top 10 sur toutes les API
- Rate limiting sur les endpoints publics (auth, tracking, masquage) — `middleware.Limite` : compteurs **dans Redis** (communs aux instances, un préfixe par limiteur), clé = entrée la plus à **droite** de `X-Forwarded-For` quand `PROXY_DE_CONFIANCE=1` (Render), sinon l'adresse de connexion. Sans ce réglage derrière un proxy, tous les clients partagent un seul compteur.
- `JWT_SECRET` : l'API refuse de démarrer sous 32 caractères ou avec la valeur d'exemple. Algorithme épinglé sur HS256.
- Un livreur ne peut pas annuler une course (`TransitionLivreurValide`) : il fait avancer, la compagnie tranche.

### Sessions

Deux jetons, aux rôles distincts — ne pas les confondre :

| | Jeton d'accès (JWT) | Jeton de renouvellement |
| --- | --- | --- |
| Durée | 30 min (`JWT_DUREE_MINUTES`) | 30 j (`REFRESH_DUREE_JOURS`) |
| Révocable | non | oui, table `sessions_refresh` |
| Stocké | nulle part côté serveur | **haché** (SHA-256), jamais en clair |

`POST /api/auth/refresh` fait **tourner** le jeton à chaque usage : l'ancien est
marqué `remplace_par`. Si un jeton déjà remplacé revient, c'est qu'il a été volé
— toute la chaîne de l'utilisateur est révoquée, et la réponse reste un 401
indifférencié pour ne rien apprendre au porteur. Les claims sont **relus en base**
au renouvellement : un rôle changé ne survit pas au jeton qui le portait.

Côté fronts, le renouvellement est à la fois **réactif** (401 → renouveler →
rejouer une fois) et **proactif** (`assurerJetonFrais()` à l'ouverture, toutes
les 5 min, et au retour au premier plan). Le proactif n'est pas un luxe : une
WebSocket porte son jeton dans l'URL du handshake et ne peut pas le rattraper
après coup — d'où l'appel avant chaque `new WebSocket(...)`.

La table est purgée par une tâche de fond (`auth.PurgerPeriodiquement`) :
passage au démarrage puis toutes les `PURGE_INTERVALLE_HEURES`. Elle ne
supprime que les sessions expirées ou révoquées **depuis plus de 30 jours** —
cette grâce laisse un incident analysable après coup. Un verrou consultatif
Postgres évite que chaque instance refasse le même travail.

Tests : `node backend/scripts/test-refresh.mjs` (cycle complet, rejeu, révocation)
et `test-session-longue.mjs`, qui attend une **vraie** expiration face à une API
lancée avec `JWT_DUREE_MINUTES=1`.

## Contraintes réseau locales

- Réseau mobile instable : mode dégradé côté app livreur — positions mises en cache localement (max 300) et rejouées à la reconnexion, reconnexion WebSocket en backoff exponentiel.
- Économie de données : une position n'est pas renvoyée en dessous d'un seuil de déplacement, avec un envoi forcé toutes les 20 s pour maintenir la présence. Rafraîchissement des listes à 20 s, pas plus souvent.
- **GPS selon l'état du livreur** (app native `src/profilGps.ts`, PWA `TrackingLivreur.ajusterPrecision`) :

  | | Disponible | En course |
  | --- | --- | --- |
  | Précision | équilibrée (réseau/wifi, ~100 m) | haute (GPS, ~10 m) |
  | Capture (natif) | 10 s | 4 s |
  | Seuil de déplacement | 50 m | 15 m |

  En attente, la vue flotte n'a besoin que du quartier ; la puce GPS en
  continu viderait la batterie d'un téléphone économique pour rien. Le seuil
  suit la précision : en équilibrée, le bruit seul dépasse 15 m. **Contrainte**
  gardée par `tests/profilGps.test.mjs` : en attente, un immobile doit être
  retenu avant l'expiration de la présence (30 s) — à 15 s de capture, il ne
  l'était qu'à 30 s et le livreur clignotait hors ligne. Le changement de
  profil coupe puis relance la tâche : la documentation d'Expo ne dit pas ce
  que fait un second démarrage sur une tâche active.

## Dette et points ouverts

- **L'app Expo n'a jamais tourné sur un appareil.** Le protocole d'essai est prêt : `app-livreur-mobile/ESSAI-TERRAIN.md` (8 essais, requêtes SQL de mesure, grille de résultats, réglages des gestionnaires de batterie Tecno/Itel/Infinix). Point à surveiller : le passage au profil « course » est déclenché par l'écran ; écran éteint, il peut attendre la prochaine ouverture de l'app (essai 4). Le bundle Android se construit et le manifeste natif est correct (permissions + `LocationTaskService` en `foregroundServiceType="location"`), mais le suivi en arrière-plan — sa seule raison d'être — n'est pas vérifié. Il faut un *development build* (`npx expo run:android`) ; ça ne marche pas dans Expo Go. À faire en priorité avant de s'appuyer dessus.
- Depuis un téléphone, `localhost` ne désigne pas la machine de dev : renseigner l'IP LAN dans `EXPO_PUBLIC_API_URL` et l'ajouter à `CORS_ORIGINS`.
- Jetons de design dupliqués dans 4 projets (voir ci-dessus).
- **Fond de carte sans contrat.** CARTO ne servant plus qu'un filigrane « API KEY REQUIRED », les cartes sont passées au gris clair **Esri sans clé**. Depuis J10, les 6 cartes passent par `fondDeCarte.ts` (recopié dans dashboard, app-client, app-partenaire), réglable au build par `VITE_TUILES_URL` / `_NOMS_URL` / `_TAILLE` / `_ATTRIBUTION`. Brancher une clé (piste : ArcGIS Location Platform, voir HEBERGEMENT.md §0) avant un usage réel ; elle sera publique dans le site, donc à restreindre par domaine.
- **`dashboard/vite.config.ts` n'avait pas de port fixe**, contrairement aux trois autres apps (`app-livreur`, `app-client`, `app-partenaire`, toutes en `strictPort`). Un port 5173 déjà pris par un autre projet de la machine faisait glisser Vite sur le port suivant libre, en silence — parfois celui d'un projet sans rapport. Corrigé.
- **La règle CSS `.icone` n'existe que dans `app-partenaire/`.** Les icônes du
  projet sont des tracés sans attribut de peinture : sans règle, le navigateur
  applique son défaut — aplat noir, taille intrinsèque (79 px mesurés). La
  règle n'existait nulle part que sous `.nav-bas`, donc seule la navigation
  était correcte. Corrigé dans `app-partenaire` et `app-livreur` ; depuis le
  10/12/2026, aussi dans `app-client` et `dashboard`, où aucune icône visible
  n'en souffrait encore — la règle y sert de filet.
- `react-router-dom` (dashboard) remonte des CVE liées au SSR/RSC — sans objet ici, SPA cliente pure.
- **MCP 21st installé, mais compte en offre gratuite : 2 récupérations de code par jour** (`mcp__21st__get_usage`). Les recherches et les aperçus sont gratuits et illimités.
  - Les composants du catalogue sont en **shadcn/Tailwind**, que ce projet n'utilise pas (CSS + variables custom). Les installer imposerait Tailwind + shadcn : à ne pas faire. **S'en servir comme référence visuelle** — télécharger les `previewUrl` et les regarder — puis adapter au CSS maison.
  - Le plugin `ui-ux-pro-max` reste utile pour les palettes et les règles UX (neutres chauds, élévation, contraste).
- Le dépôt n'a que les deux commits d'origine ; tout le travail est en attente de commit.

## Roadmap

- **Phase 1 (MVP)** : voir le tableau du périmètre — les 5 priorités sont couvertes.
- **Phase 2** : attribution automatique des courses, notation livreurs/clients, voix WebRTC sur le signaling existant, repli PSTN Africa's Talking.
- **Phase 3** : multi-compagnies avancé, analytics, API publique.
