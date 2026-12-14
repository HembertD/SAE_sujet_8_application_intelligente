# Structure HTML de l'interface graphique (`src/gui/frontend/index.html`)

Fichier source associé : `src/gui/frontend/index.html`

## Description

Document HTML principal de l'application **Gitelligence GUI** structuré en deux zones :

- **Barre latérale gauche** : identité (logo unifié `/appicon.png`), carte du dépôt actif (nom + branche), navigation sur 5 onglets avec badges dynamiques (diffs et conflits), et carte d'état du backend Python.
- **Zone principale** : barre supérieure (fil d'Ariane, sélecteur de dépôt cible avec bouton natif *Parcourir*, rafraîchissement global, 5 accents de couleur, bascule thème sombre/clair), bannière d'alerte Python et 5 vues d'onglets :
  1. `#view-dashboard` : KPIs du dépôt, actions rapides, historique des commits récents, métriques système.
  2. `#view-commit` (*Diffs & Commits*) : vue unifiée regroupant en haut la liste des fichiers modifiés et la visionneuse de patch colorisée (badges secrets masqués / binaire, `Stage All`, copie de patch), et juste en dessous la génération de commit IA avec progression temps réel (`#commit-progress-meta`), éditeur, raffinement par feedback, imposition de type Conventional Commits, validation et proposition de push.
  3. `#view-release-notes` : sélection de plage de commits (presets + recherche), génération avec progression temps réel (`#rn-progress-meta`), aperçu rendu / Markdown brut, copie et export sur disque.
  4. `#view-conflicts` : liste des fichiers en conflit, bouton d'annulation d'opération (`#conflicts-abort-btn`), conservation *Ours* / *Theirs* (`#conflicts-take-ours-btn`, `#conflicts-take-theirs-btn`), proposition IA avec progression temps réel (`#conflicts-progress-meta`), éditeur complet et application (`git add`).
  5. `#view-config` : paramètres Ollama (liste déroulante `#cfg-model` alimentée dynamiquement depuis le serveur Ollama avec bouton `🔄` et option de saisie manuelle `#cfg-model-custom`, ping et chips cliquables), diagnostic et sélection de l'interpréteur Python, contrôle du conteneur Docker Ollama + console de logs, notifications et options `--dev`.
