# Tests du Bridge Docker et Erreurs PythonClient (`bridge_docker_test.go`)

Fichier source associé : `test/cli/bridge_docker_test.go`

## Description

Complète la suite `test/cli/` en couvrant les branches restantes du bridge Go : méthodes `MockClient` (`GetConfig`, `SaveConfig`, `SaveConfigWithDockerLLM`, `CustomError`), helpers d'environnement (`FindEnvPath`, `ReadMockAISettingFromEnv`), commandes Docker Compose via un faux binaire `docker` dans `PATH`, ainsi que les cas d'erreur JSON/code de sortie de `PythonClient`.

Les faux interpréteurs Python sont créés avec `writeFakePython` (copie du binaire de test) ; leurs chemins reçoivent le suffixe `.exe` sous Windows. Les chemins `.venv` basculent entre `bin/python` et `Scripts/python.exe` selon l'OS, afin que la suite reste exécutable sous Windows.

## Tests couverts

1. **`TestBridgeAndMockClientRemainingMethods`** : vérifie `IsDockerLLM`, `Push`, `SaveConfigWithDockerLLM`, `SimulateDelay` et le comportement de `CustomError` sur l'ensemble des méthodes de `MockClient`.
2. **`TestEnvHelpersFindEnvPathAndReadMockAI`** : vérifie `ReadMockAISettingFromEnv` (priorité variable d'environnement > `.env`) et `FindEnvPath`.
3. **`TestPythonClientDockerComposeWithFakeDocker`** : teste `DockerOllamaStatus`, `StartDockerOllama` et `StopDockerOllama` (sans `docker-compose.yml`, conteneur actif/arrêté, erreurs `ps` et `up/down`).
4. **`TestPythonClientGetConfigSaveConfigAndPush`** : valide `GetConfig`, `SaveConfig`, `SaveConfigWithDockerLLM`, `Push` et la gestion des erreurs (JSON invalide, `success=false`, code de sortie non nul) via `writeFakePython`.
5. **`TestBridgeClientWrappersSaveMarkdownAndPythonProbes`** : couvre les méthodes délégataires de `BridgeClient` en modes mock et réel, `PythonClient.SaveMarkdownFile` / `FindGitRoot`, le repli timeout de `GenerateCommit`, les sondes `VerifyPythonCandidate` / `CheckPythonEnvironment`, `ReadMockSettingFromEnv` et `FindAppRoot`.
6. **`TestBridgeEnvMockAndPythonEdgeCases`** : couvre les erreurs d'écriture lorsque `.env` est un dossier (`SaveConfig`, `SaveConfigWithDockerLLM`, `Write*Setting`), les surcharges `Custom*` de `MockClient`, `VerifyPythonCandidate` avec `activate` valide et erreurs de sonde, le repli `PYTHONPATH` sans `src/` et `DockerOllamaStatus` sans stderr.
