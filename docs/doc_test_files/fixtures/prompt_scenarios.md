# Scénarios et contrôles qualité des prompts

Fichier source associé : test/fixtures/prompt_scenarios.py

## Description

Ce module complète les [golden diffs](golden_diffs.md) pour mesurer les quatre prompts du module C (#124). Le code valide déjà le **format** des réponses (JSON, type autorisé, absence de marqueurs de conflit...). Ces contrôles vérifient le **fond** : une réponse au format valide peut rester hors consigne.

Chaque contrôle est une fonction pure qui renvoie la liste des problèmes constatés, sous la forme `catégorie : détail` (liste vide = conforme). [run_metrics.md](../../doc_scripts_files/run_metrics.md) les applique aux sorties du vrai modèle.

## Scénarios et contrôles

| Prompt | Scénarios | Contrôles (`check_*`) |
|---|---|---|
| Commit | `COMMIT_SCENARIOS` : faute de frappe d'un caractère (`docs`), correctif dans du code commenté en anglais (`fix`), gros diff de 12 fichiers (`feat`) | type attendu, subject en français et sans majuscule initiale, type non répété dans le subject, scope en un seul mot, body en français et différent du subject |
| Release notes | `RELEASE_SCENARIOS` : commits mixtes, correctifs seuls, messages non conventionnels (merge, `WIP`) | titre exact avec les tags, seules les 3 sections prévues, aucune section vide, pas de bloc ```` ``` ````, aucun commit oublié ni inventé, chaque commit dans la bonne section, contenu en français |
| Conflits | `CONFLICT_SCENARIOS` : deux imports indépendants, timeout contradictoire, corps de fonction indenté avec contexte, liste Markdown | intentions des deux côtés conservées, contexte non dupliqué, fichier Python valide après réinsertion (`ast.parse`), incompatibilité signalée, explication en français |
| Images | `VISION_SCENARIOS` : disque rouge ajouté, carré bleu devenu vert, carré jaune supprimé | 2 phrases au plus, 300 caractères au plus, en français, nature du changement (ajout / suppression) et couleurs et formes attendues présentes (comparaison mot à mot) |

## Points clés

- Les images sont générées par `make_png()` (PNG RGB minimal avec `zlib` et `struct`) : aucune dépendance à Pillow.
- `looks_english()` est une heuristique simple (mots anglais courants contre mots français courants), suffisante pour repérer une réponse rédigée en anglais.
- `FakeCommit` reprend l'interface des commits du GitWrapper (`sha`, `message`).
- Les contrôles eux-mêmes sont testés sans modèle par [test_prompt_scenarios.md](../test_prompt_scenarios.md) : s'ils se trompaient, les métriques présentées seraient fausses.
