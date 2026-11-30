# Script de génération du PDF de documentation utilisateur

Fichier source associé : `scripts/generate_documentation_pdf.py`

## Description

Ce script assemble les pages de la section **Documentation utilisateur** de `mkdocs.yml` en un document unique, puis le convertit en PDF via `pandoc` et `xelatex`.

La documentation miroir technique n’est plus incluse dans le PDF : elle reste consultable sur le site MkDocs, mais le livrable PDF est désormais un guide utilisateur autonome.

## Flux de travail

1. `collect_pages()` parcourt récursivement une entrée de navigation (dictionnaires et listes) et collecte les couples `(titre, chemin relatif)` sans doublon.
2. `collect_user_pages()` repère dans `mkdocs.yml` la section clé `Documentation utilisateur` et n’appelle `collect_pages()` que sur cette section. Une erreur explicite est levée si la section est absente ou vide.
3. `build_markdown()` lit chaque page, résout les images locales par rapport au fichier Markdown source, ajoute une couverture avec la date du jour et la version Git du dépôt, puis écrit le résultat dans `.tmp-doc/documentation.md`.
4. `main()` vérifie la présence de `pandoc` et `xelatex` (message d’installation `apt-get` sinon), puis lance `pandoc` avec les options `--from=markdown+raw_tex --standalone --toc --number-sections --pdf-engine=xelatex`, des marges de 1 pouce, des liens colorés en bleu et les polices `DejaVu Sans` / `DejaVu Sans Mono`, vers `documentation.pdf` à la racine.

## Points clés

- Seules les pages de la section `Documentation utilisateur` sont concaténées.
- Les chemins d’images relatifs sont réécrits en chemins absolus afin que Pandoc les retrouve depuis le Markdown généré.
- Toute page référencée mais introuvable lève `FileNotFoundError` avec le chemin fautif.
- La couverture indique la date de génération et le résultat de `git describe` (ou le commit court, ou `inconnue`).
- Le script ne dépend que de `pathlib`, `shutil`, `subprocess`, `datetime`, `re`, `yaml` et des outils système Pandoc/XeLaTeX.

## Commentaires de fonction (dupliqués du code source)

- `collect_pages()` : Collecte récursivement les couples (titre, chemin) sans doublon.
- `collect_user_pages()` : Renvoie uniquement les pages de la section Documentation utilisateur.
- `git_version()` : Renvoie une version lisible du dépôt pour la page de couverture.
- `rewrite_image_paths()` : Rend les images locales accessibles depuis le Markdown concaténé.
- `build_markdown()` : Assemble les pages utilisateur en document unique.
- `main()` : Vérifie les outils et génère le PDF de documentation utilisateur.
