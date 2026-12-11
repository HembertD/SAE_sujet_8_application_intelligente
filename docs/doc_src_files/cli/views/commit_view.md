# Vue Génération de Commit

Fichier source associé : src/cli/views/commit_view.go

## Description

Ce module orchestre le workflow interactif de génération, de validation et d'application des messages de commit. Il structure le dialogue entre l'utilisateur et l'IA à travers une boucle de décision complète.

## Workflow en 4 étapes

0. **Garde-fou conflits** : si `RepoStatus.ConflictCount > 0` (merge, rebase, cherry-pick ou revert avec des fichiers non résolus), le flux s'arrête avant toute action avec la carte « Conflits Non Résolus », qui renvoie vers l'option `[3]`. Sans ce garde-fou, l'indexation automatique proposée à l'étape 1 (`git add -A`) aurait indexé les fichiers avec leurs marqueurs `<<<<<<<` (le backend la refuse aussi, cf. `stage-all`).
1. **Analyse du diff** : demande au backend Python la liste des fichiers modifiés et les affiche. Si aucun fichier n'est indexé, propose une indexation automatique (`git add -A`) via Python.
2. **Génération par le LLM** : déclenche l'afficheur temps réel `ui.LiveProgress` (`GenerateCommitWithProgress`) montrant le chronomètre, les tokens consommés et le débit en direct pendant que Python interroge Ollama.
3. **Restitution structurée** : affiche la carte du message proposé au format Conventional Commits ainsi que la carte de bilan `PrintGenerationMetricsCard` (durée et consommation exacte de tokens).
4. **Boucle de décision utilisateur** :
   - `[V]` **Valider** : applique le commit via Git et propose d'enchaîner sur un `git push` (option masquée et bloquée si le message est en erreur, jusqu'à modification manuelle [M], régénération [R] ou imposition d'un type [T]) ;
   - `[R]` **Régénérer avec consigne** : demande à l'utilisateur un texte de feedback libre (avec astuce pour imposer un type ex: "type: fix", "c'est un feat") et relance l'inférence LLM avec ce contexte ;
   - `[T]` **Imposer un type Conventional Commit** : affiche la liste numérotée des 9 types standards supportés (`feat`, `fix`, `chore`, `docs`, `refactor`, `perf`, `test`, `build`, `ci`) et permet d'en imposer un à l'IA avec consigne optionnelle (raccordement carte #58 / #42) ;
   - `[M]` **Modifier manuellement** : permet d'ajuster le type, le scope, le sujet ou le corps directement dans le terminal avant validation ;
   - `[A]` **Annuler** : abandonne l'opération sans impacter le dépôt Git.

## Points clés

- **Respect absolu du rôle front-end** : aucune commande Git directe n'est exécutée depuis ce fichier ; toutes les requêtes (`stage`, `commit`, `push`, `llm`) sont transmises au `BackendClient` ;
- **Contrôle utilisateur total** : l'utilisateur reste maître absolu de la validation finale du commit ;
- **Refus du backend traités comme des erreurs** : `StageAll`, `ApplyCommit` et `Push` peuvent renvoyer `Success=false` sans erreur Go (contrat de `PythonClient`). Le flux affiche alors la carte d'erreur avec le message du backend (`actionError`), au lieu d'annoncer « Commit créé avec succès » avec un SHA vide comme auparavant ;
- **Sélecteur d'actions partagé** : la boucle de décision utilise `SelectMenuItem` avec les groupes `Validation`, `Régénération IA`, `Édition` et `Navigation`. Les flèches déplacent la sélection, Entrée valide, et les prompts `V/R/T/M/A` ou `R/T/M/A` restent inchangés ; les gardes-fous sur les options masquées sont conservés ;
- **Architecture Event Loop (Clean Code)** : découplage strict entre la génération initiale et la boucle d'interaction utilisateur, avec appel direct du LLM dans les choix `[R]` et `[T]`, et édition manuelle dédiée (`promptManualEdit`) ;
- **Raccordement du type imposé (carte #58 / #42)** : interfaçage avec `_extract_forced_type()` du backend via `BuildForcedTypeFeedback()` et `ResolveForcedType()`, garantissant l'alignement strict du type retenu.

## Rôle dans l’architecture

Vue maîtresse du sujet 8, réalisant l'automatisation de la rédaction des messages de commit assistée par intelligence artificielle.

## Détails déplacés du code source

Anciens commentaires internes de `ShowCommitFlow` (supprimés du `.go`, conservés ici) : le flux est séquencé en 5 étapes numérotées dans le code — (1) récupération du diff via le backend Python, (2) gestion du cas « aucun fichier staged » avec proposition d'indexation automatique puis re-téléchargement du diff actualisé, (3) affichage du tableau des fichiers modifiés, (4) boucle de génération et de raffinement avec le LLM, (5) menu de décision utilisateur (`V`/`R`/`M`/`A`), avec proposition de `push` après un commit validé.

## Commentaires de fonction (dupliqués du code source)

- `ShowCommitFlow()` : Orchestre le flux interactif de génération et validation du commit.
- `formatCommit()` : Formate un message de commit conventionnel à partir de ses parties.
- `waitForEnter()` : Attend l'appui sur Entrée avant de continuer.
- `ResolveForcedType()` : Valide et normalise le choix de type saisi par numéro (1-9) ou par nom.
- `BuildForcedTypeFeedback()` : Construit la consigne de feedback respectant le motif attendu par le LLM (carte #58 / #42).
- `promptForcedType()` : Guide l'utilisateur pour sélectionner explicitement un type Conventional Commits à imposer à l'IA.

