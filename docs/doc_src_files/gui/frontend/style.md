# Feuille de styles GUI (`src/gui/frontend/src/style.css`)

Fichier source associé : `src/gui/frontend/src/style.css`

## Description

Feuille de styles complète de l'interface **Gitelligence GUI** reposant sur des variables CSS (`--bg-*`, `--text-*`, `--accent-current`, `--font-mono`).

## Caractéristiques

- Support natif des thèmes **sombre** (`.theme-dark`) et **clair** (`.theme-light`) ainsi que des 5 couleurs d'accentuation dynamiques.
- Mise en page responsive (sidebar + topbar + vues en panneaux, logo `.brand-icon` à coins arrondis découpés via `overflow: hidden`, grille Diff/Conflits, cartes KPI, section `.docker-config-section` pleine largeur en bas de la grille de configuration, console de logs Docker, badges, toasts, indicateurs `.loading-progress-meta`, boutons `.btn-cancel-generation` et `.model-chip`).
