# Tests du Mock HTTP Ollama (Simulation Hors-Ligne)

Fichier source associé : `test/test_mock_ai.py`

## Description

Ce fichier contient la suite de tests automatisés validant le simulateur HTTP Ollama (`mock_llm.py`), le parsing des variables booléennes d'environnement, et la traversée complète de la chaîne applicative lorsque `MOCK_AI=True`.

## Ce qui est testé

1. **`test_parse_bool`** : vérifie la robustesse du parsing des valeurs booléennes issues de l'environnement (`true`, `TRUE`, `1`, `yes`, `oui`, `false`, `0`, etc.).
2. **`test_mock_ollama_urlopen_version_and_tags`** : vérifie les réponses JSON des endpoints simulés `GET /api/version` et `GET /api/tags` (présence de `config.OLLAMA_MODEL` et `gemma4:26b`).
3. **`test_mock_ollama_urlopen_unknown_endpoint_returns_404`** : vérifie qu'un endpoint inconnu lève une `HTTPError` 404.
4. **`test_mock_ollama_urlopen_invalid_json_returns_400`** : vérifie qu'un corps JSON malformé sur `/api/chat` lève une `HTTPError` 400.
5. **`test_mock_ollama_urlopen_chat_envelope`** : vérifie que `POST /api/chat` retourne une enveloppe Ollama complète (`done`, `done_reason`, `message.content`) décodable et valide.
6. **`test_llm_check_ollama_reachable_when_mock_ai`** : valide que `check_ollama_reachable(fetch_models=True, validate_model=True)` traverse la logique HTTP sans appel réseau réel.
7. **`test_llm_generate_commit_traverses_call_chat_json_when_mock_ai`** : vérifie via espionnage (`wraps=llm.call_chat_json`) que `generate_commit_message` exécute réellement la construction du prompt, `call_chat_json()` et la validation.
8. **`test_llm_generate_commit_mock_ai_feedback_forces_type`** : vérifie que l'override déterministe de type s'applique sur le résultat final en mode mock.
9. **`test_release_notes_traverses_call_chat_json_when_mock_ai`** : vérifie la traversée de `call_chat_json()` et de la validation pour `generate_release_notes`.
10. **`test_conflict_resolver_traverses_call_chat_json_when_mock_ai`** : vérifie la traversée de `call_chat_json()` et de la validation pour `suggest_conflict_resolution`.
11. **`test_vision_traverses_call_chat_json_when_mock_ai`** : vérifie la traversée de `call_chat_json()` et de l'encodage base64 pour `describe_image_change` (ajout et modification).
12. **`test_core_action_generate_commit_with_mock_ai`** : valide l'action `generate-commit` du service core sous mode mock.
13. **`test_core_action_release_notes_with_mock_ai`** : valide l'action `release-notes` du service core sous mode mock.
14. **`test_core_action_ping_ollama_with_mock_ai`** : valide l'action `ping-ollama` du service core sous mode mock.

## Stratégie de test

Les tests s'exécutent entièrement hors-ligne. `urllib.request.urlopen` est remplacé par une fonction levant `AssertionError` pour garantir qu'aucun appel réseau réel n'a lieu lorsque `MOCK_AI=True`.

## Exécution des tests

```bash
pytest test/test_mock_ai.py
```
