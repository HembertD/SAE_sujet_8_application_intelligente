# Tests CLI Go — Fournisseurs LLM et masquage des secrets

Fichier de test associé : `test/cli/llm_providers_test.go`

## Objectif

Vérifier côté bridge Go et vues CLI la configuration multi-fournisseurs (`ollama`, `openai`, `anthropic`) et le masquage strict des clés API.

## Scénarios couverts

- `TestMaskAPIKeyAndProviderHelpers` : masquage des clés API (vide, courte, longue) et libellés des fournisseurs.
- `TestConfigResponseJSONNeverExposesAPIKeys` : vérifie que la sérialisation JSON de `ConfigResponse` n'expose jamais `OpenAIAPIKey` ni `AnthropicAPIKey` (`json:"-"`).
- `TestLoadAndWriteLLMProviderSettings` : défaut `ollama`, persistance `.env` pour OpenAI/Anthropic, préservation des autres variables et effacement explicite via `"clear"`.
- `TestConfigViewProviderFlowMasksSecrets` : affichage masqué dans `ShowConfigFlow` et bascule interactive via `[F]` sans jamais afficher la clé API en clair sur `stdout`.
