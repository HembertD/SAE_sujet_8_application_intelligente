# Tests des fournisseurs LLM (Ollama, OpenAI, Anthropic)

Fichier de test associé : `test/test_llm_providers.py`

## Objectif

Valider l'architecture multi-fournisseurs de la couche LLM sans aucun appel réseau réel (mocks HTTP via `monkeypatch` sur `urllib.request.urlopen` et mode `MOCK_AI=true`).

## Scénarios couverts

- **Rétrocompatibilité & sélection** : `ollama` par défaut si `LLM_PROVIDER` est absent, sélection `openai` et `anthropic`, gestion propre d'un fournisseur inconnu.
- **OpenAI (ChatGPT)** : génération de commit, release notes, résolution de conflits, vision d'images, streaming SSE, liste des modèles, ping/validation du modèle, erreurs HTTP (`401`, `403`, `404`, `429`), timeout et absence totale de fuite de clé API dans les logs/erreurs/stdout.
- **Anthropic (Claude)** : génération de commit (avec fusion des messages `user` consécutifs et champ `system`), release notes, résolution de conflits, vision d'images, streaming SSE, retry sur réponse texte non-JSON, liste des modèles, ping/validation, erreurs HTTP (`401`, `404`, `429`, `529`) et absence de fuite de clé API.
- **Mode `MOCK_AI=true`** : exécution complète hors-ligne pour `openai` et `anthropic` sans clé API.
- **Compatibilité `reasoning_effort` / `think` (#139)** :
  - Exclusion de `reasoning_effort` pour `gemma-3-27b-it` avec `gemini` (et maintien pour `gemini-2.5-flash`).
  - Détection dynamique `thinking` via `/api/show` (Ollama) et `supported_parameters` via `/models` (OpenRouter).
  - Fallback HTTP 400 avec nouvelle tentative sans `reasoning_effort` et mise en cache de l'incompatibilité.
  - Validation paramétrée des 20 règles statiques (`_STATIC_UNSUPPORTED_REASONING_PREFIXES`).
