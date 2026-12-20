# Client LLM

Fichier source associé : src/git_commit_release_notes_generator/ollama_client/llm.py

## Description

Ce module gère la génération du message de commit via la couche LLM multi-fournisseurs (Ollama par défaut, OpenAI/ChatGPT et Anthropic/Claude via `providers.get_provider()`). Il construit le résumé du diff, délègue l’appel structuré au fournisseur actif via `call_chat_json()`, valide la réponse JSON et la transforme en objet métier `CommitMessage`.

## Flux de travail

1. Rejeter immédiatement une liste de fichiers vide (`ValueError`), sans appel réseau.
2. Lire les fichiers différences et les convertir en résumé exploitable.
3. Construire le prompt système et le message utilisateur.
4. Appeler Ollama via une requête JSON structurée, avec une fenêtre de contexte (`num_ctx`) fixée explicitement.
5. Vérifier que la réponse est bien un JSON conforme.
6. En cas d’erreur, relancer une seconde fois avec le message invalidé en contexte.
7. Convertir la réponse validée en objet CommitMessage.

## Points clés

- format : le modèle répond avec un schéma JSON strict ;
- validation : le code refuse les messages trop longs, absents ou non conformes ;
- robustesse : un retry est tenté pour corriger une réponse invalide — y compris si le contenu renvoyé n'est carrément pas du JSON (`MalformedResponseError`), pas seulement en cas d'échec des règles métier (`_validate`) ;
- fenêtre de contexte : `options.num_ctx` est fixé explicitement dans la requête (`OLLAMA_NUM_CTX`, config.py) car Ollama utilise sinon une fenêtre par défaut bien plus petite que celle annoncée pour le modèle, ce qui tronquait silencieusement les diffs volumineux ;
- disponibilité : `check_ollama_reachable()` permet de vérifier rapidement (quelques secondes) si le serveur répond, avant de lancer une génération qui pourrait sinon attendre le timeout complet ;
- erreurs HTTP : `call_chat_json()` intercepte `urllib.error.HTTPError` avant `OSError`, lit le corps JSON renvoyé par Ollama et distingue un modèle absent (`404` + `model ... not found`) d'une erreur serveur générique. Le message invite alors à lancer `ollama pull <modèle>` ou à vérifier `OLLAMA_MODEL`, au lieu d'annoncer à tort que le serveur est injoignable ;
- annulation (issue #83) : `install_signal_handlers()` transforme `SIGINT`/`SIGTERM` en annulation propre. `request_cancellation()` positionne un indicateur et ferme toutes les réponses HTTP actives : la lecture NDJSON s'arrête immédiatement et `CancelledByUserError` est remonté au `core.py`, qui renvoie `{"success": false, "cancelled": true, ...}` lisible par le client Go ;
- **comparison de dates flexibles** : `_is_iso_date()` dans `git_wrapper.py` permet de comparer lexicographiquement `since`/`until` seulement si les deux sont au format ISO `YYYY-MM-DD`. Pour les formats relatifs (`7 days ago`, `yesterday`, `now`), la comparaison est déléguée à Git via `--since/--until`, évitant les faux positifs lexicographiques (ex: `'yesterday' > 'now'`).
- simulation hors-ligne : si `config.MOCK_AI` est activé, la fonction interne `_urlopen()` délègue les requêtes HTTP à `mock_llm.mock_ollama_urlopen()` sans appel réseau réel, tout en laissant toute la chaîne de prompts, sérialisation, décodage JSON, streaming NDJSON, métriques et validation s'exécuter normalement ;
- suivi des tokens et streaming NDJSON : `GenerationTracker` et le context manager `track_generation(on_progress, stream)` cumulent en temps réel la durée et les tokens consommés sur toute la session (vision d'images, génération et éventuels retries). Lorsque `stream=True`, `call_chat_json()` interroge `/api/chat` en mode streaming NDJSON, émet des événements de progression (`prompt`, `thinking`, `generating`) via `on_progress`, puis applique les compteurs exacts (`prompt_eval_count`, `eval_count`, durées serveur) à la réception du chunk final `done=true`. Les compteurs résultants sont exposés dans `CommitMessage.metrics` et `tracker.to_metrics()`.
- override déterministe du type : si le `feedback` utilisateur contient une formulation d'intention explicite ("c'est un fix", "je veux un feat", "type: chore") suivie d'un seul type Conventional Commits connu, `_extract_forced_type()` le détecte et `_apply_forced_type()` l'impose sur le `CommitMessage` final, quel que soit ce que le modèle a réellement répondu pour ce champ. Le modèle garde la main sur `subject`/`body`/`scope`. Si aucun type n'est cité, ou si plusieurs types contradictoires le sont, aucun override n'est appliqué. Une formulation d'intention est exigée (pas la simple présence du mot) car certains types (`test`) sont aussi des mots français courants.

## Fonctions exposées

- `generate_commit_message(diff_files, feedback="")` : fonction principale, décrite ci-dessus. Le `feedback` sert à la fois de consigne de révision injectée dans le prompt et, si un type y est explicitement cité, de source d'override déterministe du type final.
- `list_ollama_models(timeout=3.0)` : renvoie la liste des noms de modèles installés sur le serveur (`GET /api/tags`), dans l'ordre du serveur et sans doublons. Seuls les noms texte non vides sont retenus (espaces retirés) : un nom numérique ou `null` renvoyé par un serveur défectueux ne devient pas un modèle « choisissable ». Une liste vide signifie « serveur joignable mais aucun modèle installé ». Lève `OllamaCallError` si le serveur est injoignable ou si la réponse est illisible (JSON invalide, champ `models` absent) : l'appelant peut ainsi distinguer « aucun modèle » de « liste impossible à obtenir ». Utilisée par `check_ollama_reachable()` et donc, côté Go, par la vérification du modèle au démarrage et l'option `[L]` de l'écran Configuration (issue #111).
- `check_ollama_reachable(timeout=3.0, fetch_models=False, validate_model=False)` (alias `ping_ollama`) : fonction unique et centralisée de diagnostic Ollama. Vérifie la joignabilité (`/api/version`), mesure la latence réseau en millisecondes et extrait optionnellement les modèles installés (`/api/tags` si `fetch_models=True`). Retourne un objet `PingResult(reachable, error, latency_ms, installed_models)` déballable directement en tuple `(reachable, error)` ou sérialisable via `.to_dict()`. Utilisée de manière transverse par `action_generate_commit`, `action_release_notes` et `action_ping_ollama` (écran de configuration Go).
- `validate_model=True` (implique `fetch_models=True`) : vérifie en plus que `OLLAMA_MODEL` figure bien dans la liste des modèles installés sur le serveur, et renvoie `reachable=False` avec un message explicite listant les modèles disponibles si ce n'est pas le cas — *avant* toute tentative de génération, plutôt que de découvrir l'absence du modèle après coup via une erreur HTTP 404 réactive. Utilisé par `action_generate_commit` et `action_release_notes` ; pas par `action_ping_ollama`, qui ne fait que lister les modèles pour affichage sans présumer d'un modèle "attendu".

## Dépendances

- [config.md](../config.md)
- [models.md](../models.md)
- [mock_llm.md](mock_llm.md)
- [exceptions.md](exceptions.md)
- [commit_message_system.md](prompts/commit_message_system.md)

## Détails déplacés du code source

- `PingResult` : outre l'accès par attributs (`.reachable`, `.latency_ms`, `.error`, `.installed_models`), il supporte le déballage en tuple (`reachable, error = check_ollama_reachable()`) via `__iter__`/`__getitem__`, et la comparaison directe à un tuple de 2 éléments via `__eq__`. `to_dict()` renvoie `success`, `reachable`, `latency_ms`, `installed_models`, et n'ajoute la clé `error` que si elle est non vide.
- `check_ollama_reachable()` : ne lève jamais d'exception ; mesure la latence via `/api/version`, et n'interroge `/api/tags` (via `list_ollama_models()`) que si `fetch_models=True` ; une `OllamaCallError` levée par cette récupération est seulement tracée en `debug`, le serveur restant considéré comme joignable. Avec `validate_model=True`, trois cas sont distingués : serveur injoignable (`reachable=False`), serveur joignable **sans aucun modèle** (`reachable=False`, message « Aucun modèle n'est installé… » avec la commande `ollama pull`), et modèle configuré absent (`reachable=False` avec la liste des modèles disponibles). La validation n'est appliquée que si `/api/tags` a pu être lu, même vide : un échec de lecture de `/api/tags` ne doit jamais faire conclure à tort que le modèle configuré est absent. Sans `validate_model` (ping de l'écran Configuration), un serveur vide reste joignable : c'est l'interface qui explique qu'aucun modèle n'est installé.
- `generate_commit_message()` : un seul retry est tenté, pour deux causes possibles — échec de `_validate()` (réponse JSON mais non conforme aux règles métier) ou `MalformedResponseError` (réponse pas du tout JSON malgré le format contraint). Dans les deux cas, la réponse invalide est réinjectée comme message `assistant` (JSON sérialisé, ou contenu brut si non-JSON), suivie d'un message `user` signalant l'erreur constatée et exigeant un JSON conforme. Si le second essai échoue aussi (pour l'une ou l'autre des deux causes), lève `CommitMessageValidationError` plutôt que de renvoyer un message bancal.
- `_build_diff_summary()` : assemble un résumé textuel `Fichier: {path} (statut={status}, +{added}/-{removed})` suivi du `patch`, fichiers joints par une double newline. Un fichier binaire (`is_binary=True`, patch vide) est présenté comme `binaire : contenu non lisible, déduire l'intention du nom et du statut`, pour que le modèle propose un commit cohérent (ex: `chore: ajout de l'archive de sauvegarde`) au lieu de recevoir un patch vide sans explication.
- `_validate(raw)` : retourne `None` si valide, sinon un message explicite (`type` hors liste autorisée, `subject` manquant ou vide, `subject` de plus de 72 caractères, `subject` se terminant par un point).
- `_to_commit_message(raw)` : mappe `type`, `scope`, `subject`, `body` du dictionnaire validé vers `CommitMessage`.
- `_extract_forced_type(feedback)` : détecte si le feedback impose explicitement un type. Un préfixe d'intention explicite est requis avant le mot-clé de type (`c'est`, `je veux`, `mets en`, `type:`, ...) sinon un mot comme `test` matcherait n'importe quelle phrase française normale sans rapport avec une consigne. Si un seul type connu est trouvé, il est appliqué de façon déterministe ; si aucun ou plusieurs types contradictoires sont trouvés, retourne `None` et le modèle garde la main.
- `_apply_forced_type(msg, forced_type)` : écrase `msg.type` par le type imposé (avec trace `info` du type proposé par le modèle) ; appliqué à la sortie validée de `generate_commit_message` (premier essai ou retry).

## Commentaires de fonction (dupliqués du code source)

- `_extract_forced_type()` : Détecte le type imposé explicitement par le retour utilisateur.
- `_apply_forced_type()` : Applique le type imposé au message généré si nécessaire.
- `PingResult.__iter__()` : Permet le déballage du résultat en tuple.
- `PingResult.__getitem__()` : Permet l'accès au résultat par index.
- `PingResult.__eq__()` : Compare le résultat à un tuple ou un objet.
- `PingResult.to_dict()` : Sérialise le résultat du diagnostic en dictionnaire.
- `check_ollama_reachable()` : Vérifie la joignabilité du serveur Ollama et mesure la latence.
- `generate_commit_message()` : Génère un message de commit à partir des diffs stagés.
- `_build_diff_summary()` : Assemble le résumé textuel des diffs pour le prompt.
- `_call_chat()` : Envoie les messages au chat Ollama et renvoie le JSON.
- `_validate()` : Valide la réponse brute et signale l'erreur éventuelle.
- `_to_commit_message()` : Convertit la réponse validée en objet CommitMessage.
