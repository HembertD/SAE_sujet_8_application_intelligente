package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"gitelligence-bridge/models"
	"gitelligence-bridge/notifications"
)

func TestMain(m *testing.M) {
	useNoopNotificationSender()
	os.Exit(m.Run())
}

// nonFlusherResponseWriter simule un ResponseWriter sans support http.Flusher pour tester la garde SSE.
type nonFlusherResponseWriter struct {
	header http.Header
	code   int
	body   bytes.Buffer
}

func (w *nonFlusherResponseWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *nonFlusherResponseWriter) Write(p []byte) (int, error) {
	return w.body.Write(p)
}

func (w *nonFlusherResponseWriter) WriteHeader(statusCode int) {
	w.code = statusCode
}

func newTestHTTPServerHandler(t *testing.T) (*App, http.Handler) {
	t.Helper()
	repoDir := t.TempDir()
	appDir := t.TempDir()
	app := NewApp(repoDir, appDir, true, true, true, false)
	app.startup(context.Background())

	distFS := fstest.MapFS{
		"index.html": {Data: []byte("<!doctype html><html><body>Gitelligence</body></html>")},
	}
	return app, buildHTTPHandler(app, distFS)
}

func callRPC(t *testing.T, handler http.Handler, method string, args []interface{}) *httptest.ResponseRecorder {
	t.Helper()
	payload := map[string]interface{}{"args": args}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal args: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8765/api/call/"+method, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestHTTPServerUsesNoopNotificationSender(t *testing.T) {
	initialState := notifications.IsNotificationsEnabled()
	t.Cleanup(func() {
		notifications.SetNotificationsEnabled(initialState)
		notifications.ResetNotifySender()
	})

	called := false
	notifications.SetNotifySender(func(string, string, any) error {
		called = true
		return nil
	})
	useNoopNotificationSender()
	t.Cleanup(useNoopNotificationSender)
	notifications.SetNotificationsEnabled(true)

	if err := notifications.NotifySync("Test", "Notification de bureau"); err != nil {
		t.Fatalf("échec inattendu de l'expéditeur inoffensif : %v", err)
	}
	if called {
		t.Fatal("le serveur HTTP E2E ne doit pas transmettre de notification au système")
	}
}

func TestHTTPHandlerHealthStaticAndErrors(t *testing.T) {
	_, handler := newTestHTTPServerHandler(t)

	// 1. /api/health
	recHealth := httptest.NewRecorder()
	handler.ServeHTTP(recHealth, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8765/api/health", nil))
	if recHealth.Code != http.StatusOK {
		t.Fatalf("attendu 200 sur /api/health, obtenu %d", recHealth.Code)
	}
	if !strings.Contains(recHealth.Body.String(), `"status":"ok"`) {
		t.Errorf("corps /api/health inattendu : %s", recHealth.Body.String())
	}

	// 2. Fichier statique /
	recIndex := httptest.NewRecorder()
	handler.ServeHTTP(recIndex, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8765/", nil))
	if recIndex.Code != http.StatusOK || !strings.Contains(recIndex.Body.String(), "Gitelligence") {
		t.Fatalf("index.html non servi correctement : code=%d body=%s", recIndex.Code, recIndex.Body.String())
	}

	// 3. Méthode HTTP non POST sur /api/call/
	recGet := httptest.NewRecorder()
	handler.ServeHTTP(recGet, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8765/api/call/GetTargetRepo", nil))
	if recGet.Code != http.StatusMethodNotAllowed {
		t.Errorf("attendu 405 pour GET /api/call/, obtenu %d", recGet.Code)
	}

	// 4. Méthode vide ou contenant '/'
	for _, badPath := range []string{"/api/call/", "/api/call/a/b"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8765"+badPath, nil)
		req.Header.Set("Content-Type", "application/json")
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("attendu 404 pour %s, obtenu %d", badPath, rec.Code)
		}
	}

	// 5. JSON malformé
	recBadJSON := httptest.NewRecorder()
	reqBadJSON := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8765/api/call/GetTargetRepo", strings.NewReader("{bad-json"))
	reqBadJSON.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(recBadJSON, reqBadJSON)
	if recBadJSON.Code != http.StatusBadRequest {
		t.Errorf("attendu 400 sur JSON invalide, obtenu %d", recBadJSON.Code)
	}

	// 5b. Sécurité : Content-Type non JSON (text/plain), Origin tiers, Host non local (DNS rebinding)
	recPlain := httptest.NewRecorder()
	reqPlain := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8765/api/call/GetTargetRepo", strings.NewReader(`{"args":[]}`))
	reqPlain.Header.Set("Content-Type", "text/plain")
	handler.ServeHTTP(recPlain, reqPlain)
	if recPlain.Code != http.StatusUnsupportedMediaType {
		t.Errorf("attendu 415 sur Content-Type: text/plain, obtenu %d", recPlain.Code)
	}

	recBadOrigin := httptest.NewRecorder()
	reqBadOrigin := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8765/api/call/GetTargetRepo", strings.NewReader(`{"args":[]}`))
	reqBadOrigin.Header.Set("Content-Type", "application/json")
	reqBadOrigin.Header.Set("Origin", "http://site-malveillant.example")
	handler.ServeHTTP(recBadOrigin, reqBadOrigin)
	if recBadOrigin.Code != http.StatusForbidden {
		t.Errorf("attendu 403 sur Origin tiers, obtenu %d", recBadOrigin.Code)
	}

	recBadHost := httptest.NewRecorder()
	reqBadHost := httptest.NewRequest(http.MethodGet, "http://evil.example:8765/api/health", nil)
	handler.ServeHTTP(recBadHost, reqBadHost)
	if recBadHost.Code != http.StatusForbidden {
		t.Errorf("attendu 403 sur Host non local, obtenu %d", recBadHost.Code)
	}

	// 6. Méthode RPC inconnue
	recUnknown := callRPC(t, handler, "DoesNotExist", nil)
	if recUnknown.Code != http.StatusInternalServerError {
		t.Errorf("attendu 500 sur méthode inconnue, obtenu %d", recUnknown.Code)
	}
}

func TestHTTPHandlerSSEEvents(t *testing.T) {
	app, handler := newTestHTTPServerHandler(t)

	// 1. ResponseWriter sans http.Flusher -> 500
	nonFlusher := &nonFlusherResponseWriter{}
	handler.ServeHTTP(nonFlusher, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8765/api/events", nil))
	if nonFlusher.code != http.StatusInternalServerError {
		t.Errorf("attendu 500 sans Flusher, obtenu %d", nonFlusher.code)
	}

	// 2. Flux SSE nominal recevant un événement puis fermeture sur annulation du contexte
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8765/api/events", nil).WithContext(ctx)
	rec := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		handler.ServeHTTP(rec, req)
		close(done)
	}()

	time.Sleep(30 * time.Millisecond)
	app.emitProgress("commit", models.GenerationProgress{Phase: "generating", TotalTokens: 17})
	time.Sleep(30 * time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("le handler SSE ne s'est pas terminé après annulation du contexte")
	}

	body := rec.Body.String()
	if !strings.Contains(body, ": connected") || !strings.Contains(body, "event: generation:progress") || !strings.Contains(body, `"total_tokens":17`) {
		t.Errorf("flux SSE inattendu : %s", body)
	}
}

func TestDispatchAppCallAllMethodsAndDecodeErrors(t *testing.T) {
	// Isole le test de la variable PYTHON_BIN (définie en CI) pour un comportement déterministe.
	t.Setenv("PYTHON_BIN", "")
	_, handler := newTestHTTPServerHandler(t)
	newRepo := t.TempDir()

	// Appels nominaux sur toutes les méthodes RPC (en mode mock)
	nominalCalls := []struct {
		method     string
		args       []interface{}
		expectCode int
	}{
		{"ChooseDirectory", nil, http.StatusInternalServerError},
		{"SetTargetRepo", []interface{}{newRepo}, http.StatusOK},
		{"GetTargetRepo", nil, http.StatusOK},
		{"GetAppRoot", nil, http.StatusOK},
		{"IsDevMode", nil, http.StatusOK},
		{"GetRepoStatus", nil, http.StatusOK},
		{"GetDiff", nil, http.StatusOK},
		{"StageAll", nil, http.StatusOK},
		{"GenerateCommit", []interface{}{"feedback"}, http.StatusOK},
		{"ImposeCommitType", []interface{}{"feat", "note"}, http.StatusOK},
		{"ApplyCommit", []interface{}{"feat(gui): test"}, http.StatusOK},
		{"Push", nil, http.StatusOK},
		{"GetReleaseNotes", []interface{}{"v1.0.0", "HEAD"}, http.StatusOK},
		{"GetRecentCommits", []interface{}{5}, http.StatusOK},
		{"SaveReleaseNotesMarkdown", []interface{}{"RELEASE_NOTES.md", "# Notes"}, http.StatusOK},
		{"ListConflicts", nil, http.StatusOK},
		{"GetConflictFilePreview", []interface{}{"src/auth/login.py"}, http.StatusOK},
		{"ResolveConflict", []interface{}{"src/auth/login.py"}, http.StatusOK},
		{"ApplyConflictResolution", []interface{}{"src/auth/login.py", "resolved"}, http.StatusOK},
		{"TakeSide", []interface{}{"assets/logo.png", "ours"}, http.StatusOK},
		{"AbortOperation", nil, http.StatusOK},
		{"GetGenerationProgress", nil, http.StatusOK},
		{"GetConfig", nil, http.StatusOK},
		{"SaveConfig", []interface{}{"http://localhost:11434", "qwen2.5", 30.0, true, false, true}, http.StatusOK},
		{"SaveNotifications", []interface{}{false}, http.StatusOK},
		{"VerifyPythonEnvironment", nil, http.StatusInternalServerError},
		{"VerifyPythonCandidate", []interface{}{"/inexistant/python", false}, http.StatusInternalServerError},
		{"SavePythonBin", []interface{}{"/inexistant/python", false}, http.StatusInternalServerError},
		{"PingOllama", nil, http.StatusOK},
		{"DockerOllamaStatus", nil, http.StatusOK},
		{"StartDockerOllama", nil, http.StatusOK},
		{"StopDockerOllama", nil, http.StatusOK},
		{"RestartDockerOllama", nil, http.StatusOK},
		{"GetDockerLogs", []interface{}{20}, http.StatusOK},
		{"ListPRBranches", nil, http.StatusOK},
		{"GeneratePR", []interface{}{"dev", "test"}, http.StatusOK},
		{"CreatePR", []interface{}{map[string]interface{}{"base_branch": "dev", "title": "feat: test", "body": "ok", "draft": false}}, http.StatusOK},
		{"ListReviewTargets", nil, http.StatusOK},
		{"GeneratePRReview", []interface{}{map[string]interface{}{"BaseRef": "dev", "HeadRef": "feat/test", "PRNumber": 154, "UseWorktree": true}}, http.StatusOK},
		{"PublishPRReview", []interface{}{154, "comment", "## Résumé\n\nRAS."}, http.StatusOK},
		{"GetSystemSpecs", nil, http.StatusOK},
	}

	for _, tc := range nominalCalls {
		rec := callRPC(t, handler, tc.method, tc.args)
		if rec.Code != tc.expectCode {
			t.Errorf("méthode %s : attendu HTTP %d, obtenu %d (body=%s)", tc.method, tc.expectCode, rec.Code, rec.Body.String())
		}
	}

	// Erreurs de typage decodeArg pour chaque méthode paramétrée
	badArgCalls := []struct {
		method string
		args   []interface{}
	}{
		{"SetTargetRepo", []interface{}{123}},
		{"GenerateCommit", []interface{}{123}},
		{"ImposeCommitType", []interface{}{123, "ok"}},
		{"ImposeCommitType", []interface{}{"feat", 123}},
		{"ApplyCommit", []interface{}{123}},
		{"GetReleaseNotes", []interface{}{123, "HEAD"}},
		{"GetReleaseNotes", []interface{}{"v1", 123}},
		{"GetRecentCommits", []interface{}{"not-an-int"}},
		{"SaveReleaseNotesMarkdown", []interface{}{123, "body"}},
		{"SaveReleaseNotesMarkdown", []interface{}{"file.md", 123}},
		{"GetConflictFilePreview", []interface{}{123}},
		{"ResolveConflict", []interface{}{123}},
		{"ApplyConflictResolution", []interface{}{123, "x"}},
		{"ApplyConflictResolution", []interface{}{"a.py", 123}},
		{"TakeSide", []interface{}{123, "ours"}},
		{"TakeSide", []interface{}{"a.py", 123}},
		{"SaveConfig", []interface{}{123, "m", 10, true, false, true}},
		{"SaveConfig", []interface{}{"url", 123, 10, true, false, true}},
		{"SaveConfig", []interface{}{"url", "m", "bad-float", true, false, true}},
		{"SaveConfig", []interface{}{"url", "m", 10, "bad-bool", false, true}},
		{"SaveConfig", []interface{}{"url", "m", 10, true, "bad-bool", true}},
		{"SaveConfig", []interface{}{"url", "m", 10, true, false, "bad-bool"}},
		{"SaveNotifications", []interface{}{"bad-bool"}},
		{"VerifyPythonCandidate", []interface{}{123, false}},
		{"VerifyPythonCandidate", []interface{}{"py", "bad-bool"}},
		{"SavePythonBin", []interface{}{123, false}},
		{"SavePythonBin", []interface{}{"py", "bad-bool"}},
		{"GetDockerLogs", []interface{}{"bad-int"}},
		{"GeneratePR", []interface{}{123, "ok"}},
		{"GeneratePR", []interface{}{"dev", 123}},
		{"CreatePR", []interface{}{"not-an-object"}},
		{"GeneratePRReview", []interface{}{"not-an-object"}},
		{"PublishPRReview", []interface{}{"bad-int", "comment", "ok"}},
		{"PublishPRReview", []interface{}{154, 123, "ok"}},
		{"PublishPRReview", []interface{}{154, "comment", 123}},
		{"SaveLLMKeyConfig", []interface{}{123, "m", "url"}},
		{"SaveLLMKeyConfig", []interface{}{"sk-test", 123, "url"}},
		{"SaveLLMKeyConfig", []interface{}{"sk-test", "m", 123}},
	}

	for _, tc := range badArgCalls {
		rec := callRPC(t, handler, tc.method, tc.args)
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("méthode %s avec mauvais args %v : attendu 500, obtenu %d", tc.method, tc.args, rec.Code)
		}
	}

	// Vérifie aussi les appels nominaux RPC SaveLLMKeyConfig / SetOllamaProvider
	tmpRoot := t.TempDir()
	apiApp := NewApp(tmpRoot, tmpRoot, true, false, false, true)
	apiHandler := buildHTTPHandler(apiApp, nil)
	if rec := callRPC(t, apiHandler, "SaveLLMKeyConfig", []interface{}{"sk-proj-rpc-test", "", ""}); rec.Code != http.StatusOK {
		t.Errorf("SaveLLMKeyConfig RPC nominal : attendu 200, obtenu %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := callRPC(t, apiHandler, "SetOllamaProvider", []interface{}{}); rec.Code != http.StatusOK {
		t.Errorf("SetOllamaProvider RPC nominal : attendu 200, obtenu %d (%s)", rec.Code, rec.Body.String())
	}
}
