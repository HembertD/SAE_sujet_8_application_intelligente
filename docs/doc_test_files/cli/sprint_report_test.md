# `test/cli/sprint_report_test.go`

Tests d'intégration Go du pont (`bridge`) pour la génération de compte-rendu de sprint :

- **`TestMockSprintReport`** / **`TestSprintReportWithProgress`** / **`TestSprintReportZeroSprintNumber`** / **`TestSprintReportEmptyPeriod`** : validation de `MockClient.GetSprintReport` et `GetSprintReportSync`.
- **`TestBridgeClientSprintReport`** : délégation via `BridgeClient`.
- **`TestPythonClientSprintReport`** : exécution réelle du backend Python (`PythonClient.GetSprintReport` et `GetSprintReportSync`) avec `MOCK_AI=true`.
