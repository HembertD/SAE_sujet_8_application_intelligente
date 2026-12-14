# Tests d’annulation des générations (`cancel_test.go`, `test_cancellation.py`)

Fichiers sources associés : `test/cli/cancel_test.go` et `test/test_cancellation.py`

## Description

Vérifient l’annulation propre de bout en bout (issue #83) : `Ctrl+C` pendant une inférence ne doit pas geler le terminal ni laisser de sous-processus Python ou de requête Ollama orpheline.

## Tests Go

1. **`TestMockClientCancelGeneration`** : active `SimulateDelay` sur un `MockClient`, attend le premier événement de progression, appelle `CancelGeneration()`, puis vérifie `ErrGenerationCanceled`.
2. **`TestLiveProgressCancelContext`** : le contexte d’un `LiveProgress` n’est pas fermé au départ, `Cancel()` le ferme immédiatement et marque la génération comme annulée, puis `Stop()` nettoie la goroutine de rendu.

> Note : le test d'annulation du vrai `PythonClient` (`TestPythonCancelGenerationKillsBlockingProcess`, `TestPythonCancelGenerationKillsStreamingProcess`) se trouve dans `test/cli/cancel_generation_test.go`.

## Tests Python

1. **`test_request_cancellation_closes_active_http_response`** : une réponse HTTP simulée ouverte via `_urlopen` est fermée par `request_cancellation()` ; tout nouvel appel lève `CancelledByUserError`. Les réponses fermées sont nettoyées de `_active_responses`.
2. **`test_stream_reader_stops_when_cancelled`** : un flux NDJSON lent est interrompu dès que l’indicateur d’annulation est positionné.
3. **`test_core_reports_cancelled_result`** : le backend invoque réellement `core.main()` avec `--action generate-commit`, simule une annulation via `CancelledByUserError` et vérifie que le JSON émis contient `{"success": false, "cancelled": true, "error": "..."}`.

Le mock IA prend en charge le scénario `slow` (0,3 s de délai par chunk) pour reproduire une génération longue.
