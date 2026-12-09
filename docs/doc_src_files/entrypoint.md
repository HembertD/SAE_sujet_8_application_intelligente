# entrypoint.sh - Script d'initialisation du conteneur Ollama

Fichier source associé : `entrypoint.sh` (à la racine du projet)

## Description

Ce script shell est le point d'entrée (`ENTRYPOINT`) du conteneur Docker Ollama. Il est copié dans l'image via le `Dockerfile` et rendu exécutable.

## Comportement

1. Lance `ollama serve` en arrière-plan et mémorise son PID
2. Installe un `trap` `SIGTERM`/`SIGINT` qui transmet proprement l'arrêt au serveur Ollama (évite le `SIGKILL` de Docker après timeout et protège le stockage des modèles)
3. Attend que l'API Ollama soit joignable pendant 30 secondes maximum (1 tentative par seconde) via `ollama list` — `curl` n'est pas présent dans l'image `ollama/ollama:latest`
4. Si le serveur n'est toujours pas joignable au bout des 30 secondes, affiche une erreur explicite et quitte avec le code 1 au lieu de tenter un `pull` sur un serveur mort
5. Lit le modèle cible dans `OLLAMA_MODEL` (valeur du `.env` propagée par `docker compose`), avec `gemma4:26b` par défaut (modèle de référence IUT ; `gemma4:12b` possible en local)
6. Si le modèle n'est pas déjà installé, exécute `ollama pull "$OLLAMA_MODEL"`. La vérification passe par `model_is_installed`, qui compare au nom normalisé par `normalize_model_name` : un modèle sans tag (`OLLAMA_MODEL=mistral`) est enregistré par Ollama sous `mistral:latest`, et c'est ce nom qui est cherché dans `ollama list`. Avant, la comparaison stricte avec `mistral` échouait à chaque démarrage, et le modèle était retéléchargé à chaque lancement du conteneur (issue #80). Le tag est cherché dans le dernier segment du nom seulement, pour ne pas confondre avec le port d'un registre (`localhost:5000/mistral`). La comparaison est exacte (`grep -xF`) : `gemma4.26b` ne correspond pas à `gemma4:26b`.
7. En cas d'échec du téléchargement (nom de modèle inexistant, registre inaccessible), affiche une erreur explicite rappelant de vérifier `OLLAMA_MODEL` dans le `.env`, puis quitte avec le code 1
8. Appelle `wait` sur le PID d'Ollama pour maintenir le conteneur en vie

## Sortie console exemple

```
Ollama server is ready.
Pulling model gemma4:26b (this may take a while)...
...
```

En cas de serveur Ollama non démarré :

```
Waiting for Ollama server... (30/30)
ERREUR : le serveur Ollama n'a pas démarré dans les 30 secondes.
```

En cas de modèle invalide :

```
Pulling model smollm:135 (this may take a while)...
Error: pull model manifest: file does not exist
ERREUR : impossible de télécharger le modèle 'smollm:135'.
Vérifiez OLLAMA_MODEL dans le .env (ex: gemma4:12b ou gemma4:26b).
```

## Usage

Ce script n'est pas appelé directement par un utilisateur ; il est invoqué automatiquement par Docker au lancement du conteneur (`docker compose up`).

## Points de vigilance

- **Fins de ligne LF obligatoires.** Le `Dockerfile` copie `entrypoint.sh` depuis le disque. Sous Windows avec `core.autocrlf=true`, le fichier était extrait en CRLF, et le conteneur échouait au démarrage (`/bin/bash^M: bad interpreter`). Le fichier `.gitattributes` impose désormais `eol=lf` pour tous les `*.sh`.
- **Testable sans Docker.** Chargé avec `source` (cas des tests, voir `test/test_entrypoint.py`), le script s'arrête après la définition des fonctions, sans démarrer Ollama.
