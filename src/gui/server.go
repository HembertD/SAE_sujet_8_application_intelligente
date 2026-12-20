package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"gitelligence-bridge/models"
	"gitelligence-bridge/notifications"
)

type rpcRequest struct {
	Args []json.RawMessage `json:"args"`
}

type rpcResponse struct {
	Result interface{} `json:"result,omitempty"`
	Error  string      `json:"error,omitempty"`
}

// runHTTPServer expose le frontend compilé et les méthodes App via HTTP pour les tests E2E Playwright.
func runHTTPServer(app *App, embeddedAssets embed.FS, listenAddr string) error {
	useNoopNotificationSender()
	app.startup(context.Background())

	distFS, err := fs.Sub(embeddedAssets, "frontend/dist")
	if err != nil {
		return fmt.Errorf("assets frontend/dist introuvables : %w", err)
	}

	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return fmt.Errorf("impossible d'écouter sur %s : %w", listenAddr, err)
	}

	handler := buildHTTPHandler(app, distFS)
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	// Signal lisible par le harnais Playwright dès l'ouverture du socket d'écoute.
	fmt.Printf("LISTENING http://%s\n", ln.Addr().String())
	_ = os.Stdout.Sync()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigCh
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()

	err = srv.Serve(ln)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func useNoopNotificationSender() {
	notifications.SetNotifySender(func(string, string, any) error {
		return nil
	})
}

// isAllowedLocalHost vérifie que l'hôte HTTP correspond exclusivement à une adresse loopback locale
// afin de prévenir les attaques par DNS rebinding sur le serveur --serve.
func isAllowedLocalHost(hostHeader string) bool {
	if hostHeader == "" {
		return true
	}
	host := hostHeader
	if h, _, err := net.SplitHostPort(hostHeader); err == nil {
		host = h
	}
	host = strings.Trim(strings.ToLower(strings.TrimSpace(host)), "[]")
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

// isAllowedOrigin vérifie que l'en-tête Origin (s'il est présent) provient d'une origine loopback locale.
func isAllowedOrigin(originHeader string) bool {
	if strings.TrimSpace(originHeader) == "" {
		return true
	}
	u, err := url.Parse(originHeader)
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	return isAllowedLocalHost(u.Host)
}

// buildHTTPHandler construit le routeur HTTP servant les assets statiques et les appels JSON vers App.
func buildHTTPHandler(app *App, distFS fs.FS) http.Handler {
	mux := http.NewServeMux()
	fileServer := http.FileServer(http.FS(distFS))

	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "ok",
			"repo":   app.GetTargetRepo(),
		})
	})

	// Flux Server-Sent Events (SSE) pour diffuser la progression LLM temps réel en mode --serve.
	mux.HandleFunc("/api/events", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming SSE non supporté", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		ch, unsubscribe := app.subscribeProgress()
		defer unsubscribe()

		_, _ = fmt.Fprint(w, ": connected\n\n")
		flusher.Flush()

		for {
			select {
			case <-r.Context().Done():
				return
			case ev, open := <-ch:
				if !open {
					return
				}
				data, err := json.Marshal(ev)
				if err != nil {
					continue
				}
				_, _ = fmt.Fprintf(w, "event: generation:progress\ndata: %s\n\n", data)
				flusher.Flush()
			}
		}
	})

	mux.HandleFunc("/api/call/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, rpcResponse{Error: "méthode HTTP POST requise"})
			return
		}
		mediaType, _, errCT := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if errCT != nil || !strings.EqualFold(mediaType, "application/json") {
			writeJSON(w, http.StatusUnsupportedMediaType, rpcResponse{Error: "en-tête Content-Type: application/json requis"})
			return
		}
		method := strings.TrimPrefix(r.URL.Path, "/api/call/")
		if method == "" || strings.Contains(method, "/") {
			writeJSON(w, http.StatusNotFound, rpcResponse{Error: fmt.Sprintf("méthode inconnue : %q", method)})
			return
		}

		var req rpcRequest
		if r.Body != nil {
			dec := json.NewDecoder(r.Body)
			if err := dec.Decode(&req); err != nil && !errors.Is(err, fs.ErrClosed) && err.Error() != "EOF" {
				writeJSON(w, http.StatusBadRequest, rpcResponse{Error: fmt.Sprintf("JSON invalide : %v", err)})
				return
			}
		}

		result, callErr := dispatchAppCall(app, method, req.Args)
		if callErr != nil {
			writeJSON(w, http.StatusInternalServerError, rpcResponse{Error: callErr.Error()})
			return
		}
		writeJSON(w, http.StatusOK, rpcResponse{Result: result})
	})

	mux.Handle("/", fileServer)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isAllowedLocalHost(r.Host) {
			writeJSON(w, http.StatusForbidden, rpcResponse{Error: "en-tête Host non autorisé (accès local uniquement)"})
			return
		}
		if !isAllowedOrigin(r.Header.Get("Origin")) {
			writeJSON(w, http.StatusForbidden, rpcResponse{Error: "origine HTTP non autorisée (accès local uniquement)"})
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func decodeArg[T any](args []json.RawMessage, index int) (T, error) {
	var zero T
	if index >= len(args) {
		return zero, nil
	}
	if err := json.Unmarshal(args[index], &zero); err != nil {
		return zero, fmt.Errorf("argument %d invalide : %w", index, err)
	}
	return zero, nil
}

func dispatchAppCall(app *App, method string, args []json.RawMessage) (interface{}, error) {
	switch method {
	case "ChooseDirectory":
		return app.ChooseDirectory()
	case "SetTargetRepo":
		repoPath, err := decodeArg[string](args, 0)
		if err != nil {
			return nil, err
		}
		return app.SetTargetRepo(repoPath)
	case "GetTargetRepo":
		return app.GetTargetRepo(), nil
	case "GetAppRoot":
		return app.GetAppRoot(), nil
	case "IsDevMode":
		return app.IsDevMode(), nil
	case "GetRepoStatus":
		return app.GetRepoStatus()
	case "GetDiff":
		return app.GetDiff()
	case "StageAll":
		return app.StageAll()
	case "CancelGeneration":
		return app.CancelGeneration(), nil
	case "GenerateCommit":
		feedback, err := decodeArg[string](args, 0)
		if err != nil {
			return nil, err
		}
		return app.GenerateCommit(feedback)
	case "ImposeCommitType":
		chosenType, err := decodeArg[string](args, 0)
		if err != nil {
			return nil, err
		}
		comment, err := decodeArg[string](args, 1)
		if err != nil {
			return nil, err
		}
		return app.ImposeCommitType(chosenType, comment)
	case "ApplyCommit":
		msg, err := decodeArg[string](args, 0)
		if err != nil {
			return nil, err
		}
		return app.ApplyCommit(msg)
	case "Push":
		return app.Push()
	case "GetReleaseNotes":
		fromTag, err := decodeArg[string](args, 0)
		if err != nil {
			return nil, err
		}
		toTag, err := decodeArg[string](args, 1)
		if err != nil {
			return nil, err
		}
		return app.GetReleaseNotes(fromTag, toTag)
	case "GetRecentCommits":
		limit, err := decodeArg[int](args, 0)
		if err != nil {
			return nil, err
		}
		return app.GetRecentCommits(limit)
	case "SaveReleaseNotesMarkdown":
		filename, err := decodeArg[string](args, 0)
		if err != nil {
			return nil, err
		}
		content, err := decodeArg[string](args, 1)
		if err != nil {
			return nil, err
		}
		return nil, app.SaveReleaseNotesMarkdown(filename, content)
	case "ListBranches":
		return app.ListBranches()
	case "AnalyzeIntegration":
		target, err := decodeArg[string](args, 0)
		if err != nil {
			return nil, err
		}
		return app.AnalyzeIntegration(target)
	case "Integrate":
		target, err := decodeArg[string](args, 0)
		if err != nil {
			return nil, err
		}
		strategy, err := decodeArg[string](args, 1)
		if err != nil {
			return nil, err
		}
		return app.Integrate(target, strategy)
	case "RunMergeQuickFix":
		action, err := decodeArg[string](args, 0)
		if err != nil {
			return nil, err
		}
		target, err := decodeArg[string](args, 1)
		if err != nil {
			return nil, err
		}
		return app.RunMergeQuickFix(action, target)
	case "GetSprintReport":
		sprintNumber, err := decodeArg[int](args, 0)
		if err != nil {
			return nil, err
		}
		since, err := decodeArg[string](args, 1)
		if err != nil {
			return nil, err
		}
		until, err := decodeArg[string](args, 2)
		if err != nil {
			return nil, err
		}
		return app.GetSprintReport(sprintNumber, since, until)
	case "SaveSprintReportMarkdown":
		sprintNumber, err := decodeArg[int](args, 0)
		if err != nil {
			return nil, err
		}
		content, err := decodeArg[string](args, 1)
		if err != nil {
			return nil, err
		}
		return nil, app.SaveSprintReportMarkdown(sprintNumber, content)
	case "ListConflicts":
		return app.ListConflicts()
	case "GetConflictFilePreview":
		filePath, err := decodeArg[string](args, 0)
		if err != nil {
			return nil, err
		}
		return app.GetConflictFilePreview(filePath)
	case "ResolveConflict":
		filePath, err := decodeArg[string](args, 0)
		if err != nil {
			return nil, err
		}
		return app.ResolveConflict(filePath)
	case "ApplyConflictResolution":
		filePath, err := decodeArg[string](args, 0)
		if err != nil {
			return nil, err
		}
		resolvedContent, err := decodeArg[string](args, 1)
		if err != nil {
			return nil, err
		}
		return app.ApplyConflictResolution(filePath, resolvedContent)
	case "TakeSide":
		filePath, err := decodeArg[string](args, 0)
		if err != nil {
			return nil, err
		}
		side, err := decodeArg[string](args, 1)
		if err != nil {
			return nil, err
		}
		return app.TakeSide(filePath, side)
	case "AbortOperation":
		return app.AbortOperation()
	case "GetGenerationProgress":
		return app.GetGenerationProgress(), nil
	case "GetConfig":
		return app.GetConfig()
	case "SaveConfig":
		baseURL, err := decodeArg[string](args, 0)
		if err != nil {
			return nil, err
		}
		model, err := decodeArg[string](args, 1)
		if err != nil {
			return nil, err
		}
		timeout, err := decodeArg[float64](args, 2)
		if err != nil {
			return nil, err
		}
		mockInterface, err := decodeArg[bool](args, 3)
		if err != nil {
			return nil, err
		}
		dockerLLM, err := decodeArg[bool](args, 4)
		if err != nil {
			return nil, err
		}
		mockAI, err := decodeArg[bool](args, 5)
		if err != nil {
			return nil, err
		}
		return app.SaveConfig(baseURL, model, timeout, mockInterface, dockerLLM, mockAI)
	case "SaveLLMKeyConfig":
		apiKey, err := decodeArg[string](args, 0)
		if err != nil {
			return nil, err
		}
		model, err := decodeArg[string](args, 1)
		if err != nil {
			return nil, err
		}
		baseURL, err := decodeArg[string](args, 2)
		if err != nil {
			return nil, err
		}
		return app.SaveLLMKeyConfig(apiKey, model, baseURL)
	case "SetOllamaProvider":
		return app.SetOllamaProvider()
	case "SaveNotifications":
		enabled, err := decodeArg[bool](args, 0)
		if err != nil {
			return nil, err
		}
		return app.SaveNotifications(enabled)
	case "VerifyPythonEnvironment":
		return app.VerifyPythonEnvironment()
	case "VerifyPythonCandidate":
		cand, err := decodeArg[string](args, 0)
		if err != nil {
			return nil, err
		}
		isAuto, err := decodeArg[bool](args, 1)
		if err != nil {
			return nil, err
		}
		return app.VerifyPythonCandidate(cand, isAuto)
	case "SavePythonBin":
		cand, err := decodeArg[string](args, 0)
		if err != nil {
			return nil, err
		}
		isAuto, err := decodeArg[bool](args, 1)
		if err != nil {
			return nil, err
		}
		return app.SavePythonBin(cand, isAuto)
	case "PingOllama":
		return app.PingOllama()
	case "DockerOllamaStatus":
		return app.DockerOllamaStatus()
	case "StartDockerOllama":
		return app.StartDockerOllama()
	case "StopDockerOllama":
		return app.StopDockerOllama()
	case "StopDockerOllamaWithVolumes":
		removeVolumes, err := decodeArg[bool](args, 0)
		if err != nil {
			return nil, err
		}
		return app.StopDockerOllamaWithVolumes(removeVolumes)
	case "RestartDockerOllama":
		return app.RestartDockerOllama()
	case "GetDockerLogs":
		tailLines, err := decodeArg[int](args, 0)
		if err != nil {
			return nil, err
		}
		return app.GetDockerLogs(tailLines)
	case "ListPRBranches":
		return app.ListPRBranches()
	case "GeneratePR":
		baseBranch, err := decodeArg[string](args, 0)
		if err != nil {
			return nil, err
		}
		feedback, err := decodeArg[string](args, 1)
		if err != nil {
			return nil, err
		}
		return app.GeneratePR(baseBranch, feedback)
	case "CreatePR":
		req, err := decodeArg[models.CreatePRRequest](args, 0)
		if err != nil {
			return nil, err
		}
		return app.CreatePR(req)
	case "ListReviewTargets":
		return app.ListReviewTargets()
	case "GeneratePRReview":
		opts, err := decodeArg[models.PRReviewOptions](args, 0)
		if err != nil {
			return nil, err
		}
		return app.GeneratePRReview(opts)
	case "PublishPRReview":
		prNumber, err := decodeArg[int](args, 0)
		if err != nil {
			return nil, err
		}
		verdict, err := decodeArg[string](args, 1)
		if err != nil {
			return nil, err
		}
		body, err := decodeArg[string](args, 2)
		if err != nil {
			return nil, err
		}
		return app.PublishPRReview(prNumber, verdict, body)
	case "GetSystemSpecs":
		return app.GetSystemSpecs(), nil
	default:
		return nil, fmt.Errorf("méthode App inconnue : %s", method)
	}
}
