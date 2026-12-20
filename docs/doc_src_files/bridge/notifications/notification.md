# Module de Notifications Système Partagé

Fichier source associé : `src/bridge/notifications/notification.go`

## Description

Ce module centralise le système de notifications de bureau multi-plateforme (Linux, macOS, Windows) de Gitelligence via la bibliothèque `beeep`. Placé dans le module partagé `gitelligence-bridge`, il est utilisé de manière identique par l'interface graphique Wails (`src/gui/app.go`) et par le frontend terminal (`src/cli/ui/notification.go`).

## Responsabilités

- `AppName` (`"Gitelligence"`) : configuré dans `init()` via `beeep.AppName` pour afficher le nom de l'application dans les notifications système (Linux via `notify-send`/D-Bus, Windows via `AppID`, macOS via `terminal-notifier`) ;
- `Notify` / `NotifySync` : diffusion asynchrone (goroutine) ou synchrone d'une notification système ;
- `NotifySuccess` / `NotifyError` / `NotifyWarning` / `NotifyInfo` : notifications typées avec titres et icônes standardisés ;
- `NotifyCommitGenerated` / `NotifyReleaseNotesGenerated` : notifications dédiées de fin d'inférence LLM ;
- `SetNotificationsEnabled` / `IsNotificationsEnabled` : contrôle dynamique de l'activation selon `ENABLE_NOTIFICATIONS` dans `.env` ;
- `SetNotifySender` / `ResetNotifySender` : injection d'un délégué mocké pour les tests automatisés sans serveur d'affichage.
- `GITELLIGENCE_DISABLE_DESKTOP_NOTIFICATIONS=true` : désactive l'expéditeur système dans les commandes de couverture et leurs sous-processus ; un expéditeur injecté reste actif pour que les tests de notification puissent vérifier leur comportement.
