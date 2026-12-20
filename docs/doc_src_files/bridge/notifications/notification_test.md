# Tests des notifications système (`src/bridge/notifications/notification_test.go`)

Fichier source associé : `src/bridge/notifications/notification_test.go`

## Description

Vérifie que les commandes de couverture suppriment les notifications système sans empêcher l'injection d'un expéditeur factice pour tester le comportement des notifications.

## Cas couverts

- `TestAppNameConfiguredForNotifications` : vérifie que `beeep.AppName` est bien initialisé à `AppName` (`"Gitelligence"`).
- `TestNotifySyncSuppressesSystemSenderInTestEnvironment` : vérifie que l'expéditeur système n'est pas appelé lorsque `GITELLIGENCE_DISABLE_DESKTOP_NOTIFICATIONS=true`.
- `TestNotifySyncKeepsInjectedSenderInTestEnvironment` : vérifie qu'un expéditeur explicitement injecté reste utilisable malgré cette variable.
