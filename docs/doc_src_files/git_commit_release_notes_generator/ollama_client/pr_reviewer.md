# `src/git_commit_release_notes_generator/ollama_client/pr_reviewer.py`

## Rôle
Client LLM spécialisé dans la génération de rapports de review de branche ou de Pull Request au format JSON contraint.

## Fonctions principales
- `generate_pr_review(...)` : construit le prompt à partir des commits, du diff et des résultats éventuels de vérifications, appelle `llm.call_chat_json()` avec un schéma JSON strict (`summary`, `positives`, `blocking_issues`, `suggestions`, `verdict`, `markdown`), valide la réponse avec un retry unique, et lève `PRReviewError` en cas de double échec.
- `format_review_markdown(...)` : met en forme une review structurée en Markdown lisible.
