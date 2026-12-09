# Fabrique de dépôts de test E2E (`repo_factory.py`)

Fichier source associé : `test/e2e/repo_factory.py`

## Description

Génère de façon déterministe et isolée dans `tmp_path` des dépôts Git réels couvrant l'ensemble des cas d'usage de Gitelligence sans versionner de sous-dépôts binaires dans Git.

Les sorties de commandes Git (`git merge`) sont lues en UTF-8 explicite (`encoding="utf-8"`), indépendamment de l'encodage de la console Windows (cp1252).

## Scénarios générés

- **`create_text_repo`** : ajout, modification, suppression, renommage, fichier vide et secrets synthétiques (`ghp_...`, JWT, `API_KEY`).
- **`create_large_text_repo`** : patch dépassant `max_chars` (8 000 caractères) et multi-fichiers pour valider la troncature et la fenêtre `OLLAMA_NUM_CTX`.
- **`create_pdf_repo`** : génération de PDF multi-pages valides (`build_pdf_bytes`, modes `add`, `modify`, `rename`) et PDF corrompu (`corrupt`).
- **`create_docx_repo`** : génération de documents `.docx` avec paragraphes et tableaux (`add`, `modify`, `rename`).
- **`create_image_repo`** : génération d'images `.png` valides sans dépendance Pillow (`build_minimal_png`, modes `add`, `modify`, `delete`).
- **`create_zip_repo`** : archive `.zip` binaire opaque.
- **`create_mixed_repo`** : commit combinant code, secret, gros fichier texte, `.pdf`, `.docx`, `.png` et `.zip`.
- **`create_conflict_repo`** : vrais conflits Git après `git merge` (`merge`, `diff3`, `binary`).
- **`create_release_notes_repo`** : historiques avec tags, caractères spéciaux (`release/...`), messages longs et plus de 100 commits.
