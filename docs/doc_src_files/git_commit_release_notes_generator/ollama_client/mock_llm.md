# Module de Simulation du Serveur Ollama (Mock HTTP)

Fichier source associé : `src/git_commit_release_notes_generator/ollama_client/mock_llm.py`

## Description

Ce module simule le serveur HTTP Ollama lui-même au niveau du transport (`urllib.request.urlopen`), afin que toute la chaîne applicative (construction des prompts, sérialisation JSON, `call_chat_json()`, décodage JSON et validation métier) soit réellement traversée en mode `MOCK_AI=true` sans nécessiter de serveur Ollama actif.

## Responsabilités

- Simuler l'endpoint `GET /api/version` en retournant une version factice du serveur (`0.6.0-mock`) ;
- Simuler l'endpoint `GET /api/tags` en retournant une liste de modèles installés incluant systématiquement `config.OLLAMA_MODEL` (pour satisfaire `validate_model=True`) ainsi que des modèles de référence (`gemma4:26b`, `gemma4:12b`, `mistral:latest`, `codellama:7b`, `mock-ia:latest`) ;
- Simuler l'endpoint `POST /api/chat` en inspectant le corps JSON de la requête (`messages` et schéma `format`) pour produire une enveloppe Ollama complète (`done: true`, `done_reason: "stop"`, `message.content` sérialisé en JSON) adaptée à chaque cas d'usage :
  - génération de message de commit (`type`, `scope`, `subject`, `body`, avec prise en compte de la consigne utilisateur) ;
  - génération de release notes (`markdown`, avec extraction des tags source/cible) ;
  - review de Pull Request ou de branche (`summary`, `positives`, `blocking_issues`, `suggestions`, `verdict` et `markdown`) ;
  - résolution de conflit de merge (`resolved_code` conservant `"ours"`, `explanation`) ;
  - description d'image par modèle de vision (`description`, différenciant ajout/suppression et comparaison avant/après) ;
- Retourner des erreurs HTTP réalistes (`HTTPError` 400 sur JSON invalide, 404 sur endpoint inconnu) ;
- Offrir un mode espion JSONL, une simulation de pannes/cas limites et des réponses contextualisées pilotés dynamiquement par variables d'environnement pour les tests E2E (Go CLI / Playwright).

## Variables d'environnement dynamiques (lues via `os.environ.get`)

### `MOCK_AI_TRACE_FILE`
Si définie (chemin vers un fichier `.jsonl`), ajoute une ligne JSON (UTF-8, création automatique des dossiers parents) pour chaque appel à `mock_ollama_urlopen()`, même en cas d'erreur simulée ou de retry :
- **Champs communs** : `endpoint`, `method`, `scenario`, `status` (`0` si `URLError`) ;
- **Champs supplémentaires pour `POST /api/chat`** (JSON entrant valide) : `model`, `num_ctx`, `schema_keys`, `message_count`, `total_content_chars`, `has_images`, `image_count`, `image_b64_lengths`, `user_contents`.

### `MOCK_AI_SCENARIO`
Permet de simuler des pannes et cas limites (défaut : `normal`) :
- `normal` : réponses `200 OK` valides (comportement nominal rétrocompatible à 100 %) ;
- `unreachable` : lève `urllib.error.URLError` sur tous les endpoints (`status: 0` en trace) ;
- `model_missing` : `/api/version` retourne `200 OK`, `/api/tags` ne retourne que `autre-modele:latest` (en excluant `config.OLLAMA_MODEL`), et `POST /api/chat` lève `HTTPError(404)` avec `"model '<OLLAMA_MODEL>' not found"` ;
- `http_500` : `/api/version` et `/api/tags` retournent `200 OK`, mais `POST /api/chat` lève `HTTPError(500)` ;
- `malformed_once` : `POST /api/chat` renvoie `"réponse brute non JSON"` au 1er appel (aucun message `assistant` dans `messages`), puis une réponse JSON valide au 2e appel (après retry) ;
- `malformed_always` : `POST /api/chat` renvoie toujours `"réponse brute non JSON"` ;
- `invalid_schema_once` : `POST /api/chat` renvoie au 1er appel un JSON syntaxiquement valide mais invalide métier pour le schéma demandé (commit invalide, markdown vide, description vide, verdict/résumé de review invalides ou marqueurs de conflit conservés), puis une réponse valide au retry ;
- `incomplete_done` : `POST /api/chat` renvoie `done=False` et `done_reason="length"`.

### `MOCK_AI_CONTEXTUAL_RESPONSES`
Booléen opt-in (`false` par défaut) :
- Lorsque activé (`true`), intègre les chemins de fichiers extraits du diff dans `subject` (≤ 72 caractères, sans point final) et `body` pour les commits, et liste les commits extraits (`- [<sha>] <titre>`) sous `## Changements` pour les release notes.

## Classes et fonctions exposées

| Symbole | Rôle |
|---|---|
| `_MockHTTPResponse` | Réponse HTTP simulée compatible avec le gestionnaire de contexte `urlopen` (`.read()`, `.status`, `__enter__`, `__exit__`). |
| `_MockStreamHTTPResponse` | Réponse HTTP NDJSON simulée pour le streaming (`/api/chat` avec `stream=True`, `.readline()`, `.read()`). |
| `mock_ollama_urlopen(request, timeout=0, stream_delay=0.0)` | Point d'entrée unique simulant `urllib.request.urlopen` pour `/api/version`, `/api/tags` et `/api/chat` (JSON et streaming NDJSON avec métriques). |
| `mock_token_metrics(prompt_text, output_text)` | Produit des compteurs simulés (`prompt_eval_count`, `eval_count`, `thinking_tokens`, `output_tokens`, durées) cohérents pour le mode hors-ligne et le streaming. |

## Points clés

- **Zéro court-circuit métier** : `llm.py`, `release_notes.py`, `conflict_resolver.py` et `vision.py` exécutent exactement le même code en mode `MOCK_AI=true` qu'en production ; seul le transport HTTP (`llm._urlopen`) bascule vers `mock_ollama_urlopen`.
- **Lecture dynamique** : les variables `MOCK_AI_*` sont lues à chaque requête via `os.environ.get()`, ce qui permet aux tests de changer de scénario ou de fichier de trace sans recharger `config.py`.
- **Contrat Go ↔ Python** : aucune sortie sur `stdout` (`print()` interdit).
