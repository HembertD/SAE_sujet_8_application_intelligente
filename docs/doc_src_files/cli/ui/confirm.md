# `src/cli/ui/confirm.go`

Composant interactif de confirmation booléenne `[ ✔ Oui ]  [ ✗ Non ]`.

## Rôle

Remplacer les invites texte brutes par un sélecteur de confirmation moderne et homogène sur tous les écrans (indexation `git add -A`, `git push`, gestion Docker, résolution de conflits, enregistrement du modèle).

## Comportement

- **En terminal interactif (TTY)** : bascule en mode brut natif (`EnterRawMode`) ; navigation via `←`/`→`, `Tab`, `Espace`, `h`/`l`, sélection directe `o`/`n`/`y`, validation par `Entrée`, annulation sécurisée (`false`) par `Échap` ou `Ctrl+C`.
- **Hors terminal (tests, redirections)** : repli automatique vers une lecture ligne `[O/n]` ou `[o/N]` sur `*bufio.Reader`.

## Fonctions exportées

- `Confirm(reader *bufio.Reader, question string, defaultYes bool) bool`
- `ApplyConfirmKeys(input []byte, current bool) (bool, bool)` (testable unitairement)
