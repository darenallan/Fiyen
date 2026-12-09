# Brief Fiyen — 09/12/2026

Décisions du 09/12 : numéro du destinataire conservé chiffré, jamais donné au livreur ; mobile money uniquement ; paliers et compagnies gérés par l'admin Fiyen ; chaque compagnie sous son propre nom (le client pilote n'est pas Elgo).

Détails, fichiers et lignes : voir `AUDIT_FIYEN.md`.

## État global

Le socle est solide : backend Go bien cloisonné par compagnie, 175 tests d'intégration, CI, suivi GPS temps réel, preuve de livraison, reçus, portail partenaire, système de design vert, moutarde et crème appliqué.

**Mais on ne peut pas encore le vendre au client pilote.** Le livreur ne peut joindre **aucun** destinataire de commande partenaire : pas d'appel ni de SMS, chat réservé aux comptes, et numéro stocké seulement haché. Le suivi client exige un compte que l'on refuse de créer. Les annulations et réassignations manquent côté compagnie. Le paiement mobile money (seul moyen retenu) n'existe pas. L'app Android n'a jamais tourné sur un téléphone.

## Top 5 des urgences

1. **Contact masqué livreur ↔ destinataire** : stocker le numéro chiffré, brancher appel et SMS masqués (Africa's Talking). Effort L.
2. **Lien de suivi en direct sans compte**, envoyé au destinataire. Effort M.
3. **Cycle de vie** : annulation par la compagnie, réassignation, échec de livraison avec motif, transitions par rôle. Effort M.
4. **Paiement mobile money** (seul moyen retenu) via un agrégateur Orange / Moov. Effort L.
5. **Router les endpoints orphelins** (particuliers, tarif au kg, poids : 404 aujourd'hui), **commiter** le travail en attente, tester l'APK sur des téléphones d'entrée de gamme. Effort S puis M.

## Top 5 des failles

1. **H1** : le destinataire ou le partenaire continue de suivre le livreur après la livraison, jusqu'à son domicile (`handlers/tracking.go:168-217`).
2. **H2** : hash du téléphone SHA-256 sans secret, réversible en quelques secondes (`util/hash.go:13`). Passer en HMAC avec pepper et normaliser en E.164.
3. **H3** : rate limiting faussé derrière le proxy de Render (pas de `ProxyHeader`, compteur en mémoire) (`cmd/api/main.go:51`).
4. **M1** : une compagnie obtient le nom de n'importe quel destinataire à partir de son numéro (`handlers/destinataires.go:21`).
5. **M2 et M4** : création de compagnie ouverte à tous ; un livreur peut annuler seul une course (`main.go:79`, `models.go:53`).

## Plan sur 2 semaines

| Jours | Travail |
| --- | --- |
| J1 | Commit et branche. Correctifs H1, H3, M1, M4, M6, M7, L1, L2 (tous de taille S). Router les endpoints orphelins. |
| J2-J3 | H2 et normalisation E.164, avec re-hachage. Stockage chiffré du numéro destinataire (migration 0016). |
| J4-J5 | Lien de suivi public en direct (`/suivi/:jeton`, carte légère + statut), envoyé à la création de la commande. |
| J6-J7 | Cycle de vie : annulation compagnie, réassignation, `echec_livraison`, transitions par rôle, actions dans le dashboard. |
| J8 | Mobile money : choix de l'agrégateur, modèle de paiement sur la course, webhook signé (intégration complète hors de ces 2 semaines). |
| J9 | APK Expo sur 2 ou 3 téléphones réels : arrière-plan, batterie, données. Réglages GPS selon l'état du livreur. |
| J10 | Déploiement Render (blueprint, migrations au déploiement, offre payante), clé de tuiles, revue visuelle sur mobile, démo au client pilote. |

Hors de ces 2 semaines : passerelle voix et SMS (dépend du contrat Africa's Talking), rôle dispatcheur, back-office admin Fiyen (création des compagnies, saisie des 3 paliers), facturation, marque propre à chaque compagnie.
