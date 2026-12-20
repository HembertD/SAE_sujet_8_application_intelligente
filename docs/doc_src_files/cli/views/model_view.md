# Vue Choix du Modèle IA

Fichier source associé : src/cli/views/model_view.go

## Description

Ce module permet de choisir le modèle IA parmi ceux réellement installés sur le serveur Ollama (issue #111). Il intervient à deux moments :

- **au démarrage**, une seule fois, pour vérifier que le modèle configuré existe sur le serveur ;
- **à la demande**, depuis l'action `[L]` de l'écran Configuration.

La liste des modèles provient de `PingOllama`, qui s'appuie côté Python sur `list_ollama_models()` (`GET /api/tags`). Elle n'est jamais récupérée à chaque génération.

## Responsabilités

- **Vérification au démarrage (`CheckModelAtStartup`)** :
  - sans effet en mode Mock Interface ou Mock IA : aucun serveur réel n'est interrogé ;
  - serveur injoignable : simple avertissement, l'application démarre quand même (la génération signalera l'erreur au moment voulu) ;
  - serveur joignable sans aucun modèle : carte d'erreur avec les commandes `ollama pull` recommandées (`RecommendedModels`) ;
  - modèle configuré (`--model` ou `.env`) présent sur le serveur : confirmation en une ligne, aucun choix demandé ;
  - modèle absent, ou aucun modèle configuré : affichage de la liste numérotée et choix par numéro ou par nom ; `0` arrête l'application.
- **Mémorisation du choix** :
  - un modèle imposé par `--model` reste un **choix de session** : le `.env` n'est jamais modifié ;
  - sinon, l'utilisateur décide : `Entrée` ou `o` enregistre le modèle dans le `.env`, `n` le garde pour la session uniquement ;
  - si l'entrée standard est fermée, rien n'est écrit dans le `.env` ;
  - si l'écriture du `.env` échoue, le modèle est tout de même utilisé pour la session et l'erreur est affichée.
- **Action [L] (`chooseModelFromServer`)** : liste les modèles du serveur et enregistre le modèle choisi dans le `.env` (`0` annule). Choisir le modèle déjà configuré n'écrit rien, sauf si un modèle de session est actif.

## Points clés

- **Saisie tolérante (`findModel`)** : un nom saisi sans tag `:latest` (`llama3.2`) retrouve le modèle installé `llama3.2:latest`, et inversement ; Ollama désigne le même modèle par ces deux noms.
- **Compatibilité** : un `.env` existant avec un `OLLAMA_MODEL` installé fonctionne exactement comme avant, sans question supplémentaire.
- **Aucune écriture implicite** : le `.env` n'est modifié qu'après une réponse explicite de l'utilisateur.

## Rôle dans l’architecture

Vue de la couche d'affichage Go, appelée par `main.go` (démarrage) et `config_view.go` (action `[L]`). Le modèle de session est stocké dans le pont (`bridge.SetSessionModel`), qui le transmet au backend Python via `OLLAMA_MODEL`.

## Commentaires de fonction (dupliqués du code source)

- `CheckModelAtStartup()` : Vérifie, une seule fois au lancement, que le modèle configuré est installé sur le serveur Ollama, et propose la liste des modèles sinon. Renvoie false si l'utilisateur choisit de quitter.
- `chooseModelFromServer()` : Action [L] de l'écran Configuration : liste les modèles du serveur et enregistre le modèle choisi dans le .env.
- `PromptModelChoice()` : Affiche les modèles installés et lit un choix par numéro ou par nom ; "0" ou la fin de l'entrée standard renvoie ok=false.
- `findModel()` : Cherche un modèle par nom exact, puis en tolérant l'omission du tag ":latest".
- `saveModel()` : Enregistre le modèle dans le .env en conservant les autres paramètres.
- `printNoModelInstalled()` : Explique quoi faire quand le serveur ne propose aucun modèle.
- `pingErrorDetail()` : Extrait un message lisible d'un ping en échec.
- `askYesNo()` : Pose une question fermée ; Entrée seule renvoie la valeur par défaut, une entrée fermée renvoie false.
