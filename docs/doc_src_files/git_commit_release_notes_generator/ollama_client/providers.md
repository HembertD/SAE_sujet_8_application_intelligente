# Adaptateurs fournisseurs LLM

Fichier source associé : `src/git_commit_release_notes_generator/ollama_client/providers.py`

## Description

Implémente les adaptateurs concrets de l'interface [`LLMProvider`](base.md) pour les deux modes de connexion :

- **Mode Par URL** (`OllamaProvider`, par défaut) : serveur Ollama local, Docker ou distant (`/api/chat`, `/api/tags`, `/api/version`, streaming NDJSON).
- **Mode Par clé API** (détection automatique depuis `LLM_API_KEY` via `config.detect_provider_from_api_key()`, ou sélection explicite via `LLM_PROVIDER`) :
  - `AnthropicProvider` (`anthropic`) : API Anthropic Messages (`/v1/messages`, `/v1/models`) avec sortie JSON contrainte par Tool Use forcé (`tool_choice`), fusion des messages consécutifs du même rôle, vision (`image` base64) et streaming SSE. Lorsque `LLM_REASONING_EFFORT` active l'Extended Thinking (`thinking.type="enabled"`), l'API Anthropic impose `tool_choice: {"type": "auto"}` : la sortie structurée n'est plus contrainte à la source pour cette combinaison, mais un appel manquant est rattrapé par `MalformedResponseError` puis par le retry de `llm.py`.
  - `OpenAICompatibleProvider` (et sous-classe `OpenAIProvider`) : couvre **OpenAI (ChatGPT)** ainsi que 9 fournisseurs OpenAI-compatibles supplémentaires (**Google Gemini**, **Groq**, **OpenRouter**, **xAI (Grok)**, **DeepSeek**, **Mistral AI**, **Perplexity**, **Fireworks AI** et **Hugging Face**) via `/chat/completions` et `/models` (mode `json_schema` strict ou `json_object` avec rappel de schéma selon le fournisseur, vision `image_url`, streaming SSE). Ces 9 fournisseurs additionnels partagent l'adaptateur OpenAI-compatible et sont couverts par des tests simulés (non vérifiés contre les API réelles en CI).
- `get_provider(provider_name=None)` : fabrique qui résout le fournisseur actif depuis `config.get_active_provider()`.

## Sécurité et gestion d'erreurs

- Les clés API (`LLM_API_KEY`, `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, etc.) ne sont jamais journalisées, ni incluses dans les messages d'erreur, ni affichées sur `stdout` (et la saisie CLI masque l'écho terminal). La clé enregistrée dans `.env` (ignoré par Git) reste locale : ne pas partager ce fichier.
- Des messages d'erreur explicites en français distinguent clé manquante, clé invalide (`401`), accès refusé (`403`), modèle inconnu (`404`), quota dépassé (`429`), surcharge Anthropic (`529`) et timeout réseau.
- Tous les appels HTTP transitent par `llm._urlopen()` afin que les tests unitaires et le mode `MOCK_AI=true` fonctionnent de manière uniforme pour tous les fournisseurs.
