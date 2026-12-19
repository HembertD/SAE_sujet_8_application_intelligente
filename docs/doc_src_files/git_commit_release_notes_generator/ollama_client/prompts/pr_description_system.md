# `src/git_commit_release_notes_generator/ollama_client/prompts/pr_description_system.txt`

## Rôle
Prompt système en français guidant le LLM pour rédiger le titre et la description Markdown d'une Pull Request en respectant strictement le schéma JSON attendu (`title` de 72 caractères max et `body` structuré avec les sections `Contexte`, `Changements clés`, `Tests et validation`, `Références`).
