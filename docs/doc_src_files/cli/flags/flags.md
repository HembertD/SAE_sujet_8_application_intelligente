# Module des Options et Drapeaux CLI

Fichier source associé : `src/cli/flags/flags.go`

## Description

Ce module centralise la déclaration de l'ensemble des options et drapeaux de la ligne de commande de Gitelligence (`--repo`, `--app-dir`, `--dev`, `--mockInterface`, `--mockIA`, `--docker-llm`, `--python-bin`, `--model`). En découplant ces définitions du moteur d'affichage (`ui/help.go`) et du point d'entrée exécutable (`main.go`), il garantit une source unique de vérité (*Single Source of Truth*) pour les paramètres CLI.

## Variables et Drapeaux

Toutes les options sont enregistrées directement dans le registre standard `flag.CommandLine` de Go :

- **Options d’utilisation normale** (accessibles sans `--dev`) :
  - **`Repo`** (`*string`) : chemin vers le dépôt Git cible (défaut : `"."`) ;
  - **`AppDir`** (`*string`) : racine de l’application Gitelligence contenant le `.env` (auto-détectée) ;
  - **`DockerLLM`** (`*bool`) : utilise le serveur Ollama local conteneurisé sous Docker — c’est un vrai mode d’utilisation, pas un mock (défaut : `false`) ;
  - **`PythonBin`** (`*string`) : chemin explicite vers l’interpréteur Python (surcharge le `.env` et le `.venv`) — exécute le vrai backend, donc option d’utilisation normale, accessible sans `--dev` (défaut : auto-détecté) ;
  - **`Model`** (`*string`) : modèle Ollama à utiliser pour la session (ex. `--model gemma4:12b`). Il prime sur `OLLAMA_MODEL` du `.env` sans jamais l’écrire, et sa présence sur le serveur est vérifiée au démarrage (défaut : `OLLAMA_MODEL` du `.env`).
- **Options de développement** (protégées par `--dev`) :
  - **`Dev`** (`*bool`) : active le mode développeur et débloque uniquement les options de mock (défaut : `false`) ;
  - **`MockInterface`** (`*bool`) : mock complet de l'interface pour les tests et démonstrations, sans Git ni Python (requiert `--dev`, défaut : `false`) ;
  - **`MockIA`** (`*bool`) : mock du LLM renvoyant des réponses fictives, sans analyse réelle du diff (requiert `--dev`, défaut : `false`).

> **Périmètre de `--dev`** : depuis l'issue #89, seuls `--mockIA` et `--mockInterface` sont protégés. `--repo`, `--app-dir`, `--docker-llm`, `--python-bin` et `--model` sont des options d'utilisation normale : elles exécutent le vrai backend et fonctionnent sans `--dev`. Voir [`docs/utilisateur/prise-en-main.md`](../../../utilisateur/prise-en-main.md).

## Guide Développeur : Ajouter un nouveau drapeau CLI

Pour ajouter une nouvelle option en `--` à l'application :

1. Ajouter la variable dans `src/cli/flags/flags.go` :
   ```go
   MonOption = flag.String("mon-option", "valeurDefaut", "Description claire en français")
   // ou pour un booléen :
   // MonBooleen = flag.Bool("mon-booleen", false, "Description du booléen")
   ```
2. **C'est tout !** Grâce au moteur dynamique de `ui/help.go` :
   - L'option apparaît immédiatement dans le texte de `./git-generator --help` avec sa signature (`--mon-option <valeur>`) et sa valeur par défaut.
   - Les arguments sont automatiquement protégés contre les collisions d'aide (ex: `--mon-option help` ne déclenchera pas l'aide).
3. Utiliser la valeur déréférencée `*flags.MonOption` dans `src/cli/main.go`.

## Rôle dans l'architecture

Paquet fondamental sans dépendance interne, importé par le point d'entrée (`main.go`), le module d'aide (`ui/help.go`) et les suites de tests unitaires (`test/cli/help_test.go`).
