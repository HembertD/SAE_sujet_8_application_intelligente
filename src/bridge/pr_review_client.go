package bridge

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"gitelligence-bridge/models"
)

// ListReviewTargets demande au backend les PR ouvertes et les branches disponibles.
func (p *PythonClient) ListReviewTargets() (*models.ReviewTargetsResponse, error) {
	var res models.ReviewTargetsResponse
	if err := p.runDecoded(&res, "--action", "list-review-targets"); err != nil {
		return nil, err
	}
	if !res.Success {
		return &res, backendRefusal(res.Error)
	}
	return &res, nil
}

// GeneratePRReview lance l'analyse de review sans suivi de progression.
func (p *PythonClient) GeneratePRReview(opts models.PRReviewOptions) (*models.PRReviewResult, error) {
	return p.GeneratePRReviewWithProgress(opts, nil)
}

// GeneratePRReviewWithProgress lance la review et transmet les événements du backend.
func (p *PythonClient) GeneratePRReviewWithProgress(
	opts models.PRReviewOptions,
	onProgress func(models.GenerationProgress),
) (*models.PRReviewResult, error) {
	ctx, done := p.gen.begin()
	defer done()

	args := []string{"--action", "review-pr"}
	if opts.BaseRef != "" {
		args = append(args, "--base", opts.BaseRef)
	}
	if opts.HeadRef != "" {
		args = append(args, "--head", opts.HeadRef)
	}
	if opts.PRNumber > 0 {
		args = append(args, "--pr-number", fmt.Sprintf("%d", opts.PRNumber))
	}
	if opts.RunChecks {
		args = append(args, "--run-checks")
		if checkCmd := strings.TrimSpace(opts.CheckCmd); checkCmd != "" {
			args = append(args, "--check-cmd", checkCmd)
		}
	}
	if opts.UseWorktree {
		args = append(args, "--use-worktree")
	} else {
		args = append(args, "--no-use-worktree")
	}

	var (
		out []byte
		err error
	)
	if onProgress != nil {
		out, err = p.runPythonStreamingCommand(ctx, onProgress, args...)
	} else {
		out, err = p.runPythonCommandContext(ctx, args...)
	}
	if err != nil {
		return nil, err
	}

	var res models.PRReviewResult
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, fmt.Errorf("impossible de décoder le rapport de review : %w", err)
	}
	if !res.Success {
		return &res, backendRefusal(res.Error)
	}
	return &res, nil
}

// PublishPRReview publie le rapport fourni après confirmation côté interface.
func (p *PythonClient) PublishPRReview(prNumber int, verdict, body string) (*models.ActionResult, error) {
	tmp, err := os.CreateTemp("", "gitelligence-pr-review-*.md")
	if err != nil {
		return nil, fmt.Errorf("impossible de créer le fichier temporaire de review : %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := tmp.WriteString(body); err != nil {
		_ = tmp.Close()
		return nil, fmt.Errorf("impossible d'écrire la review temporaire : %w", err)
	}
	if err := tmp.Close(); err != nil {
		return nil, fmt.Errorf("impossible de finaliser la review temporaire : %w", err)
	}

	return p.runActionResult(
		"--action", "publish-pr-review",
		"--pr-number", fmt.Sprintf("%d", prNumber),
		"--verdict", verdict,
		"--body-file", tmpPath,
	)
}
