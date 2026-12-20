# Démarrage rapide

Cette page suffit pour lancer Gitelligence et générer votre premier message de commit. Pour une présentation détaillée de chaque option, consultez le [tutoriel complet](prise-en-main.md).

## Prérequis minimaux

- Git installé et configuré (`git --version`).
- Python 3.10 ou plus récent.
- Go 1.22 ou plus récent pour compiler le CLI.
- Un accès à un serveur Ollama (celui de l’IUT ou un serveur local via Docker).

## 1. Copier la configuration

À la racine du dépôt Gitelligence :

```bash
cp .env.exemple .env
```

Le fichier `.env` contient les réglages de l’application. Il ne doit pas être versionné.

## 2. Préparer le backend Python

```bash
python scripts/setup_python_env.py
```

Cette commande crée un environnement virtuel `.venv` et installe les dépendances du backend. Le CLI Go détecte automatiquement cet environnement.

> **Astuce** : si vous utilisez déjà un environnement Python, définissez `PYTHON_BIN=/chemin/vers/votre/python` dans le `.env` à la place.

## 3. Compiler le CLI

```bash
cd src/cli
go build -o git-generator .
```

Vous obtenez un exécutable unique `git-generator` dans `src/cli`.

## 4. Lancer l’application

Depuis le dépôt que vous souhaitez analyser :

```bash
/path/vers/git-generator
```

Ou, si vous êtes dans `src/cli` et que vous voulez analyser un autre dépôt :

```bash
./git-generator --repo /chemin/vers/mon-projet
```

Au démarrage, l’application vérifie l’environnement Python, lit l’état Git du dépôt cible, puis affiche le menu principal.

Pour consulter l’aide ou la version sans lancer l’interface :

```bash
./git-generator --help
./git-generator --version
```

## 5. Générer votre premier commit

1. Assurez-vous d’avoir des modifications à commiter.
2. Choisissez l’option **1 — Générer un message de commit**.
3. Si aucune modification n’est indexée, répondez `o` pour laisser Gitelligence exécuter `git add -A`.
4. Lisez le tableau des fichiers détectés, puis la proposition de message.
5. Appuyez sur `V` pour valider et créer le commit.
6. Répondez `o` si vous souhaitez aussi pousser le commit vers le dépôt distant.

**Interface terminal (CLI / TUI)**

![Proposition de commit générée (CLI/TUI)](../assets/images/utilisateur/commit-proposition.png)

*Capture d’une proposition de message de commit dans l’interface terminal.*

**Interface graphique (GUI Wails)**

![Proposition de commit générée (GUI Wails)](../assets/images/utilisateur/commit-proposition-GUI.png)

*Capture d’une proposition de message de commit dans l’interface graphique Wails.*

## Et ensuite ?

- [Configuration](configuration.md) : URL Ollama, modèle, timeout, Docker, notifications.
- [Générer un message de commit](generer-un-commit.md) : toutes les actions disponibles.
- [Générer des release notes](generer-des-release-notes.md) : créer un changelog entre deux tags.
- [Dépannage](depannage.md) : résoudre les erreurs les plus fréquentes.
