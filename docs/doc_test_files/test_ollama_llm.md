# Tests du client Ollama

Fichier source associé : test/test_ollama_llm.py

## Description

Ce module couvre la logique de validation et d’interaction avec le client Ollama. Il vérifie notamment le comportement du code qui transforme un diff en un message de commit conforme à la norme Conventional Commits.

## Ce qui est testé

- la génération d’un message de commit valide dès le premier essai ;
- le mécanisme de retry lorsqu’une réponse est invalide ;
- l’échec après plusieurs réponses invalides ;
- les règles de validation du message (`type`, `scope`, `subject`) ;
- la vérification de joignabilité rapide et extraction des modèles via `check_ollama_reachable()` / `ping_ollama()` (succès, échec réseau, mesure de latence, récupération des modèles avec `fetch_models`, sérialisation `to_dict`, compatibilité tuple) ;
- la liste des modèles installés via `list_ollama_models()` (issue #111) : ordre du serveur conservé, doublons ignorés, entrées sans nom ou au nom non texte (`42`, `null`, espaces seuls) écartées et espaces autour du nom retirés, liste vide pour un serveur sans modèle, `OllamaCallError` si le serveur est injoignable (`URLError`, `TimeoutError`) ou si la réponse est inexploitable (JSON invalide, champ `models` absent, liste à la racine), et `check_ollama_reachable()` qui reste joignable quand seul `/api/tags` échoue ; avec `validate_model=True`, un serveur joignable dont `/api/tags` renvoie une liste vide est refusé (`reachable=False`, message « Aucun modèle n'est installé » et commande `ollama pull`), alors que sans validation il reste joignable ;
- la validation du modèle configuré (`validate_model=True`) : échec explicite avec la liste des modèles disponibles dans le message si `OLLAMA_MODEL` n'y figure pas, succès si présent, et absence de faux positif si `/api/tags` lui-même a échoué (liste vide — on ne peut pas affirmer l'absence de ce qu'on n'a pas pu lire) ;
- la compatibilité avec les anciennes structures de données binaires ;
- le résumé de diff envoyé au modèle (`_build_diff_summary`) : un fichier binaire y est présenté explicitement comme tel (`binaire : contenu non lisible...`) au lieu d'un `+0/-0` suivi d'un patch vide ;
- l'override déterministe du type via `feedback` : une consigne contenant une formulation d'intention explicite ("c'est un fix, je veux un fix") force le type final même si le modèle en propose un autre ; une consigne sans mot-clé de type, ou avec deux types contradictoires, ne déclenche aucun override ; la simple présence du mot "test" (homonyme d'un type et d'un mot français courant) sans formulation d'intention ne doit pas non plus déclencher d'override ; `_extract_forced_type()` est aussi testée directement, isolément de la génération ;
- le retry sur réponse non-JSON (`MalformedResponseError`) : une première réponse dont le `content` n'est pas du JSON déclenche le même mécanisme de retry que pour une réponse invalide côté règles métier ; si les deux essais échouent avec du contenu non-JSON, `CommitMessageValidationError` est levée au lieu de propager l'erreur brute ;
- les erreurs HTTP : un `404` avec un corps `{"error":"model ... not found"}` produit un message explicite invitant à installer le modèle (`ollama pull`), tandis qu'une autre erreur HTTP conserve le code et le détail renvoyés par Ollama ;
- l'extraction et le streaming temps réel des métriques (tokens et durée) : `test_call_chat_json_extracts_token_and_duration_metrics`, `test_track_generation_streams_live_ndjson_progress` (serveur HTTP local émettant des chunks NDJSON `thinking` puis `content` jusqu'à `done: true`), `test_track_generation_accumulates_tokens_across_retry` (cumul sur 2 essais) et `test_call_chat_json_stream_interrupted_without_done_raises`.

## Stratégie de test

Les appels réseau réels sont évités par remplacement de `urllib.request.urlopen` avec un faux objet de réponse. Cela permet de simuler le comportement de Ollama sans dépendre d’un service distant.

## Cas importants

### génération réussie au premier essai

Le test vérifie qu’un payload bien formé est accepté et transformé en objet métier avec les bons champs : type, scope et subject.

### retry puis succès

Lorsque la première réponse est invalide, le système réessaie avec une seconde réponse. Cela confirme que la logique de récupération est bien mise en place.

### validation stricte du message

Le test contrôle que les sujets terminés par un point, ainsi que les types inconnus, sont rejetés pour rester conforme à la convention de messages attendue.

## Points de vigilance

- La validation doit rester stricte pour éviter des messages de commit peu lisibles ou incohérents.
- Le mécanisme de retry ne doit pas masquer des erreurs de fond ou des réponses non exploitables.
- La compatibilité avec les objets historiques de type `binary` doit être conservée pour ne pas casser les données existantes.
- La détection d'un type imposé par `feedback` doit rester prudente : exiger une formulation d'intention explicite, pas la simple présence du mot, sinon toute mention anodine d'un mot comme "test" casserait le type choisi par le modèle.
