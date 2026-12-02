# Gitelligence — documentation utilisateur

Gitelligence est un assistant local qui analyse vos changements Git et utilise un modèle de langage pour vous aider à écrire de meilleurs messages de commit et de meilleures notes de version.

Il s’adresse aussi bien à un développeur débutant qu’à un développeur expert qui souhaite gagner du temps sur des tâches répétitives.

> **Ce guide est la documentation prioritaire.** La documentation technique, qui décrit le code source, les tests et la CI, reste disponible dans la seconde partie du site.

## Ce que fait Gitelligence

- **Analyse du diff Git** : lit les modifications indexées (`git diff --cached`) et prépare un résumé exploitable pour le modèle.
- **Messages de commit** : propose un message conforme à la convention *Conventional Commits*, que vous pouvez accepter, corriger ou régénérer.
- **Release notes** : résume l’historique entre deux commits ou deux tags et produit un changelog Markdown.
- **Sécurité** : masque les secrets détectés dans le diff et exclut les fichiers binaires du contenu envoyé au modèle.
- **Système d’aide moderne** : interface terminal interactive en Go, backend Python et modèle Ollama distant ou local via Docker.

![Menu principal de Gitelligence](assets/images/utilisateur/menu-principal.png)

*Capture du menu principal, réalisée avec un dépôt de démonstration.*

## Démarrer rapidement

Si vous savez déjà utiliser un terminal, suivez la page [Démarrage rapide](utilisateur/demarrage-rapide.md). Vous y trouverez les commandes essentielles pour installer et lancer l’application en quelques minutes.

## Parcours complet

1. [Installation et prérequis](utilisateur/installation.md)
2. [Configuration](utilisateur/configuration.md)
3. [Prise en main de l’interface](utilisateur/prise-en-main.md)
4. [Générer un message de commit](utilisateur/generer-un-commit.md)
5. [Générer des release notes](utilisateur/generer-des-release-notes.md)
6. [Ollama et Docker](utilisateur/ollama-et-docker.md)
7. [Conflits Git](utilisateur/conflits-git.md)
8. [Dépannage](utilisateur/depannage.md)

<!-- PDF-EXCLUDE:START -->
## Version PDF

Le guide utilisateur complet est aussi disponible sous forme de document unique :

- <a href="../documentation.pdf" download>Télécharger la documentation utilisateur au format PDF</a>

Ce PDF contient uniquement la documentation utilisateur. La documentation technique n’y est pas incluse.
<!-- PDF-EXCLUDE:END -->

## Documentation technique

La documentation technique est regroupée dans la seconde partie du site :

- documentation du code source,
- documentation des tests,
- configuration de la CI et du déploiement,
- suivi des sprints.

Elle n’est pas nécessaire pour utiliser l’application, mais elle permet de comprendre son fonctionnement interne.
