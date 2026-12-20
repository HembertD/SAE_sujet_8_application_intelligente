package bridge

import (
	"fmt"
	"strings"
	"time"

	"gitelligence-bridge/models"
)

// ListReviewTargets renvoie des PRs et branches simulées en mode mock.
func (m *MockClient) ListReviewTargets() (*models.ReviewTargetsResponse, error) {
	if m.CustomError != nil {
		return nil, m.CustomError
	}
	return &models.ReviewTargetsResponse{
		Success:     true,
		GHAvailable: true,
		PRs: []models.ReviewTargetPR{{
			Number:  121,
			Title:   "feat(pr-review): review assistée de Pull Request",
			HeadRef: "feat/pr-review-121",
			BaseRef: "dev",
			Author:  "MaxenceLAURENCE",
			URL:     "https://github.com/HembertD/SAE_sujet_8_application_intelligente/pull/121",
		}},
		LocalBranches:   []string{"dev", "main", "feat/pr-review-121"},
		RemoteBranches:  []string{"origin/dev", "origin/main"},
		CurrentBranch:   "feat/pr-review-121",
		RecommendedBase: "dev",
	}, nil
}

// GeneratePRReview génère une review simulée sans progression.
func (m *MockClient) GeneratePRReview(opts models.PRReviewOptions) (*models.PRReviewResult, error) {
	return m.GeneratePRReviewWithProgress(opts, nil)
}

// GeneratePRReviewWithProgress génère une review simulée et notifie la progression.
func (m *MockClient) GeneratePRReviewWithProgress(
	opts models.PRReviewOptions,
	onProgress func(models.GenerationProgress),
) (*models.PRReviewResult, error) {
	if m.CustomError != nil {
		return nil, m.CustomError
	}
	ctx, done := m.gen.begin()
	defer done()

	if onProgress != nil {
		onProgress(models.GenerationProgress{
			Event:  "progress",
			Phase:  "prompt",
			Detail: "Analyse simulée du diff…",
			Model:  "mock-ia:latest",
		})
	}
	if err := ctx.Err(); err != nil {
		return nil, ErrGenerationCanceled
	}
	m.sleep(150 * time.Millisecond)
	if err := ctx.Err(); err != nil {
		return nil, ErrGenerationCanceled
	}

	baseRef := opts.BaseRef
	if baseRef == "" {
		baseRef = "dev"
	}
	headRef := opts.HeadRef
	if headRef == "" {
		headRef = "feat/pr-review-121"
	}
	var checkSummary *models.PRReviewCheckSummary
	if opts.RunChecks && strings.TrimSpace(opts.CheckCmd) != "" {
		command := strings.TrimSpace(opts.CheckCmd)
		checkSummary = &models.PRReviewCheckSummary{
			Command: command,
			Passed:  true,
			Output:  "Mode mock : vérifications simulées réussies.",
		}
	}

	summary := fmt.Sprintf("Revue simulée de `%s...%s` : les modifications sont cohérentes.", baseRef, headRef)
	return &models.PRReviewResult{
		Success:        true,
		BaseRef:        baseRef,
		HeadRef:        headRef,
		PRNumber:       opts.PRNumber,
		CommitCount:    3,
		Summary:        summary,
		Positives:      []string{"Architecture claire et contrat Go ↔ Python respecté."},
		BlockingIssues: []string{},
		Suggestions:    []string{"Vérifier la documentation miroir."},
		Verdict:        "approve",
		Markdown:       fmt.Sprintf("# Review de branche (`%s...%s`)\n\n**Verdict :** Approuvé (`approve`)\n\n## Résumé\n%s", baseRef, headRef, summary),
		CheckSummary:   checkSummary,
		Metrics: &models.GenerationMetrics{
			Model:            "mock-ia:latest",
			PromptTokens:     420,
			CompletionTokens: 180,
			TotalTokens:      600,
			DurationMs:       150,
			TokensPerSecond:  1200,
			Attempts:         1,
		},
	}, nil
}

// PublishPRReview simule une publication explicite en mode mock.
func (m *MockClient) PublishPRReview(prNumber int, verdict, body string) (*models.ActionResult, error) {
	if m.CustomError != nil {
		return nil, m.CustomError
	}
	if prNumber <= 0 {
		return nil, fmt.Errorf("numéro de PR invalide : %d", prNumber)
	}
	if verdict != "approve" && verdict != "request-changes" && verdict != "comment" {
		return nil, fmt.Errorf("verdict de review invalide : %q", verdict)
	}
	if strings.TrimSpace(body) == "" {
		return nil, fmt.Errorf("le contenu de la review ne peut pas être vide")
	}
	return &models.ActionResult{
		Success: true,
		Message: fmt.Sprintf("Mode mock : review publiée sur la PR #%d (%s).", prNumber, verdict),
	}, nil
}
