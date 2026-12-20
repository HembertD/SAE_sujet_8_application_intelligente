# Installation et prérequis

Cette page décrit l’installation complète de Gitelligence. Si vous voulez seulement lancer l’application rapidement, commencez par le [démarrage rapide](demarrage-rapide.md).

## Prérequis logiciels

| Composant | Version recommandée | Rôle |
|---|---|---|
| Git | Version récente | Fournit le dépôt à analyser et les commandes `diff`, `add`, `commit`, `push`. |
| Python | 3.10 ou plus récent | Backend : analyse du diff, appel au modèle, génération du message. |
| Go | 1.22 ou plus récent | Compilation du CLI et de l’interface terminal. |
| Ollama | Serveur distant IUT ou local | Fournit le modèle de langage utilisé pour générer les textes. |
| Docker | Optionnel | Permet de lancer un serveur Ollama local. |

> **Remarque** : les commandes de cette documentation sont écrites pour Linux et macOS. Sous Windows, adaptez les chemins et utilisez `python` là où `python3` est indiqué.

## 1. Récupérer le projet

```bash
git clone https://github.com/HembertD/SAE_sujet_8_application_intelligente.git
cd SAE_sujet_8_application_intelligente
```

## 2. Créer le fichier de configuration

```bash
cp .env.exemple .env
```

Le fichier `.env` reste local : il contient des réglages propres à votre machine et potentiellement des adresses de serveur internes.

Les variables principales sont expliquées dans la page [Configuration](configuration.md).

## 3. Installer l’environnement Python

Le backend Python possède ses propres dépendances (`GitPython`, `PyYAML`, etc.). Le script fourni crée un environnement isolé dans le dossier `.venv` de l’application :

```bash
python3 scripts/setup_python_env.py
```

À la fin, le script affiche le chemin de l’interpréteur créé. Le CLI Go le retrouve automatiquement.

Si vous préférez utiliser un interpréteur existant, ajoutez cette ligne dans le `.env` :

```dotenv
PYTHON_BIN=/chemin/vers/votre/python
```

L’application refuse de démarrer si aucun interpréteur valide n’est disponible : c’est volontaire, afin d’éviter une erreur de dépendance plus tard.

## 4. Compiler le CLI Go

```bash
cd src/cli
go build -o git-generator .
```

Le binaire `git-generator` est autonome : une fois compilé, il n’a pas besoin de Go installé pour fonctionner.

## 5. Vérifier l’installation

Lancez l’application :

```bash
./git-generator
```

Au démarrage, vous devez voir un message indiquant que l’environnement Python est validé. Ensuite, le menu principal apparaît.

Si l’application affiche une erreur, consultez la page [Dépannage](depannage.md).

## Vérifier le serveur Ollama

Depuis le menu principal :

1. Choisissez **4 — Configuration**.
2. Appuyez sur `T` pour tester la connexion.

**Interface terminal (CLI / TUI)**

![Écran de configuration (CLI/TUI)](../assets/images/utilisateur/configuration.png)

*Capture de l’écran de configuration active dans le terminal.*

**Interface graphique (GUI Wails)**

![Écran de configuration (GUI Wails)](../assets/images/utilisateur/configuration-GUI.png)

*Capture de l’onglet Configuration dans l’interface graphique Wails.*

Si le test réussit, l’application affiche la latence et la liste des modèles installés sur le serveur. Sinon, vérifiez l’URL dans le `.env` ou utilisez le mode Docker décrit dans [Ollama et Docker](ollama-et-docker.md).

## Mettre à jour l’application

Pour mettre à jour Gitelligence :

```bash
git pull
python3 scripts/setup_python_env.py
cd src/cli && go build -o git-generator .
```

Le script d’environnement détecte un `.venv` existant et ne le recrée pas inutilement.

## Désinstaller

Gitelligence ne modifie pas le système. Pour le retirer :

1. supprimez le dossier du projet ;
2. supprimez le binaire `src/cli/git-generator` si vous l’aviez copié ailleurs ;
3. si vous utilisiez Ollama via Docker, arrêtez le conteneur avec `docker compose down`.
