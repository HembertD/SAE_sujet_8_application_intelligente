# Base client LLM (`LLMProvider`)

Fichier source associé : `src/git_commit_release_notes_generator/ollama_client/base.py`

## Description

Définit la classe abstraite `LLMProvider` (`abc.ABC`), contrat commun à tous les adaptateurs de fournisseurs LLM (`OllamaProvider`, `OpenAIProvider`, `AnthropicProvider` dans [providers.md](providers.md)).

## Méthodes du contrat

- `get_model()` : retourne le nom du modèle configuré pour ce fournisseur.
- `call_chat_json(messages, json_schema, tracker=None)` : envoie une conversation avec contrainte JSON structurée et renvoie le dictionnaire parsé.
- `list_models(timeout=3.0)` : renvoie la liste des modèles disponibles auprès du fournisseur.
- `check_reachable(timeout=3.0, fetch_models=False, validate_model=False)` : vérifie la joignabilité et la validité de la configuration du fournisseur (retourne un `PingResult`).
