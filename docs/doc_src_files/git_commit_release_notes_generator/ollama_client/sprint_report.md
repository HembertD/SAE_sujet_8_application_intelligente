# Génération de Compte-Rendu de Sprint (`sprint_report.py`)

Fichier source associé : `src/git_commit_release_notes_generator/ollama_client/sprint_report.py`

## Description

Ce module génère un compte-rendu de sprint structuré en Markdown à partir d'une liste de commits Git sur une plage de dates donnée. Il s'inscrit dans la même architecture que `generate_commit_message()` et `generate_release_notes()` : appel LLM avec schéma JSON contraint, retry unique sur réponse invalide.

## Responsabilités

- Construire le prompt utilisateur à partir des commits (SHA, message, auteur, date, stat --stat).
- Appeler le LLM via `llm.call_chat_json()` avec un schéma JSON strict (`{"markdown": string}`).
- Valider la réponse (markdown non vide).
- Gérer un retry unique si la réponse est invalide (malformée ou vide).
- Lever `SprintReportError` après échec du retry.

## Points clés

- **Robustesse** : Même logique de retry/validation que `generate_commit_message()` et `generate_release_notes()`.
- **Isolation** : Ne lit/écrit aucun fichier, ne fait pas d'appel Git direct. Reçoit les commits déjà extraits par `GitWrapper.get_commits_since()`.
- **Prompt système** : Défini dans `prompts/sprint_report_system.txt` (synthèse Scrum Master, structure Markdown imposée, métriques calculées).
- **Schéma JSON** : Contraint la sortie à `{"markdown": string}`.

## Commentaires de fonction (dupliqués du code source)

- `generate_sprint_report(commits, sprint_number, since, until)` : Point d'entrée principal. Génère le Markdown du sprint report. Lève `ValueError` si `commits` est vide, `SprintReportError` si le LLM échoue après retry.
- `_build_commits_prompt(commits, sprint_number, since, until)` : Construit le prompt utilisateur listant les commits avec leur stat.
- `_validate(raw)` : Valide le JSON brut retourné par le LLM. Retourne `None` si OK, message d'erreur sinon.

## Structure du Markdown généré

Le prompt système impose la structure suivante :

```markdown
# Sprint #{numero} : {titre_synthese}

**Période** : {since} → {until}

## 🎯 Objectifs du Sprint
- Synthèse factuelle des 2-3 thèmes majeurs identifiés dans les commits

## 📋 User Stories réalisées
| ID | User Story | Commits | Auteur(s) |
|----|------------|---------|-----------|
| US-1 | Description factuelle basée sur les commits | `sha1`, `sha2` | Auteur |

## 📦 Livrables / DoR & DoD
| Livrable | Description | DoR | DoD |
|----------|-------------|-----|-----|
| Nom du livrable | Ce qui a été produit | Prêt ? (Oui/Non) | Fini ? (Oui/Non) |

## 📊 Métriques du Sprint
- **Commits** : {nombre_total}
- **Auteurs** : {liste_auteurs_uniques}
- **Fichiers modifiés** : {nombre_total_fichiers}
- **Lignes ajoutées** : {total_+}
- **Lignes supprimées** : {total_-}
```

## Exceptions

- `SprintReportError` (dans `ollama_client/exceptions.py`) : Levée quand la génération échoue après retry. Hérite de `RuntimeError`.

## Tests

- `test/test_sprint_report.py` : Tests unitaires (prompt building, validation, erreurs).
- `test/cli/sprint_report_test.go` : Tests d'intégration Go (mock, BridgeClient, progression).