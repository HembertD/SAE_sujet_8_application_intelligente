# Générer un message de commit

Cette fonctionnalité analyse les modifications indexées, demande au modèle de proposer un message conforme à la convention *Conventional Commits*, puis applique le commit si vous le validez.

## Déroulé complet

### 1. Ouvrir l’écran commit

Depuis le menu principal, choisissez **1 — Générer un message de commit**.

L’application récupère l’état Git et le diff indexé, puis affiche la liste des fichiers concernés.

### 2. Indexer les modifications

Si aucune modification n’est indexée, l’application demande :

```text
Voulez-vous indexer automatiquement toutes les modifications (git add -A) ? [O/n]
```

- Répondez `o` ou laissez vide pour indexer tous les changements.
- Répondez `n` pour annuler. Vous pourrez alors utiliser `git add` manuellement et relancer l’application.

> **Pourquoi indexer ?** Gitelligence analyse le diff indexé (`git diff --cached`). Cela garantit que le message proposé correspond exactement à ce qui sera commité.

### 3. Lire le tableau des modifications

Le tableau affiche pour chaque fichier :

- son statut : `A` ajouté, `M` modifié, `D` supprimé ;
- le nombre de lignes ajoutées et supprimées ;
- un badge `[Binaire]` si le contenu ne peut pas être envoyé au modèle ;
- un badge `[Secret Masqué]` si une donnée sensible a été détectée et remplacée.

**Interface terminal (CLI / TUI)**

![Diff indexé (CLI/TUI)](../assets/images/utilisateur/commit-diff.png)

*Capture du tableau des modifications détectées dans le diff indexé (CLI/TUI).*

**Interface graphique (GUI Wails)**

![Diff indexé (GUI Wails)](../assets/images/utilisateur/commit-diff-GUI.png)

*Capture de l’inspection des fichiers modifiés et du diff indexé dans l’onglet Commit IA (GUI Wails).*

Les fichiers binaires et les secrets ne sont pas transmis en clair au modèle.

### 4. Lire la proposition

Le modèle renvoie une proposition structurée :

```text
feat(auth): ajout de l’authentification OAuth2 sécurisée

Intègre la gestion des jetons d’accès et filtre automatiquement les variables d’environnement sensibles.
```

La carte affichée sépare le **type**, le **scope**, le **sujet** et la **description**.

**Interface terminal (CLI / TUI)**

![Proposition de commit (CLI/TUI)](../assets/images/utilisateur/commit-proposition.png)

*Capture d’une proposition de message de commit dans le terminal.*

**Interface graphique (GUI Wails)**

![Proposition de commit (GUI Wails)](../assets/images/utilisateur/commit-proposition-GUI.png)

*Capture d’une proposition de message de commit dans l’onglet Commit IA (GUI Wails).*

### 5. Choisir une action

| Touche | Action |
|---|---|
| `V` | Valider le message et créer le commit. |
| `R` | Donner une consigne au modèle pour régénérer le message. |
| `T` | Imposer un type *Conventional Commit* et régénérer. |
| `M` | Modifier manuellement le type, le scope, le sujet et la description. |
| `A` | Annuler et revenir au menu principal. |

#### Régénérer avec une consigne

Avec `R`, écrivez par exemple :

```text
Sois plus concis
C’est plutôt un fix
type: docs
```

Le message est renvoyé au modèle avec votre consigne.

#### Imposer un type

Avec `T`, choisissez un type dans la liste proposée. Les types pris en charge sont :

| Type | Usage |
|---|---|
| `feat` | Nouvelle fonctionnalité |
| `fix` | Correction de bug |
| `chore` | Maintenance générale |
| `docs` | Documentation |
| `refactor` | Refactorisation sans changement de comportement |
| `perf` | Amélioration des performances |
| `test` | Ajout ou modification de tests |
| `build` | Build ou dépendances |
| `ci` | Configuration de l’intégration continue |

#### Modifier manuellement

Avec `M`, l’application vous demande successivement le type, le scope, le sujet et la description. Laissez une valeur vide pour conserver la proposition du modèle.

### 6. Valider et pousser

Après `V`, le commit est appliqué et son identifiant court est affiché. L’application demande ensuite :

```text
Voulez-vous pousser vos modifications vers le serveur distant (git push) ? [o/N]
```

- `o` lance un `git push`.
- `N` ou `Entrée` termine sans pousser.

## Bonnes pratiques

- Vérifiez toujours le diff avant de valider un commit.
- Ne commitez jamais de fichier `.env` ou de clé d’API.
- Si le message proposé est trop long ou imprécis, utilisez `R` avec une consigne courte.
- Si le modèle est indisponible, utilisez `M` pour saisir le message manuellement.

## Erreurs fréquentes

| Message | Cause probable | Solution |
|---|---|---|
| `Aucune modification indexée` | Le diff est vide. | Répondez `o` à la demande d’indexation ou utilisez `git add`. |
| `Serveur Ollama non joignable` | Réseau ou serveur arrêté. | Utilisez l’option `T` du menu Configuration. |
| `Impossible d’appliquer le commit` | Git refusera par exemple un message vide ou un dépôt en conflit. | Corrigez le message ou résolvez le conflit, puis relancez. |

Pour plus de détails, consultez la page [Dépannage](depannage.md).
