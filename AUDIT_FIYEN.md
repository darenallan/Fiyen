# Audit Fiyen — 09/12/2026

Périmètre : lecture du code de `backend/`, `dashboard/`, `app-livreur/`, `app-livreur-mobile/`, `app-client/`, `app-partenaire/`, des migrations, de la CI et de `HEBERGEMENT.md`. `go build ./...` et `go vet ./...` passent. **Rien n'a été exécuté contre une base** (pas de `go test`, pas de `npm audit`/`govulncheck`), et les écrans n'ont pas été affichés : la partie UX repose sur la lecture du code et du CSS.

---

## 1. Cartographie

- **Backend** : Go 1.25 + Fiber v2.52, PostgreSQL 16/PostGIS, Redis 7 (pub/sub, présence, GEO). ~14 500 lignes, 15 migrations SQL, `cmd/api`, `cmd/migrate`.
- **Fronts** : 4 SPA React 19 + Vite, indépendantes : `dashboard` (compagnie, :5173), `app-livreur` (PWA, :5175), `app-client` (destinataire, :5176), `app-partenaire` (entreprise cliente, :5177). Plus `app-livreur-mobile` (Expo SDK 57).
- **Rôles** (`models/models.go:9-23`) : `compagnie`, `livreur`, `destinataire`, `partenaire`, `collaborateur`. Un seul rôle « compagnie », sans distinction admin/dispatcheur.
- **Données clés** : `compagnies` (tenant), `utilisateurs` (un téléphone = un compte, `idx_utilisateurs_telephone`), `livreurs`, `destinataires` (table **globale**, pas par compagnie), `courses`, `positions_livreurs` / `traces_positions`, `sessions_masquage` / `messages_masques`, `evenements_course`, `preuves_livraison`, `config_tarifaire`, `baremes_livraison`, `tarifs_partenaires`.
- **API REST** : `/api/auth/*` (public, limité), `/api/livreurs`, `/api/courses`, `/api/partenaires`, `/api/mon-partenaire`, `/api/commandes`, `/api/dashboard/*` (stats, barème, export CSV), `/api/masquage`, `/r/:jeton` (reçu public HTML), `/health`, `/health/live`.
- **WebSocket** : `/ws/livreur/position`, `/ws/courses/:id/position`, `/ws/compagnie/flotte`, `/ws/partenaire/evenements`, `/ws/masquage/:sessionId` (JWT en paramètre d'URL).
- **Services externes** : Expo Push (branché), tuiles CARTO (filigrane « API KEY REQUIRED »). SMS et PSTN : interfaces seulement, qui échouent volontairement.
- **Tests** : 175 tests Go d'intégration (vraie base + Redis), 18 scripts Node de bout en bout (Chrome headless). Aucun test unitaire front. CI GitHub (`.github/workflows/ci.yml`).
- **Déploiement** : documenté (`HEBERGEMENT.md` : Render + Neon + Upstash + Cloudflare Pages), sans `Dockerfile` ni `render.yaml`.

---

## 2. État réel des fonctions du MVP

| Fonction | État | Constat | Fichiers |
| --- | --- | --- | --- |
| Géolocalisation temps réel (PWA) | **Fait** | Envoi 4 s, seuil 15 m, file locale de 300 points, reconnexion avec backoff. Le navigateur coupe la géolocalisation quand l'écran s'éteint ou que l'app passe en arrière-plan (limite de la plateforme web). | `app-livreur/src/tracking.ts`, `backend/internal/tracking/tracking.go`, `handlers/tracking.go` |
| Géolocalisation (Android natif) | **Partiel** | Code écrit (tâche d'arrière-plan, lots de 4 toutes les 15 s), **jamais lancé sur un appareil**. GPS en haute précision toutes les 4 s avec `distanceInterval: 0` : coûteux en batterie. | `app-livreur-mobile/src/tracking.ts:206-215` |
| Vue flotte (dashboard) | **Fait** | Canal Redis par compagnie, présence par TTL de 30 s. | `dashboard/src/components/CarteFlotte.tsx`, `handlers/tracking.go:233` |
| Masquage : chat texte | **Partiel** | Fonctionne seulement entre le livreur et un destinataire **qui a un compte**. Les destinataires des commandes partenaires n'en ont pas, et ne peuvent pas en créer un (voir plus bas) : pour eux, aucun canal n'existe. | `handlers/masquage_ws.go`, `internal/masquage/` |
| Masquage : appel / SMS via la plateforme | **Absent** | `pstn.go` échoue volontairement. Plus grave : le numéro du destinataire n'est **stocké que haché** (`courses_partenaire.go:191`), donc aucun SMS ni appel n'est possible, même une fois la passerelle branchée. | `internal/masquage/pstn.go`, `internal/notifications/` |
| Création de course | **Fait** | Côté compagnie (avec un `destinataire_id` déjà existant) et côté partenaire (parcours guidé). | `handlers/courses.go:21`, `handlers/courses_partenaire.go:143` |
| Assignation manuelle | **Fait** | Transaction avec `FOR UPDATE`, vérification du tenant, ouverture de la session masquée. | `handlers/courses.go:87` |
| Statuts | **Fait** | `TransitionValide` côté serveur. | `models/models.go:53-67` |
| Annulation | **Partiel** | Le partenaire peut annuler avant assignation, le livreur jusqu'à `recuperee`, **la compagnie ne peut pas annuler** (aucune route). | `cmd/api/main.go:122-150` |
| Réassignation / échec de livraison / retour | **Absent** | Pas de statut `echec` ni `retour`. Une course assignée à un livreur malade reste bloquée. | `models/models.go:53` |
| Preuve de livraison | **Fait** | Signature ou photo, immuable, file hors-ligne. | `handlers/preuve.go`, `app-livreur/src/filePreuves.ts` |
| Page de suivi client | **Cassé pour le flux partenaire** | `app-client` exige un compte, et l'inscription est **refusée** (409) dès que le numéro a déjà reçu une livraison (`auth.go:221-224`). Le lien public `/r/:jeton` montre le reçu, sans carte en direct. | `app-client/`, `handlers/lien_partage.go` |
| Lien public compagnie / particuliers | **Cassé** | Le front appelle `/api/public/compagnies/:code` et `/api/auth/register-particulier` (`app-partenaire/src/api.ts:422-425`). Les handlers existent mais **ne sont pas déclarés** dans `main.go` : 404 hors mode démo. | `handlers/particuliers.go` |
| Tarif au kg / correction du poids | **Cassé** | Même cause : `ObtenirTarifPartenaire`, `PublierTarifPartenaire`, `CorrigerPoids` ne sont pas routés. | `handlers/tarif_partenaire.go`, `handlers/poids.go` |
| Barème de livraison (prix partenaire) | **Fait** | Forfait, zones ou distance, versionné, avec aperçu. | `handlers/bareme.go`, `dashboard/src/pages/Bareme.tsx` |
| Abonnement + commission Fiyen | **Absent** | `config_tarifaire` est en lecture seule, insérée en SQL. Pas de 3 paliers, pas de facturation, pas de relevé. | `handlers/dashboard.go:61` |
| Dashboard : livreurs, stats, export | **Fait** | Statistiques mensuelles, export CSV protégé contre l'injection de formule (`statistiques.go:114`). Pas de désactivation ni de modification d'un livreur. | `dashboard/src/pages/*` |
| Landing commerciale Fiyen | **Absent** | `AccueilPublic.tsx` est la page publique *d'une compagnie* pour ses particuliers, pas la vitrine de Fiyen. `livraison-demo/` contient des démos statiques. | — |

---

## 3. Ce qu'il manque pour une V1 vendable au client pilote

### P0 — bloquant

| # | Manque | Effort |
| --- | --- | --- |
| 1 | **Joindre le destinataire sans exposer de numéro.** Stocker son numéro **chiffré** (AES-GCM, clé hors base) en plus du hash, puis brancher un appel/SMS masqué (Africa's Talking, couverture voix au Burkina Faso à vérifier). Sans ça, le livreur arrive à l'adresse sans pouvoir joindre personne. | L |
| 2 | **Suivi en direct sans compte** : un lien `/suivi/:jeton` (carte + statut) envoyé au destinataire, sur le modèle de `/r/:jeton`. Remplace l'inscription obligatoire qui bloque aujourd'hui. | M |
| 3 | **Router les handlers existants** (particuliers, tarif au kg, poids) ou retirer les écrans qui les appellent. | S |
| 4 | **Cycle de vie complet** : annulation par la compagnie, réassignation (`assignee → en_attente`), statut `echec_livraison` avec motif, puis retour à l'expéditeur. Transitions **séparées par rôle** (aujourd'hui un livreur peut annuler seul). | M |
| 5 | **Paiement mobile money uniquement** (décision du 09/12 : pas de cash). Intégration d'un agrégateur Orange Money / Moov Money, statut de paiement sur la course, webhooks de confirmation signés, rapprochement. Contredit « paiement intégré hors V1 » dans CLAUDE.md : à remonter en V1. | L |
| 6 | **Correctifs sécurité H1 à H3** (section 4). | S |
| 7 | **Tester l'APK Expo sur 2 ou 3 téléphones d'entrée de gamme** : suivi écran éteint, batterie sur 8 h, données consommées. | M |
| 8 | **Déploiement reproductible** : `render.yaml` ou `Dockerfile`, migrations lancées au déploiement, `ProxyHeader` configuré. | S |
| 9 | **Commiter le travail.** Le dépôt a 2 commits utiles et des dizaines de fichiers modifiés ou non suivis (dont la migration `0015`). Une panne de disque ferait tout perdre. | S |

### P1 — important

| # | Manque | Effort |
| --- | --- | --- |
| 10 | Rôles compagnie : **admin** (barème, partenaires, livreurs) vs **dispatcheur** (assignation seulement). Une colonne `sous_role` plus un middleware suffisent. | M |
| 11 | **Onboarding encadré** : `register-compagnie` est ouvert à tous (`main.go:79`). Décidé : **c'est l'admin Fiyen qui crée les compagnies** (rôle super-admin à créer), lui attribue un palier, puis puis un parcours guidé (premier livreur, premier partenaire). | M |
| 12 | **Facturation Fiyen** : 3 paliers (abonnement + livreurs inclus + commission), un relevé mensuel par compagnie calculé sur les courses `livree`, un export PDF ou CSV. Décidé : les montants des paliers sont **saisis par l'admin Fiyen** dans un back-office, jamais en dur. | M/L |
| 13 | **Passerelle SMS** pour les 2 SMS au destinataire (dépend du #1). | M |
| 14 | **Push sur mobile** : la permission et l'enregistrement du jeton ne sont pas faits (CLAUDE.md). | S |
| 15 | **Gestion des livreurs** : désactiver, modifier, réinitialiser le mot de passe. | S |
| 16 | **Normaliser les numéros** en E.164 avant de les hacher (`util/hash.go`) : `70001000`, `+22670001000` et `70 00 10 00` donnent aujourd'hui trois comptes différents. | S |
| 17 | **Économie de batterie** : `Accuracy.Balanced` et `distanceInterval: 15` quand le livreur n'a pas de course, haute précision seulement en course. | S |
| 18 | Pagination de `GET /api/courses` (aucun `LIMIT`, `courses.go:311-319`). | S |
| 19 | Clé de tuiles CARTO, ou autre fournisseur de tuiles. | S |

### P2 — plus tard

Attribution automatique, notation, WhatsApp Business API, API publique, analytics avancées.

---

## 4. Sécurité

Points solides : toutes les requêtes SQL sont paramétrées (la seule concaténation, `courses.go:362`, porte sur une constante) ; mots de passe en bcrypt ; jeton de renouvellement haché, avec rotation et détection de rejeu ; aucun numéro en clair dans les réponses (seul `telephone_masque`, `courses_partenaire.go:380`) ; cloisonnement par tenant vérifié en base sur les courses, partenaires et preuves ; reçu public rendu par `html/template` ; protection contre l'injection de formule dans le CSV ; dépendances récentes et peu nombreuses.

| ID | Gravité | Faille | Fichier:ligne | Correctif |
| --- | --- | --- | --- | --- |
| H1 | **Haute** | **Le destinataire ou le partenaire peut suivre le livreur après la livraison.** `CoursePositionWS` ne vérifie pas le statut de la course et s'abonne au canal *du livreur* (`course:{livreur_id}:position`). Une fois la course livrée, la socket reçoit toujours ses positions, y compris pendant ses courses suivantes et jusqu'à son domicile. Rien ne coupe la connexion. | `backend/internal/handlers/tracking.go:168-217`, `internal/tracking/tracking.go:17-19` | Exiger `statut IN ('assignee','recuperee','en_route')` à l'ouverture. Publier sur un canal **par course**. Fermer la socket au passage à `livree`/`annulee` et à l'expiration du JWT. |
| H2 | **Haute** | **Le hash du téléphone est réversible.** SHA-256 sans sel ni secret sur un espace d'environ 10⁸ numéros burkinabè : quelques secondes de calcul suffisent. Une fuite de la base révèle donc tous les numéros, ce qui vide la garantie de masquage. | `backend/internal/util/hash.go:13-16` | HMAC-SHA256 avec un *pepper* en variable d'environnement, après normalisation E.164. Re-hacher à la connexion suivante, ou en une passe (on peut recalculer depuis l'ancien hash par force brute contrôlée, hypothèse). |
| H3 | **Haute (en production)** | **Rate limiting inopérant derrière Render.** Sans `ProxyHeader`, `c.IP()` renvoie l'IP du proxy : la limite de 10 logins par minute devient **globale** (déni de service des vrais utilisateurs) ou nulle selon le proxy. Le compteur est en mémoire et n'est pas partagé entre instances. | `backend/cmd/api/main.go:51-59, 74-77` | `fiber.Config{ProxyHeader: "X-Forwarded-For", EnableTrustedProxyCheck: true, TrustedProxies: …}` et stockage du limiter dans Redis. |
| M1 | Moyenne | **Annuaire des destinataires partagé entre compagnies.** N'importe quelle compagnie obtient l'`id` et le **nom** d'un destinataire à partir de son numéro, y compris un nom saisi par une compagnie concurrente. | `backend/internal/handlers/destinataires.go:21-25` | Restreindre aux destinataires ayant déjà une course chez la compagnie appelante, ou cloisonner `destinataires` par `compagnie_id`. |
| M2 | Moyenne | **N'importe qui peut créer une compagnie** et obtenir un tenant complet, sans facturation ni validation. | `cmd/api/main.go:79`, `handlers/auth.go:45` | Désactiver la route en production, ou exiger un code d'invitation émis par Fiyen. |
| M3 | Moyenne | **Visibilité « personnelle » non appliquée au détail.** Le filtre existe sur la liste (`courses_partenaire.go:337`) mais pas sur `GET /commandes/:id`, le reçu, le trajet ni le lien de partage : un collaborateur lit les commandes d'un collègue s'il connaît leur id. | `backend/internal/handlers/courses_partenaire.go:435-466`, `recu.go`, `trajet.go`, `lien_partage.go` | Factoriser le filtre de visibilité dans une seule fonction, appelée par toutes ces routes. |
| M4 | Moyenne | **Le livreur peut annuler seul** une course assignée ou récupérée : les transitions ne dépendent pas du rôle. | `backend/internal/models/models.go:53-57`, `handlers/courses.go:227` | Une table de transitions par rôle. Pour le livreur, remplacer l'annulation par « signaler un problème ». |
| M5 | Moyenne | **Énumération des comptes.** Message 409 explicite à l'inscription (`auth.go:92`, `auth.go:222-223`, qui révèle même « ce numéro a déjà reçu des livraisons »). Au login, bcrypt n'est pas exécuté quand le compte n'existe pas, d'où un écart de temps mesurable (`auth.go:150`). | `backend/internal/handlers/auth.go` | Message générique, et un bcrypt factice quand le compte est absent. |
| M6 | Moyenne | **Redis exposé sans mot de passe** sur `0.0.0.0:6379`, et Postgres avec un mot de passe de développement, sur le réseau local. | `backend/docker-compose.yml:9-10, 23-24` | `127.0.0.1:6379:6379`, `requirepass`, et la même liaison locale pour Postgres. |
| M7 | Moyenne | **`JWT_SECRET` sans contrôle** : la valeur d'exemple `changez-moi-en-production` ou un secret court sont acceptés. | `backend/internal/config/config.go:46` | Refuser le démarrage si le secret fait moins de 32 octets ou vaut la valeur d'exemple. |
| L1 | Basse | Algorithme JWT non épinglé (jwt/v5 refuse déjà `none`). | `backend/internal/middleware/jwt.go:78, 108` | `jwt.WithValidMethods([]string{"HS256"})`. |
| L2 | Basse | Le gestionnaire d'erreurs renvoie `err.Error()` pour toute erreur, y compris une erreur interne non prévue. | `backend/cmd/api/main.go:52-58` | Message générique pour les 500, et journaliser le détail côté serveur. |
| L3 | Basse | Pas d'en-têtes de sécurité (CSP, HSTS, `X-Frame-Options`). Les jetons sont en `localStorage` : une XSS volerait la session. | `cmd/api/main.go`, `*/src/api.ts` | Middleware `helmet` de Fiber et CSP stricte sur les fronts. |
| L4 | Basse | Les WebSockets ne revérifient jamais l'expiration du JWT après la connexion. | `handlers/tracking.go`, `evenements_ws.go` | Minuteur de fermeture calé sur `exp`. |
| L5 | Basse | Positions du livreur non validées : bornes lat/lon, horodatage futur. | `backend/internal/handlers/tracking.go` (WS ~l.50, lot ~l.100) | Réutiliser `coordonneesValides` (`courses_partenaire.go:131`). |
| L6 | Basse | `GET /api/courses` sans limite : réponse non bornée. | `backend/internal/handlers/courses.go:304-336` | Pagination par curseur. |

Non vérifié : `govulncheck` et `npm audit` n'ont pas été lancés (hypothèse : rien de connu sur des versions aussi récentes, mais à mettre dans la CI). La CVE `react-router` signalée dans CLAUDE.md est sans objet ici (SPA sans SSR). CORS : origines explicites lues dans l'environnement, correct tant que `CORS_ORIGINS` ne contient pas `*`. Jeton WS en paramètre d'URL : le logger Fiber par défaut n'écrit pas la *query string*, mais les journaux de Render peuvent l'enregistrer (hypothèse).

---

## 5. Qualité technique

- **Tests** : bonne couverture d'intégration côté backend (175 tests, garanties d'accès testées sur une vraie base). Côté front, rien en unitaire ; les scripts Node de bout en bout ne tournent pas en CI (ils exigent l'API et les apps démarrées).
- **Code mort ou orphelin** : `particuliers.go`, `poids.go` et `tarif_partenaire.go` sont compilés mais jamais routés ; le front qui les appelle ne marche qu'en démo.
- **Duplication** : jetons de design recopiés dans 4 projets ; `ChatMasque.tsx`, `Marque.tsx`, `Icones.tsx` et le client API (refresh réactif et proactif) sont dupliqués dans chaque app. Un workspace npm avec un paquet `commun/` s'impose avant d'ajouter une 5ᵉ surface. Le code de démo (`src/demo/`) vit dans les bundles de production (hypothèse : éliminé au build par un drapeau, à vérifier).
- **Performance** :
  - `DeposerPositions` boucle sur le lot : par point, 1 `SET`, 2 `PUBLISH` et 2 `INSERT` (`tracking.go:47-110`). Avec 50 livreurs, environ 25 écritures SQL par seconde : supportable, mais un `INSERT … SELECT unnest(...)` par lot diviserait ce nombre par 4.
  - Chaque spectateur de `/ws/courses/:id/position` ouvre sa propre souscription Redis, d'où une connexion Redis par client (attention au quota d'Upstash gratuit).
  - Index : corrects (`courses(compagnie_id, statut)`, `courses(partenaire_id, created_at)`, `evenements_course(course_id)`, unique sur les traces). Pas de N+1 relevé dans les listes (présence en pipeline Redis).
- **Prêt pour Render** :
  - ✅ `/health` (readiness) et `/health/live`, `PORT` lu dans l'environnement, purges en tâche de fond avec verrou consultatif.
  - ❌ Pas de `render.yaml` ni de `Dockerfile` ; migrations manuelles (`go run ./cmd/migrate`) ; pas de `ProxyHeader` (H3) ; pas d'arrêt propre (pas de `app.Shutdown` sur SIGTERM, les WS sont coupées net au déploiement).
  - ❌ `HEBERGEMENT.md` annonce 14 migrations, il y en a 15.
  - ⚠️ L'offre gratuite de Render se met en veille après 15 min : elle coupe les WebSockets et les purges. À exclure pour le pilote.
- **Gestion de version** : tout le travail depuis le commit `4726609` est hors git (voir P0 #9).

---

## 6. UX/UI

Cible : chaleureuse et populaire, vert forêt, moutarde, crème, brillance, grand public comme Uber Eats ou Glovo.

**Ce qui est aligné** : le système de design est implémenté et documenté (palette, Baloo 2, Work Sans et Space Mono auto-hébergées, halo moutarde, balayage lumineux, contrastes corrigés), navigation basse à 3 onglets, icônes SVG en ligne, `prefers-reduced-motion` respecté. Le parcours de commande du partenaire en 4 étapes reprend la grammaire de Glovo.

**Écarts constatés dans le code** :

| Écart | Impact | Où |
| --- | --- | --- |
| Le destinataire doit **créer un compte** pour suivre son colis (et ne le peut pas si son numéro est déjà connu). Glovo ou Uber envoient un simple lien. | Le suivi client, argument de vente principal, est inutilisable dans le flux réel. | `app-client/src/Login.tsx`, `auth.go:221` |
| Pas de **landing** Fiyen pour vendre aux compagnies (offres, 3 paliers, démo, contact). | Rien à montrer au client pilote en dehors des démos HTML statiques. | — |
| `app-client` et `app-partenaire` ne sont **pas des PWA** (pas de manifeste ni de service worker ; seule `app-livreur` en a). | Pas d'installation sur l'écran d'accueil, pas de coquille hors ligne. | `app-client/public/`, `app-partenaire/` |
| Fond de carte avec le filigrane CARTO « API KEY REQUIRED » sur les 3 cartes. | Paraît cassé en démo client. | `CarteFlotte.tsx`, `CarteSuivi.tsx`, `CarteTrajet.tsx` |
| Règle `.icone` absente de `app-client` et `dashboard` (icônes noires à taille intrinsèque hors de la navigation). | Défaut visuel connu, non corrigé. | `app-client/src/index.css`, `dashboard/src/index.css` |
| Dashboard : pas d'action « annuler », « réassigner » ou « désactiver un livreur ». | Le dispatcheur du client pilote reste bloqué au premier imprévu. | `dashboard/src/pages/Courses.tsx`, `Livreurs.tsx` |
| Aucune **ETA** ni distance restante sur le suivi. | Côté grand public, c'est l'information la plus attendue. | `app-client/src/EcranClient.tsx` |
| Pas de **marque blanche** : le destinataire voit « Fiyen ». Décidé : chaque compagnie apparaît sous **son propre nom et logo** (P1, effort M : nom, logo et couleur d'accent par compagnie dans les apps client et partenaire, le reçu et le lien partagé). | Exigence du client pilote. | — |
| Feuilles CSS massives (`dashboard/src/index.css` : 1 778 lignes) sans découpage par composant. | Coût de maintenance, risque de régression visuelle. | — |

Non évalué faute d'affichage : le rendu réel sur un téléphone de 360 px, la qualité de la brillance et l'impression « grand public ». À faire lors d'une revue visuelle sur appareil.
