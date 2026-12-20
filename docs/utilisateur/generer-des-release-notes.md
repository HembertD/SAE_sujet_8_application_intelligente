# Générer des release notes

L’option **2 — Générer les Release Notes** crée un changelog Markdown à partir de l’historique Git. Le modèle regroupe les commits par catégories : nouveautés, corrections, documentation, etc.

## Déroulé complet

### 1. Choisir l’option 2

Depuis le menu principal, tapez `2` et validez avec `Entrée`.

L’application charge l’historique complet des commits du dépôt cible.

### 2. Sélectionner le point de départ

Un sélecteur interactif affiche les commits les plus récents.

| Touche | Action |
|---|---|
| `↑` / `↓` ou `j` / `k` | Déplacer le curseur. |
| `Page Up` / `Page Down` | Avancer ou reculer d’un bloc. |
| `g` / `G` | Aller au début / à la fin de l’historique. |
| `Entrée` | Valider le commit sélectionné. |
| `q` ou `Échap` | Annuler la sélection. |

Choisissez le commit ou le tag qui marque le **début** de la version. Il s’agit souvent du tag de la version précédente, par exemple `v0.1.0`.

**Interface terminal (CLI / TUI)**

![Sélection du commit de départ (CLI/TUI)](../assets/images/utilisateur/release-notes-selection.png)

*Capture du sélecteur de commits utilisé pour choisir le point de départ dans le terminal.*

**Interface graphique (GUI Wails)**

![Sélection des bornes de release notes (GUI Wails)](../assets/images/utilisateur/release-notes-selection-GUI.png)

*Capture de la sélection des bornes de commits dans l’onglet Release Notes (GUI Wails).*

### 3. Sélectionner le point d’arrivée

Le même sélecteur s’affiche une seconde fois. Le curseur est placé sur le commit le plus récent (`HEAD`), ce qui correspond en général à la version que vous voulez publier.

Validez avec `Entrée`, ou choisissez un commit antérieur si vous voulez générer les notes d’une version intermédiaire.

### 4. Lire le résultat

L’application interroge le modèle avec l’intervalle sélectionné, puis affiche le changelog dans une carte dédiée.

**Interface terminal (CLI / TUI)**

![Résultat des release notes (CLI/TUI)](../assets/images/utilisateur/release-notes-result.png)

*Capture du changelog généré entre deux versions dans le terminal.*

**Interface graphique (GUI Wails)**

![Résultat des release notes (GUI Wails)](../assets/images/utilisateur/release-notes-result-GUI.png)

*Capture du changelog généré entre deux versions dans l’onglet Release Notes (GUI Wails).*

Exemple de sortie :

```markdown
# Release Notes (v0.1.0 ➔ v0.2.0)

### 🚀 Nouveautés (Features)
- [654aecc] feat(auth): ajout de l’écran de connexion

### 🐛 Corrections de bogues (Fixes)
- [d8e8ce8] fix(auth): correction de la validation du formulaire

### 📚 Documentation & Maintenance
- [133e31d] docs: ajout du guide de démarrage
```

### 5. Enregistrer le fichier

Deux options sont proposées :

| Touche | Action |
|---|---|
| `S` | Enregistrer le résultat dans `release-notes/<départ>_<arrivée>.md` à la racine du dépôt analysé. |
| `R` | Revenir au menu principal sans enregistrer. |

Chaque intervalle produit **son propre fichier**, par exemple `release-notes/v1.0.0_v1.1.0.md` ou `release-notes/v1.1.0_e4f5a6b.md` :

- le tag est utilisé quand la borne en possède un, sinon le SHA court ;
- les caractères interdits dans un nom de fichier sont remplacés par `-` ;
- le dossier `release-notes/` est créé automatiquement s’il n’existe pas ;
- le fichier est toujours écrit à la racine du dépôt, même si `--repo` désigne un sous-dossier.

Les versions précédentes ne sont donc pas écrasées. Le fichier n’est pas commité automatiquement : vous pouvez le relire, le modifier, puis l’ajouter à votre commit avec `git add`.

## Bonnes pratiques

- Utilisez des tags Git pour délimiter clairement vos versions.
- Vérifiez que les messages de commit respectent la convention *Conventional Commits* : le changelog n’en sera que plus lisible.
- Relisez toujours le résultat avant de le publier : le modèle peut reformuler ou omettre un commit.
- Pour une version précise, sélectionnez explicitement le tag de départ et le tag d’arrivée.

## Erreurs fréquentes

| Message | Cause probable | Solution |
|---|---|---|
| `Aucun commit trouvé dans ce dépôt Git.` | Le dépôt est vide. | Créez au moins un commit puis relancez. |
| `Erreur de Génération des Release Notes` | Serveur Ollama indisponible ou modèle absent. | Utilisez l’option `T` du menu Configuration. |
| `Sauvegarde Impossible` | La génération a échoué ou le fichier n’est pas accessible en écriture. | Générez à nouveau, puis vérifiez les droits du dossier. |

Pour plus de détails, consultez la page [Dépannage](depannage.md).
