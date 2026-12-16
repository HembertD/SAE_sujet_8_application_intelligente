# Configuration

Tous les réglages de Gitelligence sont lus depuis le fichier `.env` à la racine de l’application. Ils peuvent aussi être modifiés depuis l’interface, dans le menu **4 — Configuration**.

> **Important** : le fichier `.env` de l’application est distinct du dépôt que vous analysez. Le drapeau `--repo` ne modifie jamais le `.env` du projet cible.

## Variables disponibles

| Variable | Valeur par défaut | Description |
|---|---|---|
| `OLLAMA_BASE_URL` | `http://10.22.28.190:11434` | Adresse du serveur Ollama. Remplacée par `http://localhost:11435` quand `USE_DOCKER_LLM=true`. |
| `OLLAMA_MODEL` | `gemma4:26b` | Nom du modèle utilisé pour générer commits et release notes. |
| `OLLAMA_TIMEOUT_S` | `300` | Délai maximal d’attente d’une réponse du modèle, en secondes. |
| `OLLAMA_NUM_CTX` | `32768` | Fenêtre de contexte Ollama, en tokens. Une valeur trop basse tronque silencieusement les diffs volumineux. |
| `MOCK_INTERFACE` | `false` | Bouchon de développement : simule l’interface avec des données fictives, sans Git ni Python. Réservé aux tests et aux démonstrations. |
| `MOCK_AI` | `false` | Bouchon de développement : renvoie des réponses fictives prédéfinies, sans appel réseau ni analyse réelle du diff. Réservé aux tests et aux démonstrations. |
| `USE_DOCKER_LLM` | `false` | Utilise le serveur Ollama local lancé par Docker Compose. |
| `ENABLE_NOTIFICATIONS` | `true` | Affiche une notification système lorsque l’IA a terminé. |
| `PYTHON_BIN` | vide | Chemin explicite vers l’interpréteur Python. Vide = détection automatique du `.venv`. |

> **Important** : `MOCK_INTERFACE` et `MOCK_AI` ne sont pas des modes d’utilisation normaux. Ils produisent des résultats fictifs et sont réservés au développement, aux tests et aux démonstrations. Pour utiliser réellement Gitelligence en local sans le serveur de l’IUT, utilisez un serveur Ollama lancé via Docker (`USE_DOCKER_LLM=true` ou `--docker-llm`).

## Modifier la configuration depuis l’interface

Depuis le menu principal, choisissez **4 — Configuration**. L’écran affiche les valeurs actives, puis les actions suivantes :

| Touche | Action |
|---|---|
| `T` | Tester la connexion Ollama (ping et modèles disponibles). |
| `L` | Choisir le modèle IA parmi ceux installés sur le serveur et l’enregistrer dans le `.env`. |
| `P` | Vérifier l’environnement Python et les dépendances. |
| `M` | Modifier les paramètres et les sauvegarder dans le `.env`. |
| `D` | Activer ou désactiver le serveur Ollama local via Docker. |
| `R` | Revenir au menu principal. |

Lors d’une modification avec `M`, laissez une valeur vide pour conserver la valeur actuelle.

> **Mode développeur** : les réglages `Mock Interface` et `Mock IA` ne sont visibles et modifiables dans l’interface que si l’application est lancée avec `--dev`. Les drapeaux `--mockInterface` et `--mockIA` exigent eux aussi `--dev`.

## Tester la connexion Ollama

Appuyez sur `T` dans l’écran de configuration.

- Si le test réussit, l’application affiche la latence en millisecondes et la liste des modèles installés.
- Si le test échoue, vérifiez l’URL, le port, et que le serveur est démarré.

Le modèle configuré doit exister sur le serveur. Par exemple, `smollm:135` n’est pas un nom valide, contrairement à `smollm:135m`.

## Vérifier l’environnement Python

Appuyez sur `P` dans l’écran de configuration.

Le rapport affiche :

- la version de Python utilisée ;
- le binaire exécutable ;
- le mode de détection (`.venv` automatique ou `PYTHON_BIN`) ;
- la présence des dépendances requises ;
- le chargement du backend Gitelligence.

Si le rapport est invalide, relancez `python3 scripts/setup_python_env.py` ou corrigez `PYTHON_BIN`.

## Choisir un modèle

Le modèle par défaut est `gemma4:26b`, le modèle de référence du serveur IUT. Sur une machine limitée en mémoire, un modèle plus léger peut être utilisé avec Docker, par exemple `gemma4:12b`.

Le modèle doit être installé sur le serveur Ollama. Trois façons de le choisir :

- **Dans l’interface** : menu **4 — Configuration**, puis `L`. La liste des modèles du serveur s’affiche ; tapez un numéro ou un nom (`llama3.2` suffit pour `llama3.2:latest`). Le choix est enregistré dans le `.env`.
- **Pour une seule session** : lancez l’application avec `--model <nom>`, par exemple `./git-generator --model gemma4:12b`. Ce modèle remplace `OLLAMA_MODEL` jusqu’à la fermeture, sans modifier le `.env`. L’écran Configuration affiche alors « session uniquement, .env inchangé ».
- **Dans le fichier** : modifiez `OLLAMA_MODEL` dans le `.env`, ou utilisez `M`.

### Vérification au démarrage

À chaque lancement, Gitelligence vérifie une fois que le modèle configuré est bien installé sur le serveur :

- s’il est installé, une ligne le confirme et le menu s’ouvre normalement ;
- s’il est absent, ou si aucun modèle n’est configuré (ni `--model`, ni `OLLAMA_MODEL`), la liste des modèles du serveur s’affiche. Choisissez-en un par numéro ou par nom, ou tapez `0` pour quitter. L’application propose ensuite de l’enregistrer dans le `.env` (`Entrée` ou `o`) ou de l’utiliser seulement pour cette session (`n`). Un modèle passé avec `--model` n’est jamais enregistré ;
- si le serveur ne répond pas, un avertissement s’affiche et l’application s’ouvre quand même ;
- si le serveur ne contient aucun modèle, l’application indique les commandes à lancer, par exemple `ollama pull gemma4:26b`.

Cette vérification est désactivée avec les bouchons de développement `MOCK_AI` et `MOCK_INTERFACE`.

## Notifications

Quand `ENABLE_NOTIFICATIONS=true`, une notification système est envoyée à la fin d’une génération. Cela permet de lancer une génération longue et de faire autre chose en attendant.

Si votre environnement de bureau ne prend pas en charge les notifications, l’échec est ignoré silencieusement : l’application continue de fonctionner normalement.

## Réinitialiser la configuration

Pour revenir aux valeurs par défaut :

```bash
cp .env.exemple .env
```

Puis relancez l’application. Si vous utilisiez un `PYTHON_BIN` personnalisé, pensez à le renseigner à nouveau ou à recréer le `.venv`.

## Raccourcis du Workbench TUI

Par défaut, `git-generator` démarre en mode Workbench plein écran (Bubble Tea). Pour revenir à l'ancien mode texte séquentiel, définissez `GITELLIGENCE_CLASSIC_CLI=1`.

| Raccourci | Action |
|---|---|
| `1` – `4` / `Tab` | Changer d'espace (Commit IA, Release Notes, Conflits, Configuration) |
| `Ctrl+K` ou `/` | Ouvrir la palette de commandes |
| `Ctrl+O` | Changer de dépôt Git cible |
| `?` | Afficher l'aide des raccourcis clavier |
| `Esc` | Fermer une modale, interrompre une génération ou revenir à l'accueil |
