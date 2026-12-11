package flags

import "flag"

// Options globales de la ligne de commande de Gitelligence.
// Tout drapeau déclaré ici est automatiquement enregistré dans le registre standard flag.CommandLine
// et découvert dynamiquement par le système d'aide (--help).
var (
	Dev           = flag.Bool("dev", false, "Active le mode développement (débloque les options avancées et de mock)")
	MockInterface = flag.Bool("mockInterface", false, "Mock complet de l'interface pour les tests et démonstrations (requiert --dev, données fictives)")
	MockIA        = flag.Bool("mockIA", false, "Mock de l'IA pour les tests et démonstrations (requiert --dev, réponses fictives)")
	DockerLLM     = flag.Bool("docker-llm", false, "Utilise le serveur Ollama local via Docker (mode d'utilisation normal)")
	Repo          = flag.String("repo", ".", "Dépôt Git cible à analyser (mode d'utilisation normal)")
	AppDir        = flag.String("app-dir", "", "Racine de l'application Gitelligence contenant le .env (mode d'utilisation normal)")
	Model         = flag.String("model", "", "Modèle Ollama à utiliser pour cette session (surcharge OLLAMA_MODEL sans modifier le .env, mode d'utilisation normal)")
	PythonBin     = flag.String("python-bin", "", "Chemin explicite vers l'interpréteur Python à utiliser (surcharge le .env et .venv, mode d'utilisation normal)")
)
