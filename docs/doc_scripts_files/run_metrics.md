# Script de mesure des prompts (conformité, qualité, latence)

Fichier source associé : scripts/run_metrics.py

## Description

Outil de développement (pas le module lui-même) qui fait tourner les quatre générations du module C sur des scénarios figés et mesure, pour chaque prompt de `ollama_client/prompts/` :

- **la conformité** : le code a accepté la réponse (JSON valide et règles de format respectées), éventuellement après le retry unique ;
- **le retry** : la première réponse a été refusée, puis corrigée ;
- **la qualité** : les contrôles de [prompt_scenarios.md](../doc_test_files/fixtures/prompt_scenarios.md) ne relèvent aucun problème (type attendu, langue, section vide, commit oublié, contexte dupliqué...) ;
- **la latence** moyenne, minimale et maximale.

| Prompt | Fonction appelée | Scénarios |
|---|---|---|
| `commit` | `generate_commit_message()` | 9 golden diffs + 3 cas limites |
| `release` | `generate_release_notes()` | 3 listes de commits |
| `conflict` | `suggest_conflict_resolution()` | 4 sections en conflit |
| `vision` | `describe_image_change()` | 3 images générées (ajout, changement, suppression) |

## Usage

```bash
python scripts/run_metrics.py                         # commit sur les 9 golden diffs (comportement historique)
python scripts/run_metrics.py --prompt all --runs 2   # les 4 prompts, 2 essais par scénario
python scripts/run_metrics.py --prompt release --json mesure.json
python scripts/run_metrics.py --report mesure.json    # réaffiche le rapport d'une mesure, sans rien générer
```

- `--runs N` répète chaque scénario : la génération n'est pas déterministe, un seul essai ne dit rien de la stabilité.
- `--json` enregistre le détail (sortie, problèmes relevés, erreur, latence) **après chaque génération** : une mesure interrompue garde ce qui a été mesuré.
- La progression s'affiche sur stderr, le rapport sur stdout.

## Points clés

- Écrit volontairement sur stdout : ce n'est pas le module de production, qui lui doit rester silencieux.
- Nécessite un accès réseau au fournisseur LLM configuré dans le `.env`, aucun mock.
- `_RetryCounter` compte les `warning` contenant `invalide` émis par les modules `ollama_client` pour détecter les retries, sans toucher à leur API publique.
- Un dépassement du délai `OLLAMA_TIMEOUT_S` compte comme un échec de conformité : sur le serveur partagé, il faut le distinguer d'un vrai défaut de prompt (voir ci-dessous).
- Sert de base chiffrée pour la soutenance : taux de conformité, taux de qualité, latence moyenne.

## Mesure de départ (#124, 14/12/2026)

Prompts d'origine, `gemma4:26b` sur le serveur partagé de l'IUT, `--prompt all --runs 2` (38 générations sur 44 avant arrêt volontaire) :

- **34 générations acceptées sur 34 abouties, aucun problème de qualité relevé**, sur les quatre prompts ;
- **4 échecs, tous des dépassements du délai de 300 s** (`release` ×2, `conflict` ×2), sans réponse invalide ;
- latences très variables (23 s à 265 s par génération) : un autre modèle tournait en même temps sur le serveur, qui calcule sur CPU (`size_vram: 0` dans `/api/ps`) et rechargeait `gemma4:26b` entre les requêtes.

Ces latences ne sont donc pas représentatives. La mesure après modification des prompts reste à faire à un moment où le serveur est calme, avec un seul passage (`--prompt all`).

## Dépendances

- [llm.md](../doc_src_files/git_commit_release_notes_generator/ollama_client/llm.md), [release_notes.md](../doc_src_files/git_commit_release_notes_generator/ollama_client/release_notes.md), [conflict_resolver.md](../doc_src_files/git_commit_release_notes_generator/ollama_client/conflict_resolver.md), [vision.md](../doc_src_files/git_commit_release_notes_generator/ollama_client/vision.md)
- [golden_diffs.md](../doc_test_files/fixtures/golden_diffs.md), [prompt_scenarios.md](../doc_test_files/fixtures/prompt_scenarios.md)

## Commentaires de fonction (dupliqués du code source)

- `_RetryCounter.emit()` : compte les avertissements signalant une génération invalide.
- `build_cases()` : construit la liste des scénarios du prompt demandé (`all` pour les quatre).
- `run_cases()` : lance chaque scénario `runs` fois, et réécrit le JSON après chaque génération.
- `print_report()` : affiche, par prompt, le tableau par scénario puis les taux de conformité, de qualité, de retry, les latences et le décompte des problèmes relevés.
- `main()` : point d'entrée (`--prompt`, `--runs`, `--json`, `--report`).
