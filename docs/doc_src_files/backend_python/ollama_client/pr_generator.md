# `ollama_client/pr_generator.py`

## Rôle

Génère le titre et la description Markdown structurée d'une Pull Request en français à partir de la liste des commits et du résumé de diff entre `<base_branch>...HEAD`.

## Contrat

- **Entrée** : `commits`, `diff_summary`, `head_branch`, `base_branch`, `feedback` optionnel.
- **Sortie** : `PRProposal(title, body, metrics)` validé (JSON contraint avec 1 retry automatique).
- **Erreur** : lève `PRGenerationError` si le titre ou le corps reste vide/invalide après retry.
