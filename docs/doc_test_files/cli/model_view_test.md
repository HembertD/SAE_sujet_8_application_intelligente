# Tests du Choix du Modèle IA

Fichier source associé : test/cli/model_view_test.go

## Description

Ce fichier valide le choix du modèle IA parmi ceux installés sur le serveur Ollama (issue #111) : la vérification au démarrage, le sélecteur par numéro ou par nom, le modèle de session `--model`, l'option `[L]` de l'écran Configuration et l'aide du CLI.

La plupart des tests utilisent le faux client `fakeViewClient` et s'exécutent en quelques millisecondes. Trois tests de bout en bout passent par la vraie chaîne Go → Python → HTTP.

## Tests couverts

1. **`TestStartupModelCheckSkippedInMockModes`** : aucun ping en mode Mock Interface, en mode Mock IA ou si la configuration est illisible.
2. **`TestStartupModelCheckConfiguredModelInstalled`** : un modèle du `.env` présent sur le serveur est confirmé sans afficher le sélecteur ni écrire le `.env`.
3. **`TestStartupModelCheckUnreachableServerDoesNotBlock`** : erreur réseau, serveur injoignable ou réponse vide donnent un avertissement, sans bloquer le démarrage.
4. **`TestStartupModelCheckNoModelInstalled`** : un serveur sans modèle affiche les commandes `ollama pull` recommandées.
5. **`TestStartupModelCheckEnvModelMissingPickByIndexAndSave`** : modèle du `.env` absent, choix `[2]`, puis Entrée : le modèle est enregistré dans le `.env`.
6. **`TestStartupModelCheckPickByNameKeepsEnvUnchanged`** : choix par nom sans `:latest`, puis `n` : modèle de session uniquement, `.env` non écrit.
7. **`TestStartupModelCheckFlagModelMissingNeverWritesEnv`** : un `--model` absent du serveur propose la liste mais ne pose jamais la question d'enregistrement.
8. **`TestStartupModelCheckFlagModelInstalled`** : un `--model` installé est confirmé et reste actif pour la session.
9. **`TestStartupModelCheckDefaultSourceAlwaysAsks`** : sans modèle configuré, la liste est proposée (défaut marqué « actuel ») et `0` quitte sans rien modifier.
10. **`TestStartupModelCheckInvalidInputsThenValidChoice`** : saisie vide, numéro hors limites et nom inconnu sont refusés avec un message, puis un choix valide est accepté.
11. **`TestStartupModelCheckClosedInputQuitsOrStaysInSession`** : une entrée fermée pendant le choix arrête l'application ; pendant la question d'enregistrement, elle ne déclenche jamais d'écriture.
12. **`TestStartupModelCheckSaveFailureFallsBackToSession`** : si la sauvegarde échoue (erreur, refus, réponse vide), le modèle est utilisé pour la session et l'erreur est affichée.
13. **`TestPromptModelChoiceFindsLatestTagBothWays`** : `phi3:latest` retrouve `phi3`, `llama3.2` retrouve `llama3.2:latest`.
14. **`TestConfigViewChooseModelFromServerSaves`** : `[L]` puis `[3]` enregistre le modèle choisi.
15. **`TestConfigViewChooseModelEdgeCases`** : choisir le modèle actuel n'écrit rien, `0` annule, serveur injoignable ou vide affiche une carte d'erreur.
16. **`TestConfigViewPersistsSessionModelWhenChosenAgain`** : avec un modèle de session actif, l'écran le signale et `[L]` l'enregistre dans le `.env`.
17. **`TestSessionModelOverridesEnvUntilNextSave`** : le modèle de session prime sur le `.env` sans l'écrire, et une sauvegarde du `.env` l'efface.
18. **`TestReadModelFromEnvFileAbsentOrEmpty`** : `.env` absent, `OLLAMA_MODEL=` vide et valeur entre guillemets.
19. **`TestHelpDocumentsModelFlag`** : `--help` documente `--model <valeur>` et sa valeur par défaut.

### Bout en bout (vrai backend Python)

Un serveur `httptest` imite `/api/version` et `/api/tags`. Un `.env` temporaire pointe vers lui avec `MOCK_AI=false` ; le vrai interpréteur Python du projet exécute `--action ping-ollama`. Le `.env` réel du dépôt n'est jamais utilisé. Ces tests sont ignorés si l'interpréteur Python du projet est introuvable.

20. **`TestRealBackendStartupPicksModelFromServerAndSavesEnv`** : modèle du `.env` absent, choix par nom, enregistrement : `/api/tags` est appelé une seule fois et le `.env` temporaire contient le nouveau modèle.
21. **`TestRealBackendFlagModelInstalledLeavesEnvUntouched`** : un `--model` installé devient le modèle effectif et le `.env` reste identique octet pour octet.
22. **`TestRealBackendServerWithoutModelsAndUnreachableServer`** : serveur sans modèle, puis serveur arrêté.
