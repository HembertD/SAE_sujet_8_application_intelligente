# Tests du script entrypoint.sh (conteneur Ollama)

Fichier source associé : `test/test_entrypoint.py`

## Description

Ces tests vérifient `entrypoint.sh` sans Docker et sans téléchargement : `ollama` est remplacé par un faux exécutable. Il note les `pull` reçus et ce qui est « installé » dans un dossier d'état temporaire.

## Ce qui est testé

- **`test_model_pulled_once_across_restarts`** : le vrai script est lancé deux fois de suite, comme deux démarrages du conteneur. Le modèle est téléchargé une seule fois, avec un tag (`gemma4:26b`) comme sans tag (`mistral`). C'est le critère de l'issue #80 : contre l'ancien script, le cas `mistral` donnait deux téléchargements.
- **`test_normalize_model_name`** : ajout de `:latest` à un nom sans tag, y compris derrière un registre avec port (`localhost:5000/mistral`), et noms avec tag laissés tels quels.
- **`test_model_is_installed_exact_match`** : `mistral` et `mistral:latest` sont reconnus. `gemma4` (sans `gemma4:latest` installé) et `gemma4.26b` ne correspondent pas à `gemma4:26b` : la comparaison est exacte, pas une regex.
- **`test_sourcing_does_not_start_ollama`** : charger le script avec `source` ne démarre pas Ollama.

## Stratégie de test

Les tests lancent `bash`. Ils sont sautés si `bash` est introuvable. Sous Windows, c'est Git Bash qui est utilisé, et le chemin du faux `ollama` est converti avec `cygpath`.
