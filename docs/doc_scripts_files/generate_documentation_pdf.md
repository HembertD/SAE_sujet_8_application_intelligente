# Script de génération du PDF de documentation utilisateur

Fichier source associé : `scripts/generate_documentation_pdf.py`

## Description

Ce script assemble les pages de la section **Documentation utilisateur** de `mkdocs.yml` en un document unique, puis le convertit en PDF via `pandoc` et `xelatex`.

La documentation miroir technique n’est plus incluse dans le PDF : elle reste consultable sur le site MkDocs, mais le livrable PDF est désormais un guide utilisateur autonome.

## Flux de travail

1. `collect_pages()` parcourt récursivement une entrée de navigation (dictionnaires et listes) et collecte les couples `(titre, chemin relatif)` sans doublon.
2. `collect_user_pages()` repère dans `mkdocs.yml` la section clé `Documentation utilisateur` et n’appelle `collect_pages()` que sur cette section. Une erreur explicite est levée si la section est absente ou vide.
3. `build_markdown()` lit chaque page, résout les images locales par rapport au fichier Markdown source, retire les légendes italiques (Pandoc génère déjà `Figure N: ...`), écrit la page de couverture (titre, date, version) dans le Markdown généré, insère `\tableofcontents`, puis enregistre le tout dans `.tmp-doc/documentation.md`.
4. `main()` vérifie la présence de `pandoc` et `xelatex` (message d’installation `apt-get` sinon), puis lance `pandoc` avec les options `--from=markdown+raw_tex --standalone --number-sections --pdf-engine=xelatex`, des marges de 0,6 pouce, des liens internes en noir et les polices `Lato` / `DejaVu Sans Mono`, vers `documentation.pdf` à la racine. Le fichier `assets/pdf/style.tex` est injecté via `--include-in-header` : il définit la palette Gitelligence, les titres, la table des matières, les en-têtes/pieds de page et le style des légendes.

## Points clés

- Seules les pages de la section `Documentation utilisateur` sont concaténées.
- Les chemins d’images relatifs sont réécrits en chemins absolus afin que Pandoc les retrouve depuis le Markdown généré.
- Toute page référencée mais introuvable lève `FileNotFoundError` avec le chemin fautif.
- Les liens Markdown relatifs vers une autre page `.md` sont convertis en ancres internes `#titre-de-page`, afin d’être cliquables dans le PDF.
- Les images sont limitées à 88 % de la largeur et 75 % de la hauteur imprimable, avec conservation du ratio, pour laisser la place à la légende sans empiéter sur le pied de page.
- Les légendes italiques du site MkDocs sont retirées du PDF : seul le `Figure N: ...` de Pandoc est affiché.
- La couverture est écrite directement dans le Markdown généré par `build_markdown()` avec le nom Gitelligence, la mention « Documentation utilisateur », la date et la version du dépôt. Elle n’est pas numérotée.
- Le style `assets/pdf/style.tex` applique une palette bleu/cyan issue de l’interface, des titres colorés avec filet cyan, des en-têtes/pieds de page, des légendes de figures et une police de secours Unicode (`Symbola` via `newunicodechar`) pour afficher les emojis sans avertissement `Missing character`.
- La table des matières garde la même encre noire que le corps ; son interlignage est ajusté pour répartir les entrées sur deux pages équilibrées.
- Les largeurs de colonne sont configurées pour que les numéros à deux chiffres (`11.10`, etc.) ne collent pas au titre.
- Le script ne dépend que de `pathlib`, `shutil`, `subprocess`, `datetime`, `re`, `yaml` et des outils système Pandoc/XeLaTeX.

## Commentaires de fonction (dupliqués du code source)

- `collect_pages()` : Collecte récursivement les couples (titre, chemin) sans doublon.
- `collect_user_pages()` : Renvoie uniquement les pages de la section Documentation utilisateur.
- `git_version()` : Renvoie une version lisible du dépôt pour la page de couverture.
- `pandoc_slug()` : Reproduit l'identifiant automatique de Pandoc pour un titre H1.
- `first_heading()` : Renvoie le premier titre H1 d'un fichier Markdown.
- `rewrite_markdown_links()` : Convertit les liens `.md` relatifs en ancres internes du PDF.
- `rewrite_image_paths()` : Rend les images locales accessibles depuis le Markdown concaténé.
- `build_markdown()` : Assemble les pages utilisateur en document unique.
- `main()` : Vérifie les outils et génère le PDF de documentation utilisateur.
