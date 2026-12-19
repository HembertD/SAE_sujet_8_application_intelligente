# Structure HTML de l'interface graphique (`src/gui/frontend/index.html`)

Fichier source associé : `src/gui/frontend/index.html`

## Description

Document HTML principal de l'application **Gitelligence GUI** structuré en deux zones :

- **Barre latérale gauche** : identité (logo unifié `/appicon.png`), carte du dépôt actif (nom + branche), navigation sur 7 onglets avec badges dynamiques (diffs et conflits), et carte d'état du backend Python. **Configuration** reste le dernier onglet.
- **Zone principale** : barre supérieure (fil d'Ariane, sélecteur de dépôt cible avec bouton natif *Parcourir*, rafraîchissement global, 5 accents de couleur, bascule thème sombre/clair), bannière d'alerte Python et 7 vues d'onglets :
  1. `#view-dashboard` : KPIs du dépôt, actions rapides, historique des commits récents, métriques système.
  2. `#view-commit` (*Diffs & Commits*) : vue unifiée regroupant en haut la liste des fichiers modifiés et la visionneuse de patch colorisée (badges secrets masqués / binaire, `Stage All`, copie de patch), et juste en dessous la génération de commit IA avec progression temps réel (`#commit-progress-meta`), éditeur, raffinement par feedback, imposition de type Conventional Commits, validation et proposition de push.
  3. `#view-release-notes` : sélection de plage de commits (presets + recherche), génération avec progression temps réel (`#rn-progress-meta`), aperçu rendu / Markdown brut, copie et export sur disque.
  4. `#view-merge` (*Merge / Rebase*) : sélection de la branche à intégrer dans la branche courante, analyse préalable (en avance / en retard, fast-forward possible, branche publiée, bloqueurs), choix de stratégie (`merge`, `merge-no-ff`, `rebase`) avec badge de recommandation et avertissement si la branche courante est déjà publiée, confirmation explicite et redirection vers Conflits Git ou annulation en cas d'opération en cours.
  5. `#view-pr` (*Pull Request*) : flux aligné sur le CLI dans une mise en page `.merge-view-container` / `.panel` / `.merge-step-card` : sélection cliquable de la branche cible (`#pr-branches-list`, badge `défaut`) lançant immédiatement la génération IA avec indicateur de chargement (`#pr-loading`, `#pr-progress-meta`), puis écran de relecture et publication (`#pr-review-card` : titre, description Markdown, régénération optionnelle avec instructions, mode Draft, création via `gh` et bannière de statut avec lien vers la PR). Alertes dédiées si `gh` est indisponible/non authentifié ou si la branche n'est pas poussée.
  6. `#view-sprint-report` (*Compte rendu de sprint*) : saisie du numéro de sprint et de la plage de dates (`#sr-number-input`, `#sr-since-input`, `#sr-until-input`), génération avec progression temps réel (`#sr-progress-meta`), annulation, bandeau d'erreur, sous-onglets *Rendu Formaté* (`#sr-subtab-preview`) et *Markdown Brut* (`#sr-subtab-raw`), copie et enregistrement dans `sprint/sprint-XX.md`.
  6. `#view-conflicts` : liste des fichiers en conflit, bouton d'annulation d'opération (`#conflicts-abort-btn`), conservation *Ours* / *Theirs* (`#conflicts-take-ours-btn`, `#conflicts-take-theirs-btn`), proposition IA avec progression temps réel (`#conflicts-progress-meta`), éditeur complet et application (`git add`).
  7. `#view-config` : paramètres Ollama (liste déroulante `#cfg-model` alimentée dynamiquement depuis le serveur Ollama avec bouton `🔄` et option de saisie manuelle `#cfg-model-custom`, ping et chips cliquables), diagnostic et sélection de l'interpréteur Python, contrôle du conteneur Docker Ollama + console de logs, notifications et options `--dev`.
