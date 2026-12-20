# Dépannage

Cette page regroupe les erreurs les plus fréquentes et leur solution. Si une erreur persiste, l’écran concerné affiche souvent une carte rouge avec des suggestions adaptées.

## L’application ne démarre pas

### Environnement Python invalide

```text
Environnement Python invalide.
Pour initialiser l’environnement : python scripts/setup_python_env.py
```

Solutions :

1. Créez l’environnement dédié :

   ```bash
   python3 scripts/setup_python_env.py
   ```

2. Ou définissez un interpréteur existant dans le `.env` :

   ```dotenv
   PYTHON_BIN=/chemin/vers/votre/python
   ```

3. Vérifiez que cet interpréteur contient bien les dépendances du projet.

Le refus de démarrage est volontaire : il évite une erreur de module Python plus tard, au moment de la génération.

### Binaire absent ou non exécutable

```bash
cd src/cli
go build -o git-generator .
./git-generator
```

Sous Windows, utilisez `go build -o git-generator.exe .`.

## Aucun dépôt Git détecté

La bannière affiche :

```text
⚠️ Aucun dépôt Git détecté dans le répertoire courant
```

Vérifiez :

- que le dossier cible contient un dossier `.git` ;
- que le chemin passé à `--repo` est correct ;

```bash
./git-generator --repo /chemin/vers/mon-projet
```

## Ollama est injoignable

Dans le menu **4 — Configuration**, appuyez sur `T`. En cas d’échec :

1. vérifiez l’URL `OLLAMA_BASE_URL` dans le `.env` ;
2. vérifiez que le serveur est démarré et accessible depuis votre machine ;
3. si vous utilisez Docker, vérifiez l’état du conteneur avec la touche `D` ou `docker compose ps` ;
4. augmentez `OLLAMA_TIMEOUT_S` si le serveur est lent à répondre.

Le modèle configuré doit exister sur le serveur. Utilisez le test `T` pour voir la liste des modèles installés.

## Aucune modification détectée

Si l’écran commit indique qu’aucun fichier n’est indexé :

- répondez `o` à la proposition d’indexation automatique ;
- ou indexez manuellement :

```bash
git add -A
```

Rappelez-vous que Gitelligence analyse le diff indexé, pas les modifications non indexées.

## Échec de génération du commit

| Cause | Solution |
|---|---|
| Serveur Ollama indisponible | Utilisez le test `T` du menu Configuration. |
| Modèle absent | Corrigez `OLLAMA_MODEL`. |
| Diff vide | Indexez des modifications avec `git add`. |
| Message refusé par Git | Vérifiez que le message n’est pas vide et que le dépôt n’est pas en conflit. |
| Réponse du modèle invalide | Réessayez avec `R` ou saisissez le message avec `M`. |

Vous pouvez toujours utiliser `M` pour écrire le message manuellement et continuer sans le modèle.

## Échec de génération des release notes

- Assurez-vous que le dépôt contient au moins un commit.
- Vérifiez que l’intervalle sélectionné est valide : le point de départ doit précéder le point d’arrivée.
- Vérifiez la connexion Ollama avec la touche `T`.
- Si le changelog est vide, choisissez un intervalle plus large.

## Problèmes avec Docker

```bash
# État du conteneur
docker compose ps

# Logs du serveur Ollama
docker compose logs -f ollama

# Redémarrage propre
docker compose down
docker compose up -d --build
```

Si le conteneur s’arrête immédiatement, vérifiez que le nom du modèle existe et que la machine dispose de suffisamment de mémoire.

## Caractères ou couleurs mal affichés

L’interface utilise des couleurs ANSI et des caractères Unicode.

- Utilisez un terminal compatible UTF-8.
- Sous Windows, préférez Windows Terminal.
- Si les bordures sont remplacées par des caractères bizarres, changez la police du terminal.

## Données sensibles

Gitelligence masque les secrets détectés dans le diff avant de les envoyer au modèle. Cela ne remplace pas les bonnes pratiques :

- ne commitez jamais de fichier `.env` ;
- retirez les clés d’API des fichiers source ;
- vérifiez le diff après la génération.

## Obtenir plus d’informations

Le backend écrit ses diagnostics sur la sortie d’erreur (`stderr`) et l’interface affiche les suggestions directement dans la carte d’erreur. Ces éléments sont destinés aux utilisateurs avancés et aux développeurs.

Pour le détail technique des modules, consultez la seconde partie du site, **Documentation technique**.
