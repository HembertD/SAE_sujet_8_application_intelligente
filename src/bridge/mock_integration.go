package bridge

import (
	"fmt"
	"time"

	"gitelligence-bridge/models"
)

// Simulation de l'intégration de branches (#135) pour le mode --mockInterface.
// La branche courante simulée est « interface-cli » (voir GetRepoStatus).

// mockBranchGap décrit l'écart simulé entre la branche courante et une cible :
// ahead = commits propres à la branche courante, behind = commits à intégrer.
type mockBranchGap struct{ ahead, behind int }

var mockBranchGaps = map[string]mockBranchGap{
	"main":          {ahead: 4, behind: 0}, // déjà intégrée
	"dev":           {ahead: 4, behind: 3}, // merge sans conflit
	"feature/oauth": {ahead: 4, behind: 2}, // merge ou rebase en conflit
	"origin/main":   {ahead: 0, behind: 2}, // avance rapide
}

// ListBranches renvoie les branches simulées.
func (m *MockClient) ListBranches() (*models.BranchListResponse, error) {
	if m.CustomError != nil {
		return nil, m.CustomError
	}
	return &models.BranchListResponse{
		Success: true,
		Current: "interface-cli",
		Local:   []string{"dev", "feature/oauth", "interface-cli", "main"},
		Remote:  []string{"origin/main"},
	}, nil
}

func (m *MockClient) mockOperationInProgress() bool {
	return m.conflictsLoaded && m.conflictOperation != "" && m.conflictOperation != "none"
}

// AnalyzeIntegration simule l'analyse d'une intégration, sans rien modifier.
func (m *MockClient) AnalyzeIntegration(target string) (*models.IntegrationAnalysis, error) {
	if m.CustomError != nil {
		return nil, m.CustomError
	}
	m.sleep(200 * time.Millisecond)
	res := &models.IntegrationAnalysis{Success: true, CurrentBranch: "interface-cli", Target: target, CurrentPublished: true}
	gap, known := mockBranchGaps[target]
	switch {
	case m.mockOperationInProgress():
		res.Blockers = append(res.Blockers, fmt.Sprintf("Un %s est déjà en cours : terminez-le ou annulez-le d'abord.", m.conflictOperation))
	case target == res.CurrentBranch:
		res.Blockers = append(res.Blockers, "La branche à intégrer est la branche courante.")
	case !known:
		res.Blockers = append(res.Blockers, fmt.Sprintf("La branche '%s' n'existe pas.", target))
	}
	res.Ahead, res.Behind = gap.ahead, gap.behind
	switch {
	case len(res.Blockers) > 0:
		res.Recommended, res.Reason = "none", "Intégration impossible tant que les blocages ne sont pas levés."
	case gap.behind == 0:
		res.Recommended, res.Reason = "none", fmt.Sprintf("La branche '%s' contient déjà tous les commits de '%s'.", res.CurrentBranch, target)
	case gap.ahead == 0:
		res.CanFastForward = true
		res.Recommended, res.Reason = "merge", "Avance rapide : la branche n'a aucun commit propre, Git la déplace simplement sur la cible."
	default:
		res.Recommended, res.Reason = "merge", fmt.Sprintf("La branche '%s' est déjà publiée : un rebase réécrirait un historique partagé.", res.CurrentBranch)
	}
	return res, nil
}

// Integrate simule le merge / rebase. « feature/oauth » laisse l'opération en
// conflit, ce qui alimente l'écran de résolution des conflits simulé.
func (m *MockClient) Integrate(target, strategy string) (*models.IntegrationResult, error) {
	if m.CustomError != nil {
		return nil, m.CustomError
	}
	if strategy != "merge" && strategy != "rebase" {
		return nil, fmt.Errorf("stratégie inconnue : %q (attendu : merge ou rebase)", strategy)
	}
	analysis, _ := m.AnalyzeIntegration(target)
	if len(analysis.Blockers) > 0 {
		return &models.IntegrationResult{Success: false, Error: analysis.Blockers[0]}, fmt.Errorf("%s", analysis.Blockers[0])
	}
	m.sleep(400 * time.Millisecond)
	res := &models.IntegrationResult{Success: true, Strategy: strategy}
	switch {
	case analysis.Behind == 0:
		res.Status, res.Message = "up_to_date", fmt.Sprintf("Rien à intégrer : la branche contient déjà '%s' (simulation).", target)
	case target == "feature/oauth":
		m.conflictsLoaded = true
		m.conflictOperation = strategy
		m.conflictFiles = []models.ConflictFile{
			{Path: "src/auth/login.py", ConflictType: "both_modified", ResolutionSupported: true, SectionCount: 1},
		}
		if strategy == "merge" {
			m.conflictFiles = append(m.conflictFiles,
				models.ConflictFile{Path: "assets/logo.png", ConflictType: "both_modified", IsBinary: true, Reason: "fichier binaire"})
		}
		res.Status, res.ConflictCount = "conflicts", len(m.conflictFiles)
		res.Message = fmt.Sprintf("%d fichier(s) en conflit : le %s est en pause en attendant leur résolution (simulation).", res.ConflictCount, strategy)
	default:
		res.Status, res.Sha, res.FastForward = "done", "3c1d2e4", analysis.CanFastForward && strategy == "merge"
		res.Message = fmt.Sprintf("Intégration de '%s' terminée (simulation).", target)
	}
	return res, nil
}

// ContinueRebase simule la poursuite du rebase une fois ses conflits résolus.
func (m *MockClient) ContinueRebase() (*models.IntegrationResult, error) {
	if m.CustomError != nil {
		return nil, m.CustomError
	}
	if !m.conflictsLoaded || m.conflictOperation != "rebase" {
		return &models.IntegrationResult{Success: false, Error: "Aucun rebase en cours à poursuivre."}, fmt.Errorf("aucun rebase en cours à poursuivre")
	}
	if len(m.conflictFiles) > 0 {
		msg := fmt.Sprintf("%d fichier(s) encore en conflit : résolvez-les avant de continuer", len(m.conflictFiles))
		return &models.IntegrationResult{Success: false, Error: msg}, fmt.Errorf("%s", msg)
	}
	m.conflictOperation = "none"
	return &models.IntegrationResult{Success: true, Strategy: "rebase", Status: "done", Sha: "5b8c0d1",
		Message: "Rebase terminé (simulation)."}, nil
}
