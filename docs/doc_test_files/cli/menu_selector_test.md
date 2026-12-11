# Tests du sélecteur de menu (`menu_selector_test.go`)

Fichier source associé : `test/cli/menu_selector_test.go`

## Description

Vérifie les comportements du composant partagé `SelectMenuItem`, indépendamment des vues qui l'utilisent.

## Tests couverts

1. **`TestMenuSelectorGroupsAndDisabledItems`** : contrôle le rendu des groupes `Diagnostic`, `Paramètres` et `Navigation`, la mention `indisponible`, l'affichage de la raison, le refus de valider une option désactivée et la possibilité de passer à l'action suivante avec les flèches.
2. **`TestMenuSelectorTextModeCustomPromptAndCancel`** : vérifie le prompt personnalisé du menu principal, la conservation des groupes en mode texte, l'annulation avec `q` et le retour d'un choix vide pour une touche inconnue afin que la vue conserve son comportement historique.

Les tests génériques de `ApplyMenuKeys`, de `RenderMenuLines` et le nouveau cas « touche inconnue + Entrée » sont également couverts dans [`conflict_view_test.md`](conflict_view_test.md). Le scénario PTY `test_cli_pty_action_menu_arrows_shortcuts_and_invalid_key` valide le vrai terminal interactif.
