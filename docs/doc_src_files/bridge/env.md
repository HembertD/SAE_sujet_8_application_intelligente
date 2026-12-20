# Gestionnaire d'Environnement (.env)

Fichier source associé : src/bridge/env.go

## Description

Ce module isole l'ensemble de la logique de localisation, de lecture et d'écriture du fichier de configuration `.env` de l'application Gitelligence.

## Responsabilités

- **Localisation stricte de la racine applicative (`FindAppRoot`)** : exploration hiérarchique ascendante combinant `runtime.Caller`, `os.Executable` et `os.Getwd` pour déterminer l'emplacement physique du dépôt applicatif, indépendamment du dépôt Git cible analysé (`--repo`).
- **Garantie d'emplacement (`FindAppEnvPath`)** : renvoie l'emplacement unique `<racine_projet>/.env`. Élimine tout sous-chemin `src/` ou `cli/` pour empêcher la création ou lecture d'un `.env` dans les sous-dossiers.
- **Lecture typée (`LoadConfigFromEnv`)** : parse les variables `OLLAMA_BASE_URL`, `OLLAMA_MODEL`, `OLLAMA_TIMEOUT_S`, `MOCK_INTERFACE`, `MOCK_AI`, `USE_DOCKER_LLM` et `ENABLE_NOTIFICATIONS`, ainsi que `PYTHON_BIN`, et résout l'interpréteur actif (`ResolvedPythonBin`).
- **Résolution et mise à jour de l'interpréteur Python (`ReadPythonBinFromEnv`, `WritePythonBinSetting`)** : lit et écrit `PYTHON_BIN` dans le fichier `.env` applicatif et synchronise la variable d'environnement du processus (`os.Setenv`/`os.Unsetenv`). Permet de basculer à chaud entre un interpréteur dédié et la détection automatique du `.venv`.
- **Persistance atomique et thread-safe (`WriteEnvFile` / `WriteEnvFileWithDockerLLM` / `WriteNotificationsSetting` / `WritePythonBinSetting` / `WriteReasoningEffortSetting` / `WriteLLMKeyConfig` / `WriteLLMProviderSettings`)** : toutes les séquences lecture-modification-écriture sur `.env` sont sérialisées par un mutex de paquet (`envFileMu`) et écrites via un fichier temporaire suivi d'un renommage atomique (`writeEnvFileAtomic`), garantissant qu'aucun appel concurrent (ex. auto-save GUI `SaveConfig` + `SaveNotifications`) ni lecteur externe n'observe un fichier tronqué à 0 octet ou ne perde de paramètres. Sauvegarde à chaud les réglages dans le `.env` à la racine de l'application, purge préventivement tout fichier `.env` ou `.env.exemple` résiduel dans `src/`, et **préserve** les paramètres non gérés par cet écran (ex: `OLLAMA_NUM_CTX`, `PYTHON_BIN`). `WriteEnvFile` (ancienne signature sans paramètre Docker) relit la valeur existante de `USE_DOCKER_LLM` sous le même verrou et la conserve au lieu de la forcer à `false`.
- **Modèle de session (`SetSessionModel`, `SessionModel`, `ReadModelFromEnvFile`) — issue #111** : `SetSessionModel` mémorise en mémoire un modèle choisi pour la session (flag `--model` ou choix au démarrage non enregistré). `LoadConfigFromEnv` le fait primer sur `OLLAMA_MODEL` du `.env` sans jamais écrire le fichier, et `PythonClient` le transmet donc au backend via `OLLAMA_MODEL`. Toute sauvegarde par `WriteEnvFileWithDockerLLM` efface le modèle de session : le `.env`, qui contient alors le modèle affiché à l'utilisateur, redevient la seule source de vérité. `ReadModelFromEnvFile` renvoie la valeur brute de `OLLAMA_MODEL` dans le `.env` (chaîne vide si absente ou vide), ce qui permet à `main.go` de savoir si un modèle a réellement été configuré ou si le défaut `gemma4:26b` s'applique.
- **Parsing booléen robuste (`ParseBoolFromString`)** : interprète les représentations usuelles (`true`, `1`, `yes`, `oui`, `false`, `0`, etc.).

## Points clés

- **Isolation stricte** : Aucun fichier `.env` n'est créé ou lu dans `src/`, ni dans le projet externe analysé par l'outil.
- **Prise d'effet immédiate** : Les modifications saisies dans le TUI sont écrites sur disque et rechargées dynamiquement sans aucune recompilation du binaire Go.

## Détails déplacés du code source

Précisions issues des commentaires retirés de `env.go` :

- `isAppRoot` vérifie si un répertoire est la racine Smart Commit (présence de `src/backend_python`, exclusion des dossiers de base `src` / `cli`) ; `isTestDir` détecte les répertoires temporaires de test (préfixe `os.TempDir()` ou sous-chaîne `Test`, ex. `t.TempDir()`).
- `FindAppRoot` suit un ordre de recherche : hints valides d'abord, puis variable `SMART_COMMIT_APP_ROOT`, puis remontée depuis le code source Go (`runtime.Caller`), depuis l'exécutable Go, depuis le répertoire de travail, avec repli sur le premier hint non vide ou `"."` .
- `FindAppEnvPath` renvoie l'emplacement STRICTEMENT à la racine et ne cherche JAMAIS dans `src/` ni dans le dépôt cible ; `FindEnvPath` est un alias conservé pour compatibilité avec le code existant et les tests.
- `ParseBoolFromString` convertit `"true"`, `"1"`, `"yes"`, `"oui"` en booléen ; `ReadMockSettingFromEnv` / `ReadMockAISettingFromEnv` lisent respectivement `MOCK_INTERFACE` (avec variante historique `MOCKAGE_INTERFACE`) et `MOCK_AI`, avec priorité aux variables d'environnement système directes puis lecture du `.env` applicatif.
- `LoadConfigFromEnv` purge par sécurité tout `.env` résiduel dans `src/` ; `WriteEnvFile` (et sa variante `WriteEnvFileWithDockerLLM`) réécrit le `.env` STRICTEMENT à la racine, supprime préventivement tout ancien `src/.env`, et recopie telles quelles les lignes `clé=valeur` non gérées par cet écran (lues dans le `.env` existant avant réécriture) pour ne jamais les perdre.
- `ReadPythonBinFromEnv` suit le même ordre de priorité que les autres lecteurs `.env` du module : variable d'environnement système directe, puis ligne `PYTHON_BIN=` du `.env` applicatif ; renvoie une chaîne vide si rien n'est configuré explicitement (détection automatique à faire par l'appelant).
- `ReadDockerLLMSettingFromEnv` lit la variable `USE_DOCKER_LLM` avec priorité aux variables d'environnement système directes puis lecture du `.env` applicatif ; détermine si l'application doit s'appuyer sur un serveur Ollama local lancé via Docker.
- `ReadEnableNotificationsFromEnv` lit la variable `ENABLE_NOTIFICATIONS` avec priorité aux variables d'environnement système directes puis lecture du `.env` applicatif ; `WriteNotificationsSetting` persiste ce réglage sans écraser les autres variables du fichier.

## Commentaires de fonction (dupliqués du code source)

- `isAppRoot()` : Vérifie si un répertoire est la racine applicative.
- `isTestDir()` : Détecte si un chemin correspond à un répertoire temporaire de test.
- `FindAppRoot()` : Localise la racine applicative à partir des indices et de l'environnement.
- `FindAppEnvPath()` : Renvoie le chemin du fichier .env à la racine applicative.
- `FindEnvPath()` : Fournit un alias de compatibilité pour le chemin du .env.
- `ParseBoolFromString()` : Interprète une chaîne comme booléen.
- `ReadMockSettingFromEnv()` : Lit l'activation du mode simulation depuis l'environnement.
- `ReadMockAISettingFromEnv()` : Lit l'activation de la simulation IA depuis l'environnement.
- `LoadConfigFromEnv()` : Charge la configuration complète depuis le .env applicatif.
- `ReadPythonBinFromEnv()` : Lit l'interpréteur Python explicitement configuré, sinon chaîne vide.
- `WritePythonBinSetting()` : Enregistre ou réinitialise la variable PYTHON_BIN dans le .env applicatif.
- `WriteEnvFile()` : Écrit la configuration dans le fichier .env applicatif en **conservant** la valeur existante de `USE_DOCKER_LLM` (le mode Docker ou le serveur IUT n'est donc pas changé par une simple sauvegarde de configuration).
- `WriteEnvFileWithDockerLLM()` : Écrit la configuration avec la valeur explicite de USE_DOCKER_LLM, puis efface le modèle de session.
- `SetSessionModel()` / `SessionModel()` : Définit ou lit le modèle utilisé pour la session sans modifier le .env.
- `ReadModelFromEnvFile()` : Renvoie OLLAMA_MODEL tel qu'écrit dans le .env applicatif, ou une chaîne vide.
- `ReadDockerLLMSettingFromEnv()` : Lit l'activation du serveur Ollama via Docker depuis l'environnement.
- `ReadEnableNotificationsFromEnv()` : Lit l'activation des notifications de bureau depuis l'environnement.
- `WriteNotificationsSetting()` : Persiste l'activation des notifications dans le fichier .env applicatif.

## Mode release portable (`-tags release`)

Lorsque `isReleaseBuild` vaut `true` (cf. `release_backend.go`) :

- `FindAppRoot` retourne directement `portableAppDir()`, c'est-à-dire le dossier de l'exécutable (ou le dossier parent du `.app` sur macOS).
- `FindAppEnvPath`, `readDockerLLMFromEnvFile` et `writeEnvFileWithDockerLLMLocked` ne remontent **jamais** les dossiers `isInternalSubDir` (`gui`, `cli`, `src`, `bridge`) afin de garantir que le fichier `.env` reste toujours à côté du binaire (ex. `dist/gui/.env` et non `dist/.env`).
