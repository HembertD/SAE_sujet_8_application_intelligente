# Vue Configuration

Fichier source associé : src/cli/views/config_view.go

## Description

Ce module permet de visualiser et de modifier les paramètres opérationnels de l'application (URL Ollama, modèle LLM, timeout, notifications de bureau, option LLM via Docker, interpréteur Python) et de diagnostiquer la connectivité réseau avec le serveur de l'IUT ainsi que l'état de l'environnement Python.

## Responsabilités

- afficher les paramètres actuellement appliqués issus du fichier d'environnement `.env` situé à la racine du projet dans une carte structurée en sections `Serveur Ollama` et `Environnement` (URL, Modèle — suivi de la mention « session uniquement, .env inchangé » lorsqu'un modèle de session `--model` est actif —, Timeout, Notifications IA, statut `LLM via Docker` et `Conteneur Docker`, ainsi que l'interpréteur Python résolu avec indication du mode `.venv` ou `PYTHON_BIN`) ; en mode Docker, l'URL affichée est l'adresse réellement utilisée (`http://localhost:11434`) ; les statuts `Mock Interface` et `Mock IA` sont regroupés dans une section `Développement (--dev)` et ne sont affichés que si l'application a été lancée avec `--dev` ;
- présenter les actions via le sélecteur partagé `SelectMenuItem`, dans une carte `Actions Disponibles` structurée en `Diagnostic`, `Paramètres` et `Navigation`, avec la description de l'action sélectionnée ; les touches et le prompt `Votre choix (T/L/P/M/D/R)` restent inchangés, et les flèches permettent de naviguer avant validation par Entrée ;
- afficher l'état de connexion comme `Non testé` au chargement : aucun ping réseau n'est déclenché par la navigation ou l'affichage du menu ; le diagnostic reste une action explicite `[T]` ;
- afficher l'état réel du conteneur Ollama (`En cours`, `Arrêté` ou `Indisponible`) en interrogeant `docker compose ps -q ollama`, indépendamment du réglage `USE_DOCKER_LLM` ;
- signaler explicitement les états incohérents : si `LLM via Docker` est activé mais que le conteneur est arrêté, un avertissement rappelle le modèle configuré (modifiable avec `[M]`) et la commande `docker compose logs -f ollama` ; si le conteneur tourne alors que le mode Docker est désactivé, l'interface invite à utiliser `[D]` ;
- **Action [T] (Test Ping)** : exécuter un diagnostic réseau vers l'API Ollama réellement utilisée (`http://localhost:11434` en mode Docker, sinon l'URL du `.env`, ou simulation instantanée si Mock IA actif), mesurer la latence en millisecondes et lister l'ensemble des modèles d'IA installés sur le serveur ;
- **Action [L] (Choix du modèle)** : interroger le serveur Ollama (`PingOllama`, qui s'appuie sur `list_ollama_models()` côté Python), afficher les modèles installés numérotés et enregistrer dans le `.env` le modèle choisi par numéro ou par nom (`0` annule). Choisir le modèle déjà configuré n'écrit rien, sauf si un modèle de session est actif : il est alors enregistré. Un serveur injoignable ou sans modèle affiche une carte d'erreur explicite (avec `ollama pull` recommandés). Implémentée dans `model_view.go` (`chooseModelFromServer`) ;
- **Action [P] (Vérification Python)** : tester en profondeur l'environnement Python, valider la présence de toutes les dépendances requises (GitPython, PyYAML), confirmer le chargement effectif du backend applicatif et afficher la version exacte (`python --version`) ainsi que le mode d'attribution (`.venv` ou `PYTHON_BIN`) ;
- **Action [M] (Modification)** : permettre la saisie de nouvelles valeurs et persister les modifications dans le fichier `.env` à la racine de l'application sans aucune recompilation du binaire (y compris les options `Notifications IA`, `LLM via Docker` et `PYTHON_BIN` avec vérification préalable systématique du candidat Python : si la sonde échoue ou que des dépendances manquent, la modification est refusée et l'ancienne valeur est conservée sans modification du `.env`). Les saisies `Mock Interface` et `Mock IA` ne sont proposées qu'en mode `--dev` ;
- après sauvegarde, si `LLM via Docker` est activé : proposer de lancer le conteneur Ollama via `docker compose up -d --build` avec une barre de progression, puis rappeler que le premier téléchargement du modèle peut prendre plusieurs minutes (`docker compose logs -f ollama`) ;
- après sauvegarde, si `LLM via Docker` est désactivé : proposer d'arrêter le conteneur Ollama via `docker compose down` ;
- **Action [D] (Docker LLM)** : basculer directement le mode Docker sans passer par `[M]` : si le mode est désactivé, proposer de l'activer et de démarrer le conteneur (`docker compose up -d --build`) ; s'il est activé, proposer de le désactiver et d'arrêter le conteneur (`docker compose down`). L'état réel du conteneur est vérifié avant l'action pour éviter les commandes redondantes ; la configuration `.env` n'est mise à jour qu'après le succès de l'opération Docker (ou avec un avertissement explicite si l'état Docker est indisponible lors d'une désactivation) ;
- **Action [R]** : retour au menu principal.

## Points clés

- **Présentation structurée du menu** : la configuration est regroupée par domaine et les actions sont présentées dans une carte `PrintCard` commune aux autres vues. Les sections `Diagnostic`, `Paramètres` et `Navigation` facilitent le repérage sans changer les touches ni les comportements attendus ;
- **Conformité stricte aux exigences d'évaluation** : respect de la règle d'or "tout doit être dans un `.env`, aucune recompilation requise lors d'un changement de modèle ou d'adresse" ;
- **Diagnostic intégré complet** : permet de valider instantanément si le serveur de l'IUT (`10.22.28.190:11434`) répond et si l'environnement d'exécution Python autonome ou personnalisé est opérationnel ;
- **Pilotage Docker sans détour** : la ligne `Conteneur Docker` et l'action `[D]` rendent l'état et le cycle de vie du conteneur Ollama visibles et actionnables directement depuis l'écran Configuration, sans passer par l'édition du `.env` avec `[M]` ;
- **Saisie sécurisée** : utilisation de `SelectMenuItem` avec la touche de retour `[R]` et une entrée inconnue qui ne déclenche aucune action.

## Rôle dans l’architecture

Interface d'administration et de diagnostic du front-end, garantissant la configurabilité à chaud du système.

## Commentaires de fonction (dupliqués du code source)

- `ShowConfigFlow()` : Affiche et gère le flux interactif de configuration, incluant l'affichage de l'état du conteneur, l'activation/désactivation de `USE_DOCKER_LLM` et le lancement/arrêt du conteneur Ollama Docker avec barre de progression.
- `configMenuItems()` : Affiche les actions de l'écran Configuration dans une carte structurée par usage, avec les mêmes composants que les autres vues.
- `toggleDockerLLM()` : Active ou désactive le mode Docker et synchronise le conteneur Ollama via `StartDockerOllama` / `StopDockerOllama`, puis persiste `USE_DOCKER_LLM` dans le `.env`. Après un démarrage, l'état réel est revérifié : si le conteneur s'est déjà arrêté (modèle inexistant, échec du pull), une erreur explicite est affichée et le mode Docker n'est pas activé.
- `printDockerUnavailable()` : Affiche un diagnostic lorsque l'état du conteneur ne peut pas être interrogé (Docker arrêté, binaire absent, `docker-compose.yml` manquant).
- `dockerErrorDetail()` : Extrait le message d'erreur le plus pertinent d'une action Docker.
