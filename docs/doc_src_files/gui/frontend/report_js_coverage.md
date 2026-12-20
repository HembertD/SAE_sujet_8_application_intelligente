# Rapport de couverture JavaScript (`src/gui/frontend/scripts/report_js_coverage.mjs`)

Fichier source associé : `src/gui/frontend/scripts/report_js_coverage.mjs`

## Description

Script Node.js ESM convertissant les traces de couverture V8 brutes collectées par Chromium (via le protocole CDP de Playwright dans `JSCOV_DIR`) en rapport Istanbul standard mappé sur les fichiers sources d'origine (`src/gui/frontend/src/*.js`) grâce aux sourcemaps Vite (`sourcemap: true`).

## Fonctionnement

1. Lit tous les fichiers `v8-*.json` dans le répertoire passé en argument (`JSCOV_DIR`).
2. Associe chaque script `/assets/index-*.js` à son fichier compilé dans `dist/assets/` et à sa sourcemap `.js.map`.
3. Convertit les plages d'exécution V8 via `v8-to-istanbul` puis fusionne les résultats dans une `CoverageMap` (`istanbul-lib-coverage`), en ne retenant que les fichiers sous `src/gui/frontend/src/`.
4. Affiche le tableau complet (`% Stmts | % Branch | % Funcs | % Lines | Uncovered Line #s`) et le résumé via `istanbul-reports`.

## Utilisation

`make coverage` génère le rapport lorsque les tests Playwright ont produit des traces V8 ; sans traces, cette étape est explicitement ignorée pour laisser les couvertures Python/Go disponibles. La cible dédiée `make coverage-js` reste stricte et nécessite Playwright, Chromium et des traces V8.
