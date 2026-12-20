# Tests Unitaires du Bridge Go

Fichier source associé : test/cli/bridge_test.go

## Description

Ce fichier contient la suite de tests automatisés validant le pont Go ↔ Python, la gestion du fichier `.env`, le basculement dynamique Mock/Réel, et l'isolation stricte des répertoires.

## Tests couverts

1. **`TestMockClientBasics`** : vérifie les réponses par défaut du `MockClient` (statut du dépôt, diff avec secrets masqués, message de commit, prise en compte des types imposés et détection d'intentions contradictoires ou sans mot-clé, release notes).
2. **`TestMockClientOverrides`** : valide l'injection de réponses personnalisées et d'erreurs sur mesure pour tester la robustesse des vues.
3. **`TestParseBoolFromString`** : vérifie le parsing des booléens textuels issus du fichier `.env` (`true`, `false`, `1`, `0`, `yes`, `oui`, etc.).
4. **`TestEnvFileReadWrite`** : valide l'écriture et la relecture d'un fichier `.env` temporaire.
5. **`TestBridgeClientSwitching`** : vérifie la bascule dynamique entre `MockClient` et `PythonClient` lors de l'appel à `SaveConfig`.
6. **`TestPythonClientRealIntegration`** : valide l'exécution réelle du sous-processus Python (`--action status`, `diff`, `ping-ollama`).
7. **`TestAppEnvIsolationFromTargetRepo`** : garantit que lors de l'analyse d'un dépôt cible externe, le `.env` est créé/modifié **uniquement** dans l'application et **jamais** dans le dépôt cible.
8. **`TestAppEnvNeverInSrc`** : vérifie formellement que l'application refuse d'écrire dans `src/` et que le fichier `.env` réside obligatoirement à la racine du projet. L'écriture se fait dans une racine temporaire (`t.TempDir()`) : le `.env` réel du dépôt n'est jamais modifié, même si le run est interrompu.
9. **`TestSaveConfigBothMocks`** : valide l'enregistrement conjoint et la relecture distincte des réglages `MOCK_INTERFACE` et `MOCK_AI` dans le fichier `.env`.
10. **`TestResolveForcedType`** : valide la résolution des 9 types Conventional Commits par index numérique (1 à 9), par nom exact insensible à la casse et le rejet des saisies invalides.
11. **`TestBuildForcedTypeFeedback`** : valide la construction formatée du feedback (`type: <type>` ou `type: <type>. <consigne>`) conforme à l'extraction d'intention du backend.
12. **`TestBridgeClientMockNeExecutePasDocker`** : garantit qu'en mode mock, `DockerOllamaStatus`, `StartDockerOllama` et `StopDockerOllama` renvoient un état/réponse simulé sans exécuter de commande Docker réelle, et que l'état simulé passe bien de arrêté à en cours puis à arrêté.
13. **`TestPythonClientDockerOllamaStatus`** : vérifie que `PythonClient.DockerOllamaStatus` exécute `docker compose ps -q ollama` et interprète correctement la sortie (identifiant présent = conteneur en cours, sortie vide = arrêté). Vérifie aussi qu'un warning Docker Compose émis sur `stderr` n'est pas confondu avec un identifiant de conteneur.
14. **`TestEffectiveOllamaBaseURL`** : vérifie le choix de l'URL Ollama (`localhost:11434` en mode Docker, URL du `.env` sinon, chaîne vide pour une config nulle).
15. **`TestReadDockerLLMSettingFromEnvPriorite`** : valide la priorité variable d'environnement > `.env` pour `USE_DOCKER_LLM`, ainsi que la lecture par `PythonClient.IsDockerLLM`.
16. **`TestWriteEnvFilePreserveDockerLLM`** : vérifie l'écriture explicite de `USE_DOCKER_LLM` (true/false) et sa préservation par l'ancienne signature `WriteEnvFile`.
17. **`TestSaveConfigDockerLLMCanBeDisabledAtRuntime`** : garantit que le passage de `USE_DOCKER_LLM=true` à `false` depuis l'interface est immédiatement reflété par `IsDockerLLM` et `GetConfig`.
18. **`TestReadWritePythonBinSetting`** : valide l'écriture de `PYTHON_BIN`, sa relecture dans `ConfigResponse`, et sa réinitialisation vers la détection automatique.
19. **`TestResolvePythonBinPriority`** : valide l'ordre de priorité strict de résolution (`PYTHON_BIN` surcharge `.venv`, et échec explicite sans repli silencieux si aucun environnement n'est configuré).
20. **`TestVerifyPythonEnvironmentReal`** : valide l'exécution de la sonde complète sur l'environnement applicatif réel (présence des dépendances, absence d'erreur d'import et succès global).
21. **`TestVerifyPythonEnvironmentInvalid`** : vérifie la détection d'erreur lorsqu'aucun environnement n'est configuré ou lorsqu'un binaire Python plante.
22. **`TestVerifyPythonEnvironmentMissingDep`** : vérifie la détection explicite d'une dépendance manquante (`missing_deps`) et le blocage immédiat par `CheckPythonEnvironment`.
23. **`TestVerifyPythonCandidate`** : vérifie la validation stricte d'un candidat avant modification de la configuration (rejet des binaires introuvables, des dépendances manquantes et validation des environnements intègres).

Les tests 21 à 23 utilisent un faux interpréteur Python créé par `writeFakePython` (`fake_python_test.go`). C'est une copie du binaire de test Go lui-même, accompagnée d'un fichier annexe `.fake-python` qui donne la sortie à afficher et le code de sortie. Au démarrage, `TestMain` détecte ce fichier annexe et joue le faux Python au lieu de lancer les tests. Cette méthode fonctionne sur tous les OS. L'ancienne approche, un script `#!/bin/sh` nommé `python.exe`, était refusée par Windows (« version de %1 non compatible »), ce qui faisait échouer les tests 22 et 23. Le test 21 passait par chance : il attendait une erreur, et l'obtenait, mais pour une autre raison.
24. **`TestForcedMockInterfaceOverridesEnvFile`** : garantit que le flag `--mockInterface` reste prioritaire sur un `MOCK_INTERFACE=false` présent dans le `.env`, y compris dans `GetConfig()`.
25. **`TestMockClientWithProgressAndMetrics`** : valide l'émission d'événements `GenerationProgress` et la population des métriques `GenerationMetrics` sur `MockClient.GenerateCommitWithProgress` et `GetReleaseNotesWithProgress`.
26. **`TestPythonClientStreamingCommitIntegration`** : teste bout-en-bout le streaming NDJSON (`--stream`) entre `PythonClient.GenerateCommitWithProgress` et `core.py` sur un dépôt Git temporaire (`MOCK_AI=true`).
27. **`TestSystemPythonCommandDependsOnOS`** : vérifie la commande affichée selon l'OS (`python` sous Windows, `python3` sous Linux et macOS) et le format de l'exemple `PYTHON_BIN` (chemin Windows en `\python.exe`, chemin Unix absolu en `python3`).
28. **`TestMissingVenvErrorShowsOSSpecificCommand`** : sans `.venv` ni `PYTHON_BIN`, le message d'erreur de `ResolvePythonBin` contient la commande d'initialisation propre à l'OS courant.
29. **`TestConcurrentEnvWritesNeverTruncate`** : vérifie sous forte concurrence (goroutines parallèles appelant `WriteEnvFileWithDockerLLM`, `WriteNotificationsSetting`, `WriteReasoningEffortSetting` et lectures `os.ReadFile` simultanées) que le fichier `.env` n'est jamais observé vide/tronqué et conserve toutes ses clés.

> [!NOTE]
> `TestVerifyPythonEnvironmentMissingDep` et `TestVerifyPythonCandidate` échouent sous Windows, déjà sur `dev`. Ils fabriquent un faux interpréteur à partir d'un script shell, que Windows refuse d'exécuter comme un `.exe`. Ils passent sous Linux (CI).

## Exécution des tests

```bash
cd test/cli
go test -v ./...
```
