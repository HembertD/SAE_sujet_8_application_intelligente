# Tests des fournisseurs LLM (Ollama, OpenAI, Anthropic)

Fichier de test associé : `test/test_llm_providers.py`

## Objectif

Valider l'architecture multi-fournisseurs de la couche LLM sans aucun appel réseau réel (mocks HTTP via `monkeypatch` sur `urllib.request.urlopen` et mode `MOCK_AI=true`).

## Scénarios couverts

- **Rétrocompatibilité & sélection** : `ollama` par défaut si `LLM_PROVIDER` est absent, sélection `openai` et `anthropic`, gestion propre d'un fournisseur inconnu.
- **OpenAI (ChatGPT)** : génération de commit, release notes, résolution de conflits, vision d'images, streaming SSE, liste des modèles, ping/validation du modèle, erreurs HTTP (`401`, `403`, `404`, `429`), timeout et absence totale de fuite de clé API dans les logs/erreurs/stdout.
- **Anthropic (Claude)** : génération de commit (avec fusion des messages `user` consécutifs et champ `system`), release notes, résolution de conflits, vision d'images, streaming SSE, retry sur réponse texte non-JSON, liste des modèles, ping/validation, erreurs HTTP (`401`, `404`, `429`, `529`) et absence de fuite de clé API.
- **Mode `MOCK_AI=true`** : exécution complète hors-ligne pour `openai` et `anthropic` sans clé API.
