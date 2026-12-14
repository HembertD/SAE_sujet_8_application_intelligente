# Tests des contrôles qualité des prompts

Fichier source associé : test/test_prompt_scenarios.py

## Description

Tests rapides, sans modèle, des contrôles de [prompt_scenarios.md](fixtures/prompt_scenarios.md) et du script [run_metrics.md](../doc_scripts_files/run_metrics.md). Ces contrôles jugent les sorties du vrai modèle : chaque test vérifie qu'un contrôle accepte une sortie conforme et relève le défaut qu'il vise.

## Cas de tests couverts

1. **`test_looks_english`, `test_count_sentences`** : heuristiques de langue et de nombre de phrases.
2. **`test_check_commit_message_*`** : message conforme accepté ; type inattendu, subject en anglais, majuscule initiale, type répété, scope de plusieurs mots et body qui répète le subject relevés.
3. **`test_check_release_notes_*`** : notes conformes acceptées ; titre inattendu, section vide, titre de section non prévu, commit oublié, entrée en trop, bloc de code et mauvaise section relevés.
4. **`test_check_conflict_*`** : imports combinés acceptés ; intention perdue, fichier Python invalide, contexte dupliqué et incompatibilité non signalée relevés.
5. **`test_make_png_produces_valid_png`** : le PNG généré a la bonne signature, les bonnes dimensions et des données décompressables.
6. **`test_check_image_description*`** : description conforme acceptée ; anglais et mot attendu absent relevés ; comparaison mot à mot (« or » n'est pas reconnu dans « orange ») ; une image supprimée décrite sans mention de la suppression est relevée (`test_check_image_description_requires_change_nature`, cas réel observé sur `gemma-4-26b-a4b-it`).
7. **`test_run_metrics_*`** : `build_cases` couvre les quatre prompts ; le rapport compte séparément conformité, qualité et retry ; le JSON est écrit après chaque génération et relu par `--report`.
