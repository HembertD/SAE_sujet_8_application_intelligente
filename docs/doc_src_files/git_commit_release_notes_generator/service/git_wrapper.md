# Wrapper Git

Fichier source associé : src/git_commit_release_notes_generator/service/git_wrapper.py

## Description

Ce module encapsule les interactions avec GitPython pour récupérer les diffs, filtrer les secrets et fournir un contrat de données exploitable par la génération de messages de commit.

## Responsabilités

- ouvrir un dépôt Git à partir d'un chemin local ;
- récupérer le diff indexé (`git diff --cached`) ;
- normaliser les sections de diff en objets `DiffFile` ;
- détecter les fichiers binaires "opaques" (images, archives, ...) et les conserver dans la liste avec `is_binary=True` et un patch vide (affichés `[Binaire]` par le TUI Go, sans jamais exposer d'octets bruts) ;
- convertir les formats de document "riches" supportés (`.docx`, `.pdf`) en diff textuel exploitable, par extraction de contenu plutôt que de les traiter comme des binaires ignorés ;
- exposer les octets bruts des images modifiées (`get_staged_image_changes()`), sans appel réseau, pour une description optionnelle par un modèle de vision (module C, `ollama_client.vision`) ;
- masquer les secrets dans le texte avant transmission à l'IA ;
- détecter l'opération Git en cours (`merge`, `rebase`, `cherry-pick`, `revert`) ;
- exposer les fichiers non fusionnés et leurs sections de conflit ;
- produire un payload unique diff + état Git + conflits pour le LLM.

## Points clés

### `GitWrapper`

La classe centrale s'occupe de la lecture du dépôt et du parsing des diff Git. Elle renvoie une liste de `DiffFile`, chaque objet contenant :

- `path` : chemin du fichier modifié ;
- `status` : type de changement (`A`, `M`, `D`, `R`, ... ) ;
- `added` / `removed` : nombre de lignes modifiées ;
- `is_binary` : indicateur de fichier binaire ;
- `patch` : contenu brut du diff.

### `GitWrapperError`

Exception métier utilisée pour signaler un échec de lecture Git ou un problème d'extraction du diff.

### `CommitInfo`

Représente un commit de l'historique Git, avec son SHA, message, auteur, date et éventuel tag associé (`tag`).

### `get_recent_commits`

Récupère l'historique complet ou récent des commits avec leurs tags associés pour alimenter le sélecteur interactif TUI.

### `get_commits_since`

Récupère les commits sur une plage de dates avec stat (fichiers modifiés).

`since` : date de début (ex: "2024-01-01" ou "7 days ago").
`until` : date de fin optionnelle (ex: "2024-01-07" ou "now").
`limit` : nombre maximum de commits (0 = illimité).

Retourne une liste de `CommitInfo` avec un champ `stat` supplémentaire contenant la sortie de `git log --stat` pour chaque commit.

### Diff textuel des documents riches (`.docx`, `.pdf`)

Pour que l'IA puisse "lire" les changements dans des formats que Git traite nativement comme des binaires opaques, `get_staged_diff()` tente une conversion en diff textuel avant de se rabattre sur une entrée binaire sans contenu :

- `_extract_docx_text(data)` : extraction de texte brut via `python-docx`, paragraphes **et tableaux** (`document.tables`, ignorés par défaut par `document.paragraphs`).
- `_extract_pdf_text(data)` : extraction page par page via `pypdf`. Dépendances optionnelles importées à la demande (coût de chargement non payé si le dépôt n'en contient pas).
- `_DOCUMENT_TEXT_EXTRACTORS` : associe une extension à son extracteur. Seules `.docx` et `.pdf` sont supportées ; les autres binaires (images, archives, ...) restent dans la liste comme `DiffFile(is_binary=True, added=0, removed=0, patch="")`.
- **Point de vigilance (corrigé)** : ces binaires étaient auparavant retirés de la liste. `action_diff` renvoyait alors `files: []` alors qu'un fichier était bien indexé : le TUI Go affichait « aucune modification indexée », proposait un `git add -A` inutile et n'affichait pas le tableau, puis (pour une image) proposait quand même un commit, ou (pour un `.zip`) bloquait l'utilisateur sur une erreur. Les garder avec `is_binary=True` aligne `action_diff` et `action_generate_commit` sur la même liste de fichiers.
- `_read_staged_blob_bytes(file_path)` : lit le contenu indexé (staged) directement depuis l'object database Git (`repo.odb`), sans dépendre du fichier sur disque qui a pu diverger depuis le `git add`.
- `_read_head_blob_bytes(file_path)` : lit la version `HEAD` du fichier, ou `None` s'il est nouveau (pas encore commité).
- `_try_build_document_diff(diff_file, old_path=None)` : orchestre l'extraction des deux côtés (ancien/nouveau, `None` si ajout ou suppression), calcule un diff ligne à ligne (`difflib.unified_diff`) et renvoie un `DiffFile` texte (`is_binary=False`) prêt à suivre le chemin standard (sanitisation, troncature). Renvoie `None` en cas d'extension non supportée ou d'échec d'extraction (document corrompu, dépendance manquante) : l'appelant conserve alors le comportement binaire existant plutôt que de planter. `old_path` sert uniquement à lire la version HEAD depuis un chemin différent de `diff_file.path` (cas du renommage, ci-dessous) — il n'est jamais exposé dans le `DiffFile` renvoyé, qui garde le même contrat qu'avant.
- **Point de vigilance (corrigé)** : un `.pdf` n'a pas forcément d'octet nul dans ses premiers kilo-octets — Git peut donc le classer comme "texte" (`is_binary=False`) et produire un diff ligne à ligne du bytecode PDF brut, qui contient des octets non-UTF8 (surrogates une fois décodés par GitPython). `get_staged_diff()` tente donc l'extraction pour **toute** extension présente dans `_DOCUMENT_TEXT_EXTRACTORS`, que Git l'ait étiqueté binaire ou non — jamais seulement quand `diff_file.is_binary` est vrai. Si l'extraction échoue malgré tout, le fichier est gardé comme binaire avec un patch vide plutôt que de laisser passer ce bytecode brut, pour éviter un crash `UnicodeEncodeError` lors de la sérialisation JSON en aval.
- `_get_staged_rename_sources()` : pour un document renommé (`git mv`), `diff_file.path` porte déjà le nouveau nom — introuvable dans `HEAD`. Cette méthode associe nouveau → ancien chemin via `git diff --cached -M --diff-filter=R --name-status` (détection de renommage explicite, pas activée par défaut par `get_staged_diff()` pour ne pas payer ce calcul sur l'essentiel des diffs). Appelée à la demande, une seule fois par appel à `get_staged_diff()`, uniquement s'il y a au moins un document renommé à traiter. Best-effort : un échec renvoie un dict vide plutôt que de faire planter le diff — le fichier renommé est alors traité comme un ajout complet (comportement antérieur), pas une erreur.

### Images modifiées (`get_staged_image_changes`)

Contrairement aux documents riches ci-dessus, aucune extraction de contenu n'est tentée ici : `get_staged_image_changes()` liste simplement les fichiers image (`.png`, `.jpg`, `.jpeg`, `.gif`, `.bmp`, `.webp`) ajoutés/modifiés/supprimés, avec leurs octets avant/après (réutilise `_read_staged_blob_bytes`/`_read_head_blob_bytes`), sous forme d'`ImageChange(path, status, old_bytes, new_bytes)`. N'effectue aucun appel réseau : c'est à l'appelant (`action_generate_commit`, et uniquement au moment de générer un message de commit) de décider s'il invoque un modèle de vision sur ces octets — `get_staged_diff()` reste donc rapide et sans réseau, inchangé pour les images.

## Contexte de merge et payload LLM

### `get_git_state()`

Retourne un objet `GitState` décrivant le contexte courant :

- `branch` : branche active, ou `HEAD` si le dépôt est détaché ;
- `head` : SHA court du commit courant ;
- `operation` : `none`, `merge`, `rebase`, `cherry-pick` ou `revert`. Un rebase est détecté par les dossiers `rebase-merge/` ou `rebase-apply/` uniquement : Git laisse `REBASE_HEAD` en place après un `rebase --continue` réussi, et ce fichier faisait croire à un rebase toujours en cours ;
- `in_progress` : indique qu'une opération Git est en cours ;
- `has_conflicts` : indique la présence de chemins non fusionnés ;
- `merge_head` / `merge_heads` : SHA court(s) de la ou des branches entrantes ;
- `merge_base` : ancêtre commun avec `MERGE_HEAD`, quand il est calculable ;
- `head_parents` : parents du commit courant ;
- `is_merge_commit` : vrai si le commit courant a plusieurs parents.

### `get_conflict_files()` et `get_conflict_sections()`

`get_conflict_files()` lit les stages Git (`:1:` base, `:2:` ours, `:3:` theirs)
et le fichier de travail :

- le type de conflit est déduit des stages (`both_modified`, `both_added`,
  `deleted_by_us`, `deleted_by_them`, etc.) ;
- les versions complètes `base_content`, `ours_content` et `theirs_content`
  servent de repli quand les marqueurs ne sont pas exploitables ;
- les sections sont extraites des marqueurs `<<<<<<<`, `|||||||`, `=======`,
  `>>>>>>>`, avec les numéros de ligne et un contexte limité ;
- les conflits binaires sont conservés en métadonnées (`is_binary=True`,
  `resolution_supported=False`, `sections=[]`) ;
- les contenus trop volumineux sont tronqués et signalés par `truncated`.

`get_conflict_sections()` aplatit les sections de tous les fichiers en conflit.

### `build_resolved_file_content()` et `apply_conflict_resolution()`

Ces deux méthodes servent à appliquer une résolution, toujours après validation humaine :

- `build_resolved_file_content(file_path, sections, resolved_codes)` reconstruit le fichier complet. Elle remplace chaque section (lignes `start_line`..`end_line`, marqueurs inclus) par son code résolu et garde le reste du fichier intact. Elle n'écrit rien sur disque. Les fins de ligne du fichier sont conservées (CRLF sous Windows), pour que le `git add` ne transforme pas tout le fichier en diff. Pour une section issue de l'index (`source="index"`, fichier sans marqueurs), le code résolu devient le fichier entier. Elle lève `GitWrapperError` si le nombre de résolutions ne correspond pas au nombre de sections, ou si le fichier a changé depuis la détection.
- `apply_conflict_resolution(file_path, resolved_content)` écrit le contenu (en octets, pour que Windows ne convertisse pas les fins de ligne), puis fait `git add` pour marquer le conflit comme résolu. Elle refuse tout chemin qui n'est pas actuellement en conflit, ce qui empêche aussi d'écrire hors du dépôt (`../...`). Elle refuse aussi tout contenu contenant encore une ligne `<<<<<<<` ou `>>>>>>>`. Une ligne `=======` seule est acceptée, car elle peut exister légitimement (soulignement Markdown).

### Terminer ou annuler une opération en cours

- `commit(message)` : en temps normal, inchangé (`repo.index.commit()`, refus si rien n'est indexé). Pendant un **merge, cherry-pick ou revert**, il délègue à `git commit` (`_commit_in_progress_operation`). En effet, `repo.index.commit()` ne crée qu'un commit à un seul parent et laisse `MERGE_HEAD` en place : la branche fusionnée n'apparaissait pas comme mergée, et Git croyait le merge toujours en cours. `git commit` ajoute le second parent, nettoie les fichiers d'état, et accepte un merge sans changement par rapport à `HEAD` (cas « je garde ma version »). Le commit est refusé tant qu'il reste des conflits (`get_unmerged_paths()`), et pendant un **rebase**, qui se termine par `git rebase --continue`.
- `get_merge_message()` : première ligne utile de `MERGE_MSG` (ex : `Merge branch 'feature'`), vide hors merge. C'est le message à proposer pour terminer le merge.
- `resolve_with_side(file_path, side)` : garde entièrement `ours` (branche courante) ou `theirs` (version entrante), avec `git checkout --ours/--theirs` puis `git add`. Si le côté choisi a supprimé le fichier, il fait `git rm`. Renvoie `"kept"` ou `"deleted"`. C'est la seule résolution possible pour un conflit binaire ou de suppression. Refusé hors conflit, et pendant un rebase, où Git inverse `ours` et `theirs`.
- `abort_operation()` : `git merge|rebase|cherry-pick|revert --abort` selon l'opération en cours, et renvoie son nom. Lève `GitWrapperError` s'il n'y a rien à annuler.

### Intégration de branches (merge / rebase), #135

- `list_branches()` : branche courante, branches locales et branches distantes (sans `origin/HEAD`).
- `analyze_integration(target)` : analyse **sans modification**. Pré-vérifications bloquantes : opération déjà en cours, HEAD détaché, modifications non commitées (les fichiers non suivis ne bloquent pas), branche inexistante, branche courante. Écarts : `ahead` (commits propres) et `behind` (commits à intégrer) via `git rev-list --left-right --count HEAD...target`. Recommandation, dans cet ordre : rien à intégrer si `behind == 0` ; merge en avance rapide si `ahead == 0` ; merge si la branche est publiée (upstream ou branche distante du même nom), car un rebase réécrirait un historique partagé ; merge si les 50 derniers commits de la cible contiennent des commits de merge (le projet intègre par merge) ; rebase sinon (branche locale, historique linéaire).
- `integrate_branch(target, strategy)` : refait les pré-vérifications (le backend ne fait pas confiance à l'interface), puis `git merge --no-edit` ou `git rebase`, avec `GIT_EDITOR=true` pour qu'aucun éditeur ne s'ouvre dans un sous-processus sans terminal. En cas de conflit, l'opération reste en cours et `status` vaut `conflicts`.
- `continue_rebase()` : `git rebase --continue` une fois les conflits de l'étape résolus. Renvoie `done`, ou `conflicts` si l'étape suivante est à son tour en conflit.

### `get_merge_payload()` et `get_llm_payload()`

`get_merge_payload()` construit le payload complet. `get_llm_payload()` en est
l'alias public destiné au modèle. Il conserve les clés historiques `summary`
et `files`, et ajoute `repository` et `conflicts` :

```json
{
  "repository": {
    "branch": "main",
    "head": "abc1234",
    "operation": "merge",
    "in_progress": true,
    "has_conflicts": true,
    "merge_head": "def5678",
    "merge_heads": ["def5678"],
    "merge_base": "0123456",
    "head_parents": ["0123456"],
    "is_merge_commit": false
  },
  "summary": {
    "file_count": 0,
    "conflict_count": 1,
    "binary_file_count": 0,
    "binary_conflict_count": 0,
    "truncated": false,
    "truncated_files": []
  },
  "files": [],
  "conflicts": [
    {
      "path": "src/app.py",
      "conflict_type": "both_modified",
      "resolution_supported": true,
      "is_binary": false,
      "reason": "",
      "truncated": false,
      "base_content": "...",
      "ours_content": "...",
      "theirs_content": "...",
      "sections": [
        {
          "file_path": "src/app.py",
          "section_index": 0,
          "start_line": 12,
          "end_line": 20,
          "base": "...",
          "ours": "...",
          "theirs": "...",
          "context_before": "...",
          "context_after": "...",
          "conflict_type": "both_modified",
          "resolution_supported": true,
          "source": "markers"
        }
      ]
    }
  ]
}
```

Le payload est borné par deux paramètres :

- `max_chars` : taille maximale d'un patch ou d'un contenu de conflit ;
- `total_max_chars` : budget global du payload, les conflits étant conservés en
  priorité ;
- `context_lines` : nombre de lignes de contexte autour d'une section.

`get_staged_diff()` exclut volontairement les chemins non fusionnés (`U`) :
les conflits sont exposés séparément pour ne pas être confondus avec un diff
indexé classique.

## Rôle dans le flux

Le wrapper est le point d'entrée entre le dépôt Git et les composants de génération. Il constitue le contrat technique qui alimente le module de génération de commits et de release notes.
