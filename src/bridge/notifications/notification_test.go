package notifications

import (
	"testing"
	"time"

	"github.com/gen2brain/beeep"
)

func TestAppNameConfiguredForNotifications(t *testing.T) {
	if beeep.AppName != AppName {
		t.Fatalf("beeep.AppName attendu %q, obtenu %q", AppName, beeep.AppName)
	}
}

func TestNotifySyncSuppressesSystemSenderInTestEnvironment(t *testing.T) {
	t.Setenv("GITELLIGENCE_DISABLE_DESKTOP_NOTIFICATIONS", "true")

	notifMutex.Lock()
	initialEnabled := notificationsEnabled
	initialSender := notifySender
	initialCustomSender := customNotifySender
	notificationsEnabled = true
	calls := make(chan struct{}, 2)
	notifySender = func(string, string, any) error {
		calls <- struct{}{}
		return nil
	}
	customNotifySender = false
	notifMutex.Unlock()
	t.Cleanup(func() {
		notifMutex.Lock()
		notificationsEnabled = initialEnabled
		notifySender = initialSender
		customNotifySender = initialCustomSender
		notifMutex.Unlock()
	})

	if err := NotifySync("Test", "Notification système"); err != nil {
		t.Fatalf("NotifySync a retourné une erreur inattendue : %v", err)
	}
	select {
	case <-calls:
		t.Fatal("l'expéditeur système ne doit pas être appelé dans l'environnement de test")
	default:
	}

	Notify("Test", "Notification asynchrone")
	select {
	case <-calls:
		t.Fatal("Notify ne doit pas appeler l'expéditeur système dans l'environnement de test")
	case <-time.After(20 * time.Millisecond):
	}
}

func TestNotifySyncKeepsInjectedSenderInTestEnvironment(t *testing.T) {
	t.Setenv("GITELLIGENCE_DISABLE_DESKTOP_NOTIFICATIONS", "true")

	notifMutex.Lock()
	initialEnabled := notificationsEnabled
	initialSender := notifySender
	initialCustomSender := customNotifySender
	notificationsEnabled = true
	called := false
	notifySender = func(string, string, any) error {
		called = true
		return nil
	}
	customNotifySender = true
	notifMutex.Unlock()
	t.Cleanup(func() {
		notifMutex.Lock()
		notificationsEnabled = initialEnabled
		notifySender = initialSender
		customNotifySender = initialCustomSender
		notifMutex.Unlock()
	})

	if err := NotifySync("Test", "Notification de test"); err != nil {
		t.Fatalf("NotifySync a retourné une erreur inattendue : %v", err)
	}
	if !called {
		t.Fatal("l'expéditeur injecté doit rester utilisable pour tester les notifications")
	}
}
