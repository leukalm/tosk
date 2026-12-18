# Feuille de route : ce qui manque pour la prochaine version

Ce document analyse l'état de Tosk après la version 0.2.0. Il liste les manques relevés dans le dépôt et propose quelques fonctionnalités. Il recommande enfin une version cible.

C'est une analyse, pas un engagement. La pertinence des idées reste à valider à la relecture.

## Méthode

L'analyse s'appuie uniquement sur le dépôt : `README.md` (la spécification produit), `CHANGELOG.md`, `CLAUDE.md`, le skill `plugin/skills/tosk/SKILL.md`, `.goreleaser.yaml` et le code de `internal/`. Chaque manque cite un fichier et un passage que l'on peut retrouver par recherche (`grep`).

Échelles utilisées :

- Valeur : haute (débloque un usage courant ou corrige une promesse non tenue), moyenne (confort ou robustesse), basse (cas rares).
- Effort : S (moins d'une journée), M (quelques jours), L (plus d'une semaine, avec conception).

## État actuel

- Dernière version publiée : 0.2.0 (`## [0.2.0] - 2026-11-14` dans `CHANGELOG.md`).
- La section `## [Unreleased]` contient déjà un changement cassant : le nom d'une étape `replace` devient `replace:<file>:<match>`. Elle contient aussi trois corrections (profils et `replace`, allocations concurrentes, position de Tosk dans le hook `post-checkout`).
- Le format de configuration n'est pas stable : « Before 1.0, the configuration format may change in a minor version » (`CHANGELOG.md`).
- Le cœur fonctionne : `sync`, `add`, `rm`, les six types d'étapes, les fournisseurs `port`, `counter` et scripts, les profils, Husky et Lefthook.

## Manques relevés

### M1. `tosk watch` n'existe que de nom

- Où : `internal/cli/run.go`, fonction `newWatch`, qui renvoie `errNotImplemented` (défini dans `internal/cli/root.go`). Le README le dit : « Planned, not implemented yet: `tosk watch` ». `CLAUDE.md` le rappelle : « `tosk watch` is not implemented (`errNotImplemented`) ».
- Effet : la commande apparaît dans `tosk --help` mais échoue. Un `git worktree remove` ou un `git worktree prune` faits à la main ne déclenchent rien.
- Valeur : haute pour les agents de code, qui créent et suppriment beaucoup de worktrees. Effort : L.

### M2. Les worktrees disparus ne libèrent pas leurs allocations

- Où : le README promet que `sync` « releases what belonged to worktrees that are gone » (section « How it works »). Le code ne le fait pas :
  - `internal/engine/engine.go`, `resolveAll` : `if wt.Bare || wt.Prunable || …` ignore les worktrees dont le dossier a disparu.
  - `internal/cli/rm.go` : `if !wt.Prunable {` saute `e.Remove`. La phase `remove` et `release` ne tournent donc pas pour un worktree déjà effacé.
  - `internal/engine/check.go` : `doctor` conseille « run `git worktree prune` ». Cette commande efface l'enregistrement (`config.worktree`) sans appeler `<script> release`.
- Effet : un fournisseur script (schéma de base de données, conteneur, compte de test) garde ses valeurs pour toujours si le worktree a été supprimé hors de `tosk rm`. C'est le cas normal avec Claude Code : « When Claude Code deletes a worktree itself at the end of a session, Tosk is not told » (README, section « Coding agents »).
- Valeur : haute (promesse du README non tenue). Effort : M. `state.Load` lit l'état par `git -C <dossier>`. Pour un dossier disparu, il faut lire `.git/worktrees/<id>/config.worktree` directement, avant le `prune`.

### M3. Paquets Homebrew et Scoop absents

- Où : `README.md` (« Homebrew and Scoop packages will follow »), `CHANGELOG.md` (« Homebrew and Scoop packages are not published »), `.goreleaser.yaml` (commentaire « Homebrew and Scoop packages are not published yet. They need the repositories leukalm/homebrew-tap and leukalm/scoop-bucket »).
- Effet : l'installation demande Go ou un téléchargement manuel. Le hook appelle `tosk` par le `PATH` : sans gestionnaire de paquets, un coéquipier a vite un binaire absent ou périmé.
- Valeur : moyenne. Effort : S pour la configuration GoReleaser (`brews`, `scoops`), plus la création des deux dépôts et d'un jeton.

### M4. Le format de configuration n'a pas de version

- Où : `internal/config/config.go`, struct `Config` (aucun champ `version`). `Parse` appelle `dec.KnownFields(true)`.
- Effet : une clé nouvelle fait échouer un binaire plus ancien avec « field … not found », sans dire qu'il faut mettre Tosk à jour. Un changement de sens, comme le renommage de `replace` dans `[Unreleased]`, ne peut pas être détecté.
- Valeur : haute avant 1.0. Effort : S.

### M5. Les changements cassants sont silencieux

- Où : `CHANGELOG.md`, section `[Unreleased]` : « The old name matches nothing and Tosk reports no error ». Dans `internal/engine/engine.go`, `merge` remplit `skip[name] = true` puis filtre avec `!skip[s.Name()]`. Un nom inconnu est ignoré sans message.
- Effet : après la mise à jour, `skip: [replace:.env]` ne retire plus rien. L'étape de base revient dans le profil sans avertissement.
- Valeur : haute pour la version qui publie ce changement. Effort : S (voir F3).

### M6. `tosk doctor` vérifie peu la configuration

- Où : `internal/cli/doctor.go` (`Short: "Check hook installation, git version, orphaned allocations"`) et `internal/engine/check.go` (quatre `FindingKind` : `Orphaned`, `Unreadable`, `Duplicate`, `Unprepared`).
- Non vérifié aujourd'hui :
  - Les fichiers créés par `copy`, `template` et `write` doivent être ignorés par git. Le README le dit : « Copied files must be gitignored, otherwise `git worktree remove` will refuse ». `doctor` ne le contrôle pas.
  - Les expressions `when:` et les règles `profile:` ne sont évaluées qu'à l'exécution (`expr.Eval` dans `internal/expr/expr.go`). Une erreur de syntaxe n'apparaît qu'au premier `git worktree add`, dans un hook.
  - Les noms de `skip` qui ne désignent aucune étape (M5).
  - Les fournisseurs scripts et les commandes `{{main}}/scripts/…` qui n'existent pas ou ne sont pas exécutables.
  - Les plages de `port` qui se chevauchent entre deux variables.
- Valeur : moyenne à haute. Effort : M.

### M7. Les étapes `run` ont peu d'options

- Où : `internal/engine/steps.go`, `stepRun` et `shell`.
  - Pas de délai maximal : `exec.CommandContext(ctx, sh, "-c", script)` ne s'arrête que sur Ctrl-C ou SIGTERM. Dans un hook lancé par un agent, une commande bloquée bloque `git worktree add`.
  - Toujours dans la racine : `cmd.Dir = c.WT.Path`. Pas d'option `dir:` pour un monorepo.
  - Sortie masquée sauf en cas d'échec (`_, _ = e.err.Write(output.Bytes())`). Pas de `--verbose` pour suivre un `npm ci` long.
  - Pas de variables d'environnement propres à l'étape (`env:`).
- Les autres types d'étapes (`copy`, `link`, `template`, `replace`, `write`) couvrent bien les besoins courants. Il manque surtout un moyen simple de fusionner un fichier `.env` (ajouter ou remplacer une clé sans regex).
- Valeur : moyenne. Effort : S par option.

### M8. Peu de fournisseurs d'allocation

- Où : `internal/engine/providers.go`, constantes `providerPort` et `providerCounter`. Tout le reste passe par un script.
- Manques courants pour des worktrees :
  - Un bloc de ports consécutifs (application, débogueur, base). Aujourd'hui il faut une variable `port` par service, chacune avec sa plage.
  - Une valeur aléatoire stable (secret de session, mot de passe de base jetable).
  - `portFree` n'essaie que `127.0.0.1`. Un service lié à une autre adresse peut ne pas être détecté selon le système.
- Valeur : moyenne. Effort : S à M.

### M9. Pas de sortie lisible par une machine

- Où : `internal/cli/ls.go` (`tabwriter.NewWriter`) et `internal/cli/var.go` (`fmt.Fprintf(out, "%s=%s\n", …)`).
- Effet : un agent ou un script doit analyser un tableau aligné. `tosk var` n'échappe pas les valeurs : un chemin avec une espace casse `eval "$(tosk var)"`. Le skill demande pourtant aux agents de lire ces valeurs (`PORT=$(tosk var port) npm run dev`, dans `SKILL.md`).
- Valeur : haute pour les agents. Effort : S.

### M10. Documentation et code en décalage

- `README.md`, section « Status » : « Beta (0.1) », alors que la version publiée est 0.2.0.
- `internal/config/config.go`, commentaire de `Phases` : `remove` « defaults to the reverse of `create` ». Ce comportement n'existe pas. Le champ `Target.RemoveDeclared` (`internal/engine/engine.go`) est calculé mais jamais lu.
- Le tableau « Commands » de `SKILL.md` ne liste pas `tosk skill`.
- Valeur : basse, mais ces écarts trompent les lecteurs et les agents. Effort : S.

### M11. Linux et Windows non éprouvés en usage réel

- Où : `README.md` (« Linux and Windows pass the test suite in CI but have not been used for real yet ») et `CHANGELOG.md`, « Known limitations ».
- Effet : les jonctions Windows (`internal/engine/link_windows.go`) et la recherche de `sh` (`shPath` dans `steps.go`) ne sont validées que par les tests.
- Valeur : haute pour une 1.0. Effort : M (scénarios manuels, retours d'utilisateurs).

## Fonctionnalités proposées

Chaque fonctionnalité indique sa valeur, son effort et ses dépendances.

### F1. Réconcilier les worktrees disparus (`tosk sync` et `tosk prune`)

- Quoi : `sync` détecte les worktrees `prunable`, lit leur état dans `.git/worktrees/<id>/config.worktree`, lance la phase `remove` quand elle ne touche pas le dossier, appelle `<script> release`, puis lance `git worktree prune`. Une commande `tosk prune` fait la même chose de façon explicite, avec `--dry-run`. `doctor` conseille `tosk prune` au lieu de `git worktree prune`.
- Pourquoi : tient la promesse du README (M2) et nettoie les worktrees d'agents supprimés par Claude Code.
- Valeur : haute. Effort : M.
- Dépendances : lecture de l'état sans dossier dans `internal/state`. Il faut décider quelles étapes `remove` peuvent tourner sans dossier (lancées depuis le worktree principal, par exemple).

### F2. Sortie JSON pour `ls` et `var`

- Quoi : `tosk ls --json`, `tosk var --json` et `tosk var --export` (lignes `export TOSK_PORT='8103'` correctement échappées).
- Pourquoi : les agents lisent ces valeurs à chaque session (M9).
- Valeur : haute. Effort : S.
- Dépendances : aucune dans le code. Mettre à jour `SKILL.md` et le README.

### F3. Un `doctor` qui valide la configuration

- Quoi : nouveaux contrôles dans `engine.Check` :
  - analyse des expressions `when:` et `profile:` sans les évaluer ;
  - noms de `skip` qui ne désignent rien, avec une suggestion pour l'ancien nom `replace:<file>` ;
  - fichiers créés par les étapes et non ignorés par git (`git check-ignore`) ;
  - scripts introuvables ;
  - plages de ports qui se chevauchent.
- Pourquoi : les erreurs apparaissent aujourd'hui dans un hook, sans surveillance (M5, M6).
- Valeur : haute. Effort : M.
- Dépendances : une fonction d'analyse seule dans `internal/expr` (aujourd'hui seul `Eval` est exposé). Le contrôle des `skip` devrait être livré dans la même version que le renommage de `replace`.

### F4. Version du format de configuration

- Quoi : une clé `version: 1` facultative dans `.tosk.yml`. Un binaire trop ancien affiche « this .tosk.yml needs Tosk X or newer ». `tosk init` écrit la clé.
- Pourquoi : M4. C'est le prérequis pour promettre la stabilité du format en 1.0.
- Valeur : haute. Effort : S.
- Dépendances : aucune. À décider avant 1.0, car l'ajouter ensuite serait plus difficile.

### F5. Options des étapes `run` : `timeout`, `dir`, `env`, et `--verbose`

- Quoi : `run: { cmd: npm ci, timeout: 10m, dir: web, env: { NODE_ENV: test } }`, et `tosk sync --verbose` pour voir la sortie en direct.
- Pourquoi : M7. Un hook bloqué bloque `git worktree add` et donc l'agent qui l'a lancé.
- Valeur : moyenne (haute pour `timeout`). Effort : S pour chaque option.
- Dépendances : `dir` doit passer par `os.Root` (`engine.roots`) pour garder le modèle de sécurité. `env` doit utiliser `ShellExpand` ou `Expand` selon `CLAUDE.md`, « Security model ». Ajouter les cas à `internal/engine/security_test.go`.

### F6. `tosk watch`

- Quoi : un démon qui lit le flux trace2 de git (comme prévu par le README) et lance `sync` ou F1 quand un worktree apparaît ou disparaît.
- Pourquoi : M1. Il couvre les suppressions faites hors de Tosk.
- Valeur : haute. Effort : L (démon, démarrage au login, trois systèmes d'exploitation).
- Dépendances : F1, car `watch` doit savoir libérer un worktree disparu. Avec F1 et un `tosk sync` au démarrage du shell ou de l'IDE, une grande partie du besoin est déjà couverte. `watch` peut donc attendre après 0.3.0.

### F7. Nouveaux fournisseurs : bloc de ports et secret aléatoire

- Quoi : `port` accepte `count: 3` et alloue un bloc contigu (`{{port}}`, `{{port_1}}`, `{{port_2}}`). Un fournisseur `random` (`length`, `charset`) garde une valeur stable par worktree.
- Pourquoi : M8. Un service avec base et débogueur demande aujourd'hui trois variables et trois plages.
- Valeur : moyenne. Effort : S pour `random`, M pour les blocs.
- Dépendances : convention de nommage des variables dérivées, et `doctor` (F3) pour les chevauchements.

### F8. Publication Homebrew et Scoop

- Quoi : sections `brews` et `scoops` dans `.goreleaser.yaml`, dépôts `leukalm/homebrew-tap` et `leukalm/scoop-bucket`.
- Pourquoi : M3. Le hook suppose `tosk` sur le `PATH` de chaque coéquipier.
- Valeur : moyenne. Effort : S.
- Dépendances : création des deux dépôts et d'un jeton dans les secrets du dépôt. Action humaine requise.

## Classement

| Réf. | Sujet | Valeur | Effort | Dépend de |
|---|---|---|---|---|
| F2 | JSON pour `ls` et `var` | haute | S | aucune |
| F4 | Version du format | haute | S | aucune |
| M10 | Corrections de documentation | basse | S | aucune |
| F3 | `doctor` valide la config | haute | M | analyse seule dans `internal/expr` |
| F1 | Réconcilier les worktrees disparus | haute | M | lecture d'état sans dossier |
| F5 | Options de `run` | moyenne | S | modèle de sécurité |
| F8 | Homebrew et Scoop | moyenne | S | dépôts et jeton |
| F7 | Bloc de ports, `random` | moyenne | S–M | F3 |
| F6 | `tosk watch` | haute | L | F1 |

Les gains rapides sont F2, F4 et M10. F1 et F3 apportent le plus de valeur pour un effort moyen. F6 vient en dernier : il coûte cher et dépend de F1.

## Recommandation : version 0.3.0

La prochaine version devrait être 0.3.0, pas 1.0.

Pourquoi pas 1.0 :

- `[Unreleased]` change déjà le format (nom des étapes `replace`). La 1.0 doit figer le format, et il bouge encore.
- Le format n'a pas de version (M4). Sans F4, la 1.0 ne pourrait pas faire évoluer la configuration proprement.
- Une promesse du README n'est pas tenue (M2) et une commande visible ne fait rien (M1).
- Linux et Windows n'ont pas été utilisés en conditions réelles (M11).

Un changement cassant avant 1.0 demande une version mineure (`CHANGELOG.md` : « may change in a minor version »). Le renommage de `replace` impose donc au minimum 0.3.0.

Contenu proposé pour 0.3.0 :

1. Le contenu actuel de `[Unreleased]`.
2. F3, au moins le contrôle des noms de `skip`, pour rendre visible le changement cassant de `replace`.
3. F4, la version du format.
4. F2, la sortie JSON, avec la mise à jour du skill.
5. F1, la réconciliation des worktrees disparus.
6. M10, la mise à jour de la documentation.
7. F8 si les dépôts de paquets sont prêts. Sinon, en 0.3.x.

Après 0.3.0 : F5 et F7 en 0.4.0, puis F6.

Critères proposés pour 1.0 :

- format versionné (F4), sans changement cassant prévu ;
- toutes les promesses du README tenues (F1, et F6 ou une section « Status » qui retire `watch` de la feuille de route) ;
- usage réel confirmé sous Linux et Windows ;
- installation par Homebrew et Scoop.

## Hors périmètre

Ce document ne modifie ni le code ni le comportement de la CLI. Il ne crée aucun ticket. Les efforts sont des estimations : ils seront à revoir au moment de concevoir chaque fonctionnalité.
