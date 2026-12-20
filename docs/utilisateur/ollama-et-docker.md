# Ollama et Docker

Gitelligence peut utiliser deux types de serveur Ollama :

- un **serveur distant**, par exemple celui mis à disposition par l’IUT ;
- un **serveur local** lancé avec Docker Compose.

Le choix est piloté par la variable `USE_DOCKER_LLM` du `.env`, ou par le drapeau `--docker-llm` au lancement.

## Serveur distant

Par défaut, le `.env.exemple` définit :

```dotenv
OLLAMA_BASE_URL=http://10.22.28.190:11434
OLLAMA_MODEL=gemma4:26b
USE_DOCKER_LLM=false
```

Aucune installation locale d’Ollama n’est nécessaire dans ce cas : l’application envoie ses requêtes au serveur configuré.

Pour vérifier la connexion :

1. ouvrez le menu **4 — Configuration** ;
2. appuyez sur `T` ;
3. l’application affiche la latence et les modèles disponibles.

## Serveur local via Docker

### Activer le mode Docker depuis l’interface

1. Lancez l’application.
2. Ouvrez **4 — Configuration**.
3. Appuyez sur **`D`**.

Le mode `LLM via Docker` passe à `Activé` et le conteneur est construit puis démarré automatiquement. Un second appui sur `D` désactive le mode et arrête le conteneur.

L’écran de configuration affiche deux informations distinctes :

- **LLM via Docker** : le mode choisi dans l’application ;
- **Conteneur Docker** : l’état réel du conteneur (`En cours`, `Arrêté` ou `Indisponible`).

**Interface terminal (CLI / TUI)**

![Configuration Docker (CLI/TUI)](../assets/images/utilisateur/configuration.png)

*Capture de l’écran de configuration dans le terminal, avec l’état du serveur Ollama.*

**Interface graphique (GUI Wails)**

![Configuration Docker (GUI Wails)](../assets/images/utilisateur/configuration-GUI.png)

*Capture de l’onglet Configuration dans l’interface graphique Wails, avec l’état du serveur Ollama et de Docker.*

### Activer le mode Docker au lancement

```bash
./git-generator --docker-llm
```

Le drapeau force l’utilisation de `http://localhost:11435`, même si le `.env` contient une autre URL.

### Commandes Docker utiles

```bash
# Construire et lancer le serveur Ollama
docker compose up -d --build

# Suivre le téléchargement du modèle et les logs
docker compose logs -f ollama

# Arrêter le serveur
docker compose down
```

Le modèle téléchargé est celui défini par `OLLAMA_MODEL`. Le premier lancement peut être long : le modèle `gemma4:26b` occupe environ 17 Go.

### Machine limitée en mémoire

Sur une machine qui ne dispose pas de suffisamment de RAM, utilisez un modèle plus léger dans le `.env` :

```dotenv
OLLAMA_MODEL=gemma4:12b
```

Vous pouvez aussi choisir un autre modèle installé sur votre serveur, à condition que son nom soit exact. Le test `T` de l’écran Configuration liste les modèles disponibles.

### Accélération GPU

Si `nvidia-container-toolkit` est installé :

```bash
docker compose -f docker-compose.yml -f docker-compose.gpu.yml up -d --build
```

Sans GPU, la génération fonctionne en CPU mais est plus lente.

## Dépannage Docker

| Symptôme | Cause probable | Solution |
|---|---|---|
| `Conteneur Docker : Indisponible` | Docker n’est pas installé ou le démon ne tourne pas. | Vérifiez `docker --version` et démarrez Docker. |
| `LLM Docker activé mais conteneur arrêté` | Le conteneur a quitté après le lancement. | Consultez `docker compose logs -f ollama`. |
| Erreur HTTP 404 | Le modèle configuré n’existe pas sur le serveur. | Corrigez `OLLAMA_MODEL` avec un nom valide. |
| Génération très lente | Modèle trop volumineux ou CPU seul. | Utilisez un modèle plus léger ou activez le GPU. |

## Revenir au serveur distant

Dans l’écran de configuration, appuyez de nouveau sur `D`, ou exécutez :

```bash
docker compose down
```

L’URL distante du `.env` est conservée : elle redevient active dès que `USE_DOCKER_LLM` repasse à `false`.
