# Sélecteur de Menu (MenuSelector)

Fichier source associé : `src/cli/ui/menu_selector.go`

## Description

`SelectMenuItem` est le composant de navigation partagé par le menu principal, la configuration, les propositions de commit, les release notes et les écrans de conflits. Il affiche les actions dans un cadre au style de `SelectCommit`, avec navigation aux flèches et raccourcis historiques.

## Responsabilités

- en terminal interactif, passer le terminal en mode touche par touche (`stty -echo -icanon min 1`) et restaurer l'état à la sortie ;
- dessiner le cadre (`RenderMenuLines`) : titre, groupes éventuels (`Group`), entrée sélectionnée surlignée (`❯`) et ligne d'aide (`Detail`) de cette entrée ;
- conserver le prompt propre à chaque vue grâce au paramètre optionnel `customPrompt`, afin de ne pas casser les parcours existants ;
- interpréter les touches (`ApplyMenuKeys`) :
  - `↑` / `↓` (ou `k` / `j` si aucune action n'utilise ces touches), `Début` / `Fin` déplacent la sélection ;
  - la touche d'une action y place le curseur, et `Entrée` valide ;
  - une touche inconnue suivie d'Entrée ne valide **pas** l'action courante ;
  - `Échap`, `q` (si aucune action n'a la touche `Q`) ou `Ctrl+C` renvoient `cancelKey` ;
  - plusieurs touches arrivées dans la même lecture sont traitées dans l'ordre ;
- afficher une option désactivée avec la mention `indisponible` et sa `Reason`, sans permettre sa validation ;
- hors terminal (tests, sortie redirigée, Windows sans `stty`), se replier sur un menu texte avec les mêmes touches et prompts. Le raccourci `cancelKey` reste accepté.

## Points clés

- **Design system commun** : les vues déclarent leurs `MenuItem` ; elles ne dupliquent plus le rendu et la lecture clavier.
- **Raccourcis conservés** : une touche déplace le curseur, Entrée valide. Les séquences historiques comme `T` puis Entrée restent donc fonctionnelles.
- **Validation explicite** : une action qui modifie le dépôt demande en plus la confirmation de la vue appelante.
- **Testabilité** : `ApplyMenuKeys` et `RenderMenuLines` sont des fonctions pures testées sans terminal ; la suite PTY couvre le véritable mode interactif.

## Rôle dans l’architecture

Composant d'interface générique : il renvoie seulement la touche choisie. La vue appelante conserve le dispatch et les gardes-fous métier.

## Commentaires de fonction (dupliqués du code source)

- `MenuItem` : une entrée de menu : `Key`, `Label`, `Detail`, `Color`, ainsi que `Group`, `Disabled` et `Reason` pour les menus groupés et les actions indisponibles.
- `SelectMenuItem()` : Affiche le menu et renvoie la touche choisie, avec prompt personnalisé optionnel.
- `selectMenuItemText()` : Repli sans terminal : liste et saisie d'une touche.
- `compactKeys()` : Résume les touches numériques consécutives (`1/2/3/V/R` → `1-3/V/R`).
- `selectMenuItemRaw()` : Gère la navigation au clavier. `ok=false` si le terminal n'a pas pu passer en mode touche par touche.
- `ApplyMenuKeys()` : Applique une lecture clavier, y compris flèches, raccourcis, entrées inconnues et options désactivées.
- `RenderMenuLines()` : Dessine le cadre du menu, ses groupes et la description de l'entrée sélectionnée.
