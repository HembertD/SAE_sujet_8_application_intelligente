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
  - résolution de conflit de merge (`resolved_code` conservant `"ours"`, `explanation`) ;
  - description d'image par modèle de vision (`description`, différenciant ajout/suppression et comparaison avant/après) ;
- Retourner des erreurs HTTP réalistes (`HTTPError` 400 sur JSON invalide, 404 sur endpoint inconnu).

## Classes et fonctions exposées

| Symbole | Rôle |
|---|---|
| `_MockHTTPResponse` | Réponse HTTP simulée compatible avec le gestionnaire de contexte `urlopen` (`.read()`, `.status`, `__enter__`, `__exit__`). |
| `mock_ollama_urlopen(request, timeout=0)` | Point d'entrée unique simulant `urllib.request.urlopen` pour `/api/version`, `/api/tags` et `/api/chat`. |

## Points clés

- **Zéro court-circuit métier** : `llm.py`, `release_notes.py`, `conflict_resolver.py` et `vision.py` exécutent exactement le même code en mode `MOCK_AI=true` qu'en production ; seul le transport HTTP (`llm._urlopen`) bascule vers `mock_ollama_urlopen`.
- **Déterminisme** : Les réponses générées restent prévisibles pour faciliter les tests automatisés et le développement hors-ligne.
