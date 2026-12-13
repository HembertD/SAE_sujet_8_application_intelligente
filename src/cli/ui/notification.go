package ui

import (
	"gitelligence-bridge/notifications"
)

// SetNotificationsEnabled active ou désactive l'envoi de notifications de bureau.
func SetNotificationsEnabled(enabled bool) {
	notifications.SetNotificationsEnabled(enabled)
}

// IsNotificationsEnabled indique si les notifications sont actuellement activées.
func IsNotificationsEnabled() bool {
	return notifications.IsNotificationsEnabled()
}

// SetNotifySender remplace le délégué d'envoi de notification (utilisé notamment par les tests unitaires).
func SetNotifySender(sender func(title, message string, appIcon any) error) {
	notifications.SetNotifySender(sender)
}

// ResetNotifySender rétablit le comportement par défaut de notification système via beeep.
func ResetNotifySender() {
	notifications.ResetNotifySender()
}

// Notify envoie une notification de bureau de façon asynchrone (non-bloquante).
func Notify(title, message string) {
	notifications.Notify(title, message)
}

// NotifySync envoie une notification de manière synchrone (utile pour les assertions des tests unitaires).
func NotifySync(title, message string) error {
	return notifications.NotifySync(title, message)
}

// NotifySuccess diffuse une notification de succès de façon asynchrone.
func NotifySuccess(message string, title ...string) {
	notifications.NotifySuccess(message, title...)
}

// NotifyError diffuse une notification d'erreur de façon asynchrone.
func NotifyError(message string, title ...string) {
	notifications.NotifyError(message, title...)
}

// NotifyWarning diffuse une notification d'avertissement de façon asynchrone.
func NotifyWarning(message string, title ...string) {
	notifications.NotifyWarning(message, title...)
}

// NotifyInfo diffuse une notification d'information de façon asynchrone.
func NotifyInfo(message string, title ...string) {
	notifications.NotifyInfo(message, title...)
}

// NotifySuccessSync diffuse une notification de succès de façon synchrone (pour tests et assertions).
func NotifySuccessSync(message string, title ...string) error {
	return notifications.NotifySuccessSync(message, title...)
}

// NotifyErrorSync diffuse une notification d'erreur de façon synchrone (pour tests et assertions).
func NotifyErrorSync(message string, title ...string) error {
	return notifications.NotifyErrorSync(message, title...)
}

// NotifyCommitGenerated notifie l'utilisateur dès que le LLM a terminé la génération du commit.
func NotifyCommitGenerated(success bool, errMsg ...string) {
	notifications.NotifyCommitGenerated(success, errMsg...)
}

// NotifyReleaseNotesGenerated notifie l'utilisateur dès que le LLM a terminé la rédaction des release notes.
func NotifyReleaseNotesGenerated(success bool, errMsg ...string) {
	notifications.NotifyReleaseNotesGenerated(success, errMsg...)
}
