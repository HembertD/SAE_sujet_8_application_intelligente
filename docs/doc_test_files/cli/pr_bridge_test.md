# `test/cli/pr_bridge_test.go`

Tests Go du pont `src/bridge/` couvrant `MockClient`, `BridgeClient` et `PythonClient` (via faux interpréteur Python) pour `ListPRBranches`, `GeneratePR`, `GeneratePRWithProgress` (mode `--stream`), `CreatePR` (avec draft, reviewers, labels), les surcharges `Custom*`, les erreurs backend/JSON/sous-processus et l'annulation (`CancelGeneration` -> `ErrGenerationCanceled`).
