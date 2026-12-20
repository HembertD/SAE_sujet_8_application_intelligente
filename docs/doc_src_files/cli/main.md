# Point d'Entrée Principal CLI

Fichier source associé : `src/cli/main.go`

## Description

Ce fichier constitue le point d'entrée exécutable de l'interface en ligne de commande. Il intercepte immédiatement les demandes d'aide (`--help`, `-h`) et de version (`--version`, `-v`), consomme les drapeaux CLI définis dans `flags/flags.go`, instancie le client de pontage vers Python et pilote la boucle interactive du menu TUI principal.

## Responsabilités

- **Interception prioritaire d'aide et de version** : détecte `-h`, `--help`, `help` ou `-v`, `--version` pour afficher la documentation appropriée et quitter immédiatement avec le code de succès `0`, sans charger Python ni la TUI ;
- **Analyse des drapeaux de la ligne de commande** :
  - `--repo <chemin>` : dépôt Git cible à analyser (défaut : `.`) ;
  - `--app-dir <chemin>` : racine de l'application Gitelligence contenant le `.env` (auto-détecté) ;
  - `--dev` : active le mode développeur (débloque les options de mock pour développer l'application) ;
  - `--mockInterface` : mock de l’interface pour les tests et démonstrations (requiert `--dev`) ;
  - `--mockIA` : mock du LLM avec réponses fictives (requiert `--dev`) ;
  - `--docker-llm` : utilise le serveur Ollama local via Docker (usage normal, sans `--dev`) ;
  - `--python-bin <chemin>` : interpréteur Python explicite (usage normal, sans `--dev`) ;
  - `--model <valeur>` : modèle Ollama pour la session, prioritaire sur `OLLAMA_MODEL` du `.env` sans le modifier (usage normal, sans `--dev`) ;
  - `-h, --help` : affiche l'aide détaillée ;
  - `-v, --version` : affiche la version du programme ;
- **Contrôle du périmètre `--dev`** : vérifie que `--mockInterface` et `--mockIA` s'accompagnent bien de `--dev` sous peine d'interruption immédiate. `--repo`, `--app-dir`, `--docker-llm`, `--python-bin` et `--model` restent accessibles en usage normal ;
- **Vérification automatique et approfondie de l'environnement Python** : s'assure qu'un environnement valide est configuré (`bridge.VerifyPythonEnvironment`) avant toute initialisation du backend, sauf en mode mock-interface ;
- **Vérification du modèle IA au démarrage (issue #111)** : détermine l'origine du modèle (`--model`, puis `OLLAMA_MODEL` du `.env`, sinon aucun modèle choisi), enregistre un éventuel `--model` comme modèle de session (`bridge.SetSessionModel`), puis appelle une seule fois `views.CheckModelAtStartup`. Si l'utilisateur répond `0` au choix du modèle, l'application s'arrête proprement avant le menu principal ;
- **Interception des signaux OS** : capture `SIGINT` / `SIGTERM` (`Ctrl+C`) pour restaurer la visibilité du curseur et réinitialiser les attributs du terminal ;
- **Pilote de la boucle interactive** : utilise Bubble Tea en mode TTY; en mode classique, initialise le `BackendClient` et dirige vers les vues commit, release notes, conflits, intégration, création de PR, review PR et configuration.

## Arguments de la ligne de commande

| Option | Valeur par défaut | Description |
|---|---|---|
| `-h, --help` | `-` | Affiche l'aide détaillée et quitte avec le code 0 |
| `-v, --version` | `-` | Affiche la version de Gitelligence et quitte avec le code 0 |
| `--repo <chemin>` | `.` | Chemin vers le dépôt Git cible à analyser |
| `--app-dir <chemin>` | Auto-détecté | Racine de l'application Gitelligence contenant le `.env` |
| `--dev` | `false` | Active le mode développeur (débloque uniquement les options de mock `--mockIA` et `--mockInterface`) |
| `--mockInterface` | `false` | Mock de l’interface pour les tests et démonstrations (requiert `--dev`) |
| `--mockIA` | `false` | Mock du LLM avec réponses fictives (requiert `--dev`) |
| `--docker-llm` | `false` | Utilise le serveur Ollama local via Docker (usage normal, sans `--dev`) |
| `--python-bin <chemin>` | Auto-détecté | Interpréteur Python explicite (usage normal, sans `--dev`) |
| `--model <valeur>` | `OLLAMA_MODEL` du `.env` | Modèle Ollama pour la session, vérifié au démarrage ; le `.env` n'est pas modifié |

## Points clés

- **Code de sortie 0 garanti sur l'aide et la version** : conformité stricte avec les standards Unix ;
- **Restauration propre du terminal** : gestion des signaux pour réactiver le curseur ANSI en toute circonstance.

## Rôle dans l'architecture

`main.go` est le chef d'orchestre du front-end. Il lie la couche de présentation (vues et utilitaires ANSI) au client de pontage backend sans intégrer la moindre règle métier.

## Détails déplacés du code source

Précisions issues des commentaires retirés de `main.go` et non redondantes avec les sections ci-dessus :

- En cas d'erreur de `GetRepoStatus`, le statut est dégradé à `nil` (`status = nil`) et le menu principal est quand même affiché via `views.ShowMainMenu`.
- Toute option non reconnue dans le `switch` (`default`) provoque un retour direct au menu, sans message d'erreur ni sortie.
- Le choix `C` (saisie convertie en majuscule par `ReadChoice`) ouvre l'écran de résolution des conflits (`views.ShowConflictFlow`).
- Le contrôle de l'environnement Python (`VerifyPythonEnvironment`) vérifie à la fois la résolution de l'interpréteur, la présence de toutes les dépendances indispensables (`GitPython`, `PyYAML`) et le chargement du backend applicatif. Il arrête immédiatement l'application avec `ui.PrintErrorCard` et des conseils de remédiation clairs en cas de manquement. Il est volontairement sauté si le mode mock-interface est actif (flag `--mockInterface` ou `.env`), puisqu'aucun sous-processus Python n'est alors jamais lancé.

## Commentaires de fonction (dupliqués du code source)

- `main()` : Point d'entrée initialisant l'interface et pilotant le menu principal.
