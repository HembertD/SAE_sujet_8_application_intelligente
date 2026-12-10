# Sélecteur de Menu (MenuSelector)

Fichier source associé : src/cli/ui/menu_selector.go

## Description

`SelectMenuItem` affiche une liste d'actions (fichiers, choix de résolution…) dans un cadre au style du sélecteur de commits (`SelectCommit`, voir `selector.md`). La navigation se fait aux flèches ou par la touche de l'action. Il est utilisé par l'écran des conflits (`conflict_view.go`).

## Responsabilités

- en terminal interactif, passer le terminal en mode touche par touche (`stty -echo -icanon min 1`) et le restaurer à la sortie, comme `SelectCommit` ;
- dessiner le cadre (`RenderMenuLines`) : titre, consigne « Naviguer : [↑/↓] ou touche • Valider : [Entrée] », entrée sélectionnée surlignée (`❯`), et en bas la ligne d'aide (`Detail`) de cette entrée ;
- interpréter les touches (`ApplyMenuKeys`) :
  - `↑` / `↓` (ou `k` / `j` si aucune action n'utilise ces touches), `Début` / `Fin` déplacent la sélection ;
  - la touche d'une action y place le curseur, et `Entrée` valide ;
  - `Échap` seul, `q` (si aucune action n'a la touche `Q`) ou `Ctrl+C` renvoient la touche d'annulation (`cancelKey`) ;
  - plusieurs touches arrivées dans la même lecture (« `1` puis Entrée », séquences fléchées collées) sont traitées dans l'ordre ;
- hors terminal (tests, sortie redirigée, Windows sans `stty`), se replier sur un menu texte (`selectMenuItemText`) : la liste `[touche] libellé`, puis « Votre choix (1-3/V/R) : ». Une saisie inconnue affiche « Choix non reconnu. » et redemande. Le comportement reste donc scriptable (tests Go, E2E).

## Points clés

- **Même ergonomie que les release notes** : les écrans à choix multiples partagent le style et les touches de `SelectCommit`.
- **Pas de validation implicite** : taper une touche déplace seulement le curseur. Une action qui modifie le dépôt demande en plus la confirmation `[o/N]` de l'écran appelant.
- **Testabilité** : `menuInteractive` est une variable que les tests forcent à `false`. `ApplyMenuKeys` et `RenderMenuLines` sont des fonctions pures, testées sans terminal.

## Rôle dans l’architecture

Composant d'interface générique : il renvoie seulement la touche choisie. C'est la vue appelante qui décide quoi en faire.

## Commentaires de fonction (dupliqués du code source)

- `MenuItem` : une entrée de menu : `Key` (touche qui la choisit), `Label` (libellé) et `Detail` (ligne d'aide affichée quand l'entrée est sélectionnée).
- `SelectMenuItem()` : Affiche le menu et renvoie la touche de l'entrée choisie (sélecteur au clavier en terminal, menu texte sinon).
- `selectMenuItemText()` : Repli sans terminal : liste et saisie d'une touche.
- `compactKeys()` : Résume les touches numériques consécutives (`1/2/3/V/R` → `1-3/V/R`).
- `selectMenuItemRaw()` : Gère la navigation au clavier. `ok=false` si le terminal n'a pas pu passer en mode touche par touche (repli texte).
- `ApplyMenuKeys()` : Applique une lecture clavier (touches et séquences d'échappement, dans l'ordre). Renvoie la nouvelle sélection et la touche validée ou annulée.
- `RenderMenuLines()` : Dessine le cadre du menu, dans le style de `SelectCommit`.
