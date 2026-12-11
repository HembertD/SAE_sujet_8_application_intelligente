#!/bin/bash
# entrypoint.sh - Démarre Ollama et télécharge le modèle configuré (OLLAMA_MODEL)

# Ajoute le tag implicite ":latest" à un nom de modèle qui n'en a pas : c'est
# sous ce nom que `ollama pull mistral` l'enregistre et que `ollama list`
# l'affiche. Le tag est cherché dans le dernier segment seulement, pour ne pas
# confondre avec le port d'un registre (ex: localhost:5000/mistral).
normalize_model_name() {
    case "${1##*/}" in
        *:*) printf '%s\n' "$1" ;;
        *) printf '%s:latest\n' "$1" ;;
    esac
}

# Vrai si le modèle est déjà installé. Comparaison exacte (-F : un nom comme
# gemma4:26b contient des "." et ":" qui ne doivent pas être lus comme une regex).
model_is_installed() {
    local wanted
    wanted="$(normalize_model_name "$1")"
    ollama list | awk 'NR > 1 {print $1}' | grep -qxF "$wanted"
}

# Chargé avec `source` (tests) : on s'arrête aux fonctions, sans démarrer Ollama.
if [ "${BASH_SOURCE[0]}" != "$0" ]; then
    return 0
fi

set -e

# Démarre le serveur Ollama en arrière-plan
ollama serve &
OLLAMA_PID=$!

# Transmet proprement SIGTERM/SIGINT au serveur : sans cela, Docker attend son
# timeout puis tue brutalement le conteneur (SIGKILL), ce qui peut corrompre
# le stockage des modèles.
trap 'kill -TERM "$OLLAMA_PID" 2>/dev/null || true; wait "$OLLAMA_PID" 2>/dev/null || true; exit 0' SIGTERM SIGINT

# Attend que l'API Ollama soit joignable (timeout 30s). On utilise la CLI
# `ollama` déjà présente dans l'image : `curl` n'est pas installé dans
# ollama/ollama:latest.
SERVER_READY=false
for i in $(seq 1 30); do
    if ollama list > /dev/null 2>&1; then
        SERVER_READY=true
        echo "Ollama server is ready."
        break
    fi
    echo "Waiting for Ollama server... ($i/30)"
    sleep 1
done

if [ "$SERVER_READY" != "true" ]; then
    echo "ERREUR : le serveur Ollama n'a pas démarré dans les 30 secondes." >&2
    exit 1
fi

# Modèle cible : celui du .env applicatif (propagé par docker compose),
# sinon gemma4:26b (modèle de référence IUT) par défaut.
TARGET_MODEL="${OLLAMA_MODEL:-gemma4:26b}"

# Télécharge le modèle configuré s'il n'est pas déjà présent. Sans la
# normalisation du tag, OLLAMA_MODEL=mistral ne correspondait jamais à
# "mistral:latest" dans `ollama list` : nouveau pull à chaque démarrage.
if ! model_is_installed "$TARGET_MODEL"; then
    echo "Pulling model $TARGET_MODEL (this may take a while)..."
    if ! ollama pull "$TARGET_MODEL"; then
        echo "ERREUR : impossible de télécharger le modèle '$TARGET_MODEL'." >&2
        echo "Vérifiez OLLAMA_MODEL dans le .env (ex: gemma4:12b ou gemma4:26b)." >&2
        exit 1
    fi
else
    echo "Model $TARGET_MODEL already present."
fi

# Garde le conteneur en vie ; le trap gère l'arrêt propre.
wait "$OLLAMA_PID"
