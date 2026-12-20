# Sprint N°12 : Affinage CLI, tests E2E et déploiement progressif

User Stories :

- US 12.1 : En tant que développeur, j'affine le système d'aide CLI en implémentant des messages d'erreur plus précis et contextualisés selon la nature du problème (conflit Git, type de fichier, encodage), et en ajoutant des suggestions de résolution directement dans l'invite.

- US 12.2 : En tant que développeur, j'ajoute des tests d'intégration (E2E) couvrant les flux complets : génération de commit, résolution de conflit, et création de release notes, en simulant différentes configurations utilisateur (--dev, --mockInterface, --mockIA).

- US 12.3 : En tant que développeur, je sécurise le pipeline de déploiement en ajoutant des vérifications de conformité des fichiers binaires et documents avant push, et en validant que les formats CRLF/LF sont respectés selon la branche cible.

- US 12.4 : En tant que développeur, j'améliore le module de versionnage Go pour qu'il puisse détecter automatiquement la version courante de l'API Ollama installée et suggérer la mise à jour si nécessaire.

- US 12.5 : En tant que développeur, je rationalise la configuration .env en regroupant les drapeaux redondants et en ajoutant des valeurs par défaut sécurisées pour les nouveaux paramètres ajoutés récemment.

- US 12.6 : En tant que développeur, je documente les nouveaux drapeaux CLI et options de configuration dans la documentation MkDocs, en créant des fiches dédiées pour les options de résolution de conflit et de gestion binaire.

Livrables / DoR & DoD :

- Interface d'aide CLI améliorée avec messages d'erreur contextualisés et suggestions de résolution.
- Suite de tests E2E validée couvrant les flux de commit, conflit et release notes sur les configurations --dev et production.
- Pipeline de déploiement sécurisé avec vérifications de conformité binaire et documentaire.
- Module versionnage Ollama opérationnel avec détection automatique des versions et suggestions de mise à jour.
- Configuration .env rationalisée avec valeurs par défaut et documentation des paramètres.
- Documentation MkDocs à jour reflétant tous les nouveaux drapeaux CLI et options de configuration.