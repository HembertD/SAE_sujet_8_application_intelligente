# Prise en main de l’interface

Gitelligence propose deux interfaces locales partageant le même backend Python :

- une **interface terminal interactive (CLI / TUI)** pilotable au clavier (`git-generator`) ;
- une **interface graphique de bureau (GUI Wails)** (`gitelligence-gui`).

## Lancer l’application

### En ligne de commande (CLI / TUI)

```bash
./git-generator
```

Par défaut, l’application analyse le dossier courant. Pour analyser un autre dépôt :

```bash
./git-generator --repo /chemin/vers/mon-projet
```

L’option `--app-dir` permet de préciser la racine de Gitelligence si le binaire a été copié ailleurs :

```bash
./git-generator --repo /chemin/vers/mon-projet --app-dir /chemin/vers/Gitelligence
```

### En interface graphique (GUI Wails)

Après compilation des assets web (`make build-gui-frontend`), lancez la fenêtre graphique avec les mêmes options `--repo` et `--app-dir` :

```bash
go -C src/gui run . --repo /chemin/vers/mon-projet --app-dir /chemin/vers/Gitelligence
```

Pour afficher l’aide intégrée ou la version sans lancer l’interface :

```bash
./git-generator --help
./git-generator --version
```

## Options de la ligne de commande

| Option | Description |
|---|---|
| `-h`, `--help` | Affiche l’aide intégrée et quitte avec le code `0`, sans lancer Python ni l’interface. |
| `-v`, `--version` | Affiche la version de Gitelligence et quitte avec le code `0`. |
| `--repo <chemin>` | Dépôt Git à analyser. Par défaut, le répertoire courant. Option d’utilisation normale. |
| `--app-dir <chemin>` | Racine de Gitelligence, là où se trouve le `.env`. Détectée automatiquement dans la plupart des cas. Option d’utilisation normale. |
| `--python-bin <chemin>` | Interpréteur Python explicite : surcharge `PYTHON_BIN` du `.env` et le `.venv`. Exécute le vrai backend Python, sans simulation. Option d’utilisation normale. |
| `--model <nom>` | Modèle Ollama pour cette session : remplace `OLLAMA_MODEL` sans modifier le `.env`. Sa présence sur le serveur est vérifiée au démarrage. Option d’utilisation normale. |
| `--docker-llm` | Utilise le serveur Ollama local via Docker. Option d’utilisation normale, accessible sans `--dev`. |
| `--dev` | Mode développeur : autorise uniquement les options de simulation. |
| `--mockIA` | Bouchon de test : renvoie des réponses fictives, sans analyse réelle du diff. Requiert `--dev`. |
| `--mockInterface` | Bouchon de test : interface fictive, sans Git ni Python. Requiert `--dev`. |

### Décision sur le périmètre `--dev`

Les options se divisent en deux catégories :

- **Utilisation normale**, accessible sans `--dev` : `--repo`, `--app-dir`, `--docker-llm`, `--python-bin`, `--model`. Elles exécutent toutes le vrai backend et produisent un résultat réel. `--python-bin` est utile en CI, dans un conteneur ou avec un environnement Python existant, sans modifier le `.env`.
- **Développement / tests**, protégées par `--dev` : `--mockIA` et `--mockInterface`. Elles renvoient des données fictives et ne produisent jamais un résultat réel.

> **Attention** : seuls `--mockIA` et `--mockInterface` sans `--dev` provoquent une erreur bloquante. `--python-bin`, `--model`, `--docker-llm`, `--repo` et `--app-dir` restent utilisables directement.

**Interface terminal (CLI / TUI)**

![Menu principal (CLI/TUI)](../assets/images/utilisateur/menu-principal.png)

*Capture du menu principal dans le terminal avec un dépôt de démonstration.*

**Interface graphique (GUI Wails)**

![Tableau de bord principal (GUI Wails)](../assets/images/utilisateur/menu-principal-GUI.png)

*Capture du tableau de bord principal dans l’interface graphique Wails.*

## Comprendre la bannière

En haut de l’écran, la bannière affiche :

- le chemin du dépôt analysé ;
- la branche Git courante ;
- le nombre de fichiers indexés (`Staged`) ;
- le nombre de fichiers non indexés (`Non-staged`) ;
- pendant un merge, rebase, cherry-pick ou revert, l’opération en cours et le nombre de fichiers en conflit.

Si aucun dépôt Git n’est détecté, un avertissement s’affiche. Vérifiez alors le chemin passé à `--repo`.

## Le menu principal

| Option | Description |
|---|---|
| `1` | Générer un message de commit. |
| `2` | Générer les release notes entre deux commits. |
| `3` | Résoudre les conflits d’un merge, rebase, cherry-pick ou revert (voir [Conflits Git](conflits-git.md)). |
| `4` | Configuration et diagnostics. |
| `5` ou `q` | Quitter l’application. |

Tapez le chiffre correspondant et validez avec `Entrée`. Une entrée vide relance simplement la ligne de saisie.

## Modes spéciaux

### Mode démonstration

```bash
./git-generator --dev --mockInterface
```

Ce mode est **réservé au développement, aux tests et aux démonstrations**. L’interface utilise des données fictives : aucun appel à Git ni à Python n’est effectué. Il permet de présenter l’application sans prérequis, mais ne traite pas votre dépôt réel.

### Mode IA simulée

```bash
./git-generator --dev --mockIA
```

Ce mode est lui aussi **réservé au développement, aux tests et aux démonstrations**. Git et Python sont bien utilisés, mais le modèle est remplacé par un bouchon qui renvoie des réponses **fictives et prédéfinies** : aucun modèle de langage ne tourne localement et le diff n’est pas réellement analysé. Il ne produit donc pas de vrai message de commit.

Pour utiliser Gitelligence en local sans le serveur de l’IUT, configurez plutôt un serveur Ollama avec Docker (`--docker-llm` ou `USE_DOCKER_LLM=true`), comme expliqué dans la page [Ollama et Docker](ollama-et-docker.md).

## Sortir proprement

Utilisez l’option `4` ou appuyez sur `Ctrl+C`. L’application restaure le curseur et le terminal avant de quitter.

## Captures d’écran

Les captures de ce guide ont été réalisées à partir d’un dépôt Git de démonstration, avec l’application réelle. Les fichiers du dépôt de démonstration sont fictifs et ne contiennent aucune donnée sensible.
