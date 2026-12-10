# Consignes pour Codex — Toolé (volet livraison)

**Lis d'abord `CLAUDE.md`** : c'est la source de vérité du projet (décisions
actées, sécurité, système de design, pièges connus). Ce fichier n'ajoute que
les règles de travail à deux.

## Organisation

- **Claude Code dirige, Codex exécute.** Chaque tâche arrive avec une consigne
  écrite : périmètre (fichiers autorisés), critères d'acceptation, tests à faire
  passer. Ne sors pas de ce périmètre ; si la tâche l'exige, arrête-toi et
  explique pourquoi dans ton compte rendu plutôt que d'élargir seul.
- Tu travailles dans le dossier qu'on te donne (souvent un *worktree* Git
  dédié). **Ne fais ni commit, ni push, ni changement de branche** : Claude
  relit le diff, lance les tests et commite.
- Termine toujours par un **compte rendu** : fichiers modifiés, ce qui a été
  vérifié (commandes lancées et leur résultat réel), ce qui ne l'a pas été.
  N'affirme jamais qu'un test passe sans l'avoir lancé.

## Règles non négociables (résumé de CLAUDE.md)

- **Jamais de simulation ni de donnée fictive** : pas de faux prix, faux numéro,
  fausse passerelle SMS/paiement. Un service absent échoue explicitement.
- **Masquage** : aucun numéro en clair, le destinataire ne voit jamais
  l'identité du livreur.
- **Ne touche pas** aux libellés `fiyen/telephone/...` ni au `slug`
  `fiyen-livreur` (voir CLAUDE.md, « Nom »).
- Pas de Tailwind ni de shadcn : CSS maison et variables existantes.
- Icônes en SVG inline, pas d'emoji. Textes de l'interface en français.
- Commentaires en français, qui disent **pourquoi**, comme le code existant.
- Go : `gofmt`, `go vet`, tests d'intégration avec `TOOLE_TESTS_INTEGRATION=1`.
  Fronts : `npx tsc -b --noEmit` (pas `tsc --noEmit`, qui ne vérifie rien ici).
- `app-livreur-mobile` est en Expo SDK 57 : lis son `AGENTS.md` avant d'y écrire.
