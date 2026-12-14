package ui

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"gitelligence-bridge/models"
)

const defaultProgressWidth = 72

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// LiveProgress affiche en temps réel l'avancement de l'inférence LLM
// (chronomètre continu, consommation de tokens, débit et phase active)
// via une goroutine dédiée et des channels Go.
type LiveProgress struct {
	title      string
	width      int
	progressCh chan models.GenerationProgress
	stopCh     chan struct{}
	doneCh     chan struct{}
	stopOnce   sync.Once
	startOnce  sync.Once
	startTime  time.Time
	isTTY      bool

	ctx    context.Context
	cancel context.CancelFunc
}

// NewLiveProgress initialise un afficheur de progression temps réel pour l'inférence IA.
func NewLiveProgress(title string) *LiveProgress {
	ctx, cancel := context.WithCancel(context.Background())
	return &LiveProgress{
		title:      title,
		width:      defaultProgressWidth,
		progressCh: make(chan models.GenerationProgress, 64),
		stopCh:     make(chan struct{}),
		doneCh:     make(chan struct{}),
		isTTY:      isTerminalStdout(),
		ctx:        ctx,
		cancel:     cancel,
	}
}

// Context renvoie le contexte annulable de la génération, à transmettre au
// backend via bridge.CancellableClient.
func (lp *LiveProgress) Context() context.Context { return lp.ctx }

// Cancelled indique si l'utilisateur a interrompu la génération.
func (lp *LiveProgress) Cancelled() bool {
	select {
	case <-lp.ctx.Done():
		return true
	default:
		return false
	}
}

// Cancel interrompt immédiatement la génération en cours.
func (lp *LiveProgress) Cancel() { lp.cancel() }

// CancelActiveGeneration annule la génération en cours, s'il y en a une.
func CancelActiveGeneration() bool {
	activeProgress.Lock()
	current := activeProgress.current
	activeProgress.Unlock()
	if current == nil {
		return false
	}
	current.cancel()
	return true
}

// activeProgress est le panneau de génération courant, utilisé par le
// gestionnaire SIGINT pour annuler l'inférence sans tuer le CLI.
var activeProgress struct {
	sync.Mutex
	current *LiveProgress
}

var installSignalOnce sync.Once

// watchCancel installe un gestionnaire SIGINT/SIGTERM qui annule la génération
// en cours au lieu de terminer brutalement le CLI. Les touches 'q'/'Esc' sont
// gérées par le sélecteur de menu ; pendant la génération, Ctrl+C suffit.
func (lp *LiveProgress) watchCancel() {
	installSignalOnce.Do(func() {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
		go func() {
			for range ch {
				activeProgress.Lock()
				current := activeProgress.current
				activeProgress.Unlock()
				if current != nil {
					current.cancel()
				}
			}
		}()
	})
	activeProgress.Lock()
	activeProgress.current = lp
	activeProgress.Unlock()
}

func isTerminalStdout() bool {
	info, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}

// Start lance la goroutine de rendu temps réel pilotée par un Ticker à 80ms.
func (lp *LiveProgress) Start() {
	lp.startOnce.Do(func() {
		lp.startTime = time.Now()

		if !lp.isTTY {
			fmt.Printf("  %s %s...\n", Cyan+"✦"+Reset, lp.title)
		} else {
			fmt.Print(HideCursor)
		}

		go lp.runLoop()
		go lp.watchCancel()
	})
}

func (lp *LiveProgress) runLoop() {
	defer close(lp.doneCh)
	if lp.isTTY {
		defer fmt.Print(ShowCursor)
	}

	ticker := time.NewTicker(80 * time.Millisecond)
	defer ticker.Stop()

	state := models.GenerationProgress{
		Phase: "prompt",
	}
	frameIdx := 0
	linesDrawn := 0

	if lp.isTTY {
		lines := RenderProgressLines(lp.title, state, 0, frameIdx, lp.width)
		linesDrawn = drawProgressBlock(lines, 0)
	}

	for {
		select {
		case <-lp.stopCh:
			if lp.isTTY && linesDrawn > 0 {
				clearProgressBlock(linesDrawn)
			}
			return

		case prog := <-lp.progressCh:
			state = prog
			if lp.isTTY {
				elapsed := time.Since(lp.startTime)
				lines := RenderProgressLines(lp.title, state, elapsed, frameIdx, lp.width)
				linesDrawn = drawProgressBlock(lines, linesDrawn)
			}

		case <-ticker.C:
			frameIdx++
			if lp.isTTY {
				elapsed := time.Since(lp.startTime)
				lines := RenderProgressLines(lp.title, state, elapsed, frameIdx, lp.width)
				linesDrawn = drawProgressBlock(lines, linesDrawn)
			}
		}
	}
}

// Update transmet de façon non-bloquante un événement de progression à la goroutine de rendu.
func (lp *LiveProgress) Update(prog models.GenerationProgress) {
	select {
	case <-lp.stopCh:
		return
	default:
	}

	select {
	case lp.progressCh <- prog:
	default:
		// En cas de rafale de tokens, on remplace l'événement le plus ancien non lu
		// pour garder la donnée la plus fraîche sans bloquer le pont Python.
		select {
		case <-lp.progressCh:
		default:
		}
		select {
		case lp.progressCh <- prog:
		default:
		}
	}
}

// Stop arrête proprement l'animation et efface le panneau temporaire.
func (lp *LiveProgress) Stop() {
	activeProgress.Lock()
	if activeProgress.current == lp {
		activeProgress.current = nil
	}
	activeProgress.Unlock()
	lp.stopOnce.Do(func() {
		close(lp.stopCh)
		lp.cancel()
	})
	<-lp.doneCh
}

func drawProgressBlock(lines []string, prevLines int) int {
	if prevLines > 0 {
		fmt.Printf("\r\033[%dA", prevLines)
	}
	for _, line := range lines {
		fmt.Print("\r" + line + "\033[K\n")
	}
	return len(lines)
}

func clearProgressBlock(linesDrawn int) {
	if linesDrawn <= 0 {
		return
	}
	fmt.Printf("\r\033[%dA\033[J", linesDrawn)
}

// FormatDurationSeconds formate une durée en secondes lisibles (ex: "04.2s" ou "1m 04.2s").
func FormatDurationSeconds(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	totalSec := d.Seconds()
	if totalSec >= 60 {
		mins := int(totalSec) / 60
		rem := totalSec - float64(mins*60)
		return fmt.Sprintf("%dm %04.1fs", mins, rem)
	}
	return fmt.Sprintf("%04.1fs", totalSec)
}

// FormatDurationMs formate une durée exprimée en millisecondes (ex: "1.42s" ou "1m 12.4s").
func FormatDurationMs(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	if ms < 1000 {
		return fmt.Sprintf("%dms", ms)
	}
	sec := float64(ms) / 1000.0
	if sec >= 60 {
		mins := int(sec) / 60
		rem := sec - float64(mins*60)
		return fmt.Sprintf("%dm %.1fs", mins, rem)
	}
	return fmt.Sprintf("%.2fs", sec)
}

func truncateRunes(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	if maxRunes <= 3 {
		return string(runes[:maxRunes])
	}
	return string(runes[:maxRunes-3]) + "..."
}

func phaseLabel(prog models.GenerationProgress) string {
	attemptSuffix := ""
	if prog.Attempt > 1 {
		attemptSuffix = fmt.Sprintf(" (essai %d)", prog.Attempt)
	}

	switch prog.Phase {
	case "vision":
		if strings.TrimSpace(prog.Detail) != "" {
			return "Analyse image : " + prog.Detail
		}
		return "Analyse visuelle de l'image..."
	case "thinking":
		return "Réflexion du modèle" + attemptSuffix + "..."
	case "generating":
		return "Rédaction de la réponse" + attemptSuffix + "..."
	case "retry":
		return fmt.Sprintf("Nouvelle tentative%s...", attemptSuffix)
	default:
		if strings.TrimSpace(prog.Detail) != "" {
			return prog.Detail
		}
		return "Analyse du contexte" + attemptSuffix + "..."
	}
}

func phaseGradientColors(phase string) ([3]int, [3]int) {
	switch phase {
	case "thinking":
		// Or chaud -> Crème lumineuse (en harmonie avec l'identité ⚡ Gitelligence et la barre ambre)
		return [3]int{245, 158, 11}, [3]int{254, 240, 175}
	case "generating":
		// Émeraude -> Cyan glacier (signal actif de génération de tokens)
		return [3]int{52, 211, 153}, [3]int{165, 243, 252}
	case "vision":
		// Bleu ciel -> Blanc-Cyan doux
		return [3]int{96, 165, 250}, [3]int{186, 230, 253}
	case "retry":
		// Corail doux -> Or chaud
		return [3]int{251, 113, 133}, [3]int{253, 224, 130}
	default:
		// Cyan -> Bleu glacier lumineux (raccord avec la bordure Cyan du cadre)
		return [3]int{34, 211, 238}, [3]int{196, 246, 255}
	}
}

func renderWaveBar(frameIdx int, phase string, width int) string {
	if width <= 0 {
		return ""
	}
	if frameIdx < 0 {
		frameIdx = 0
	}
	// Le bloc actif couvre [pos-2 .. pos+2] (demi-largeur 2).
	// On fait osciller pos de -3 à width+2 pour qu'il sorte entièrement
	// des deux bords (aucune cellule visible aux demi-tours gauche et droit).
	const blockRadius = 2
	minPos := -(blockRadius + 1)
	maxPos := width + blockRadius
	span := maxPos - minPos
	step := frameIdx % (span * 2)
	pos := minPos + step
	if step > span {
		pos = maxPos - (step - span)
	}

	cPrimary, _ := phaseGradientColors(phase)

	var sb strings.Builder
	sb.WriteString(Dim + "[" + Reset)
	for i := 0; i < width; i++ {
		dist := i - pos
		if dist < 0 {
			dist = -dist
		}
		switch {
		case dist <= 1:
			sb.WriteString(Rgb(cPrimary[0], cPrimary[1], cPrimary[2], "▓"))
		case dist == 2:
			sb.WriteString(Rgb(cPrimary[0]/2+40, cPrimary[1]/2+40, cPrimary[2]/2+40, "▒"))
		default:
			sb.WriteString(Gray + "░" + Reset)
		}
	}
	sb.WriteString(Dim + "]" + Reset)
	return sb.String()
}

// RenderProgressLines génère les lignes formatées du panneau de progression temps réel.
func RenderProgressLines(
	title string,
	prog models.GenerationProgress,
	elapsed time.Duration,
	frameIdx int,
	width int,
) []string {
	if width < 56 {
		width = defaultProgressWidth
	}
	innerWidth := width - 4

	headerText := "✦ " + strings.TrimSpace(title)
	if prog.Model != "" {
		headerText += " • " + prog.Model
	}
	headerText = truncateRunes(headerText, width-6)
	c1, c2 := phaseGradientColors(prog.Phase)
	styledHeader := " " + Bold + ShimmerGradient(headerText, c1, c2, float64(frameIdx)*0.22) + " "
	topBarLen := width - 3 - VisualLen(styledHeader)
	if topBarLen < 0 {
		topBarLen = 0
	}
	topBorder := Cyan + "╭─" + Reset + styledHeader + Cyan + strings.Repeat("─", topBarLen) + "╮" + Reset

	frame := spinnerFrames[frameIdx%len(spinnerFrames)]
	bar := renderWaveBar(frameIdx, prog.Phase, 14)
	barVisLen := VisualLen(bar)
	maxLabelLen := innerWidth - barVisLen - 4
	label := truncateRunes(phaseLabel(prog), maxLabelLen)
	leftPhase := fmt.Sprintf("%s%s%s %s%s%s", Cyan+Bold, frame, Reset, Bold+White, label, Reset)
	leftPhasePadded := PadRight(leftPhase, innerWidth-barVisLen)
	line1 := fmt.Sprintf("%s│%s %s%s %s│%s", Cyan, Reset, leftPhasePadded, bar, Cyan, Reset)

	// Ligne 2 : Chronomètre temps réel + débit de génération
	effectiveElapsed := elapsed
	if effectiveElapsed <= 0 && prog.ElapsedMs > 0 {
		effectiveElapsed = time.Duration(prog.ElapsedMs) * time.Millisecond
	}
	timeVal := Bold + Cyan + FormatDurationSeconds(effectiveElapsed) + Reset

	speedVal := Dim + "--.- tok/s" + Reset
	if prog.TokensPerSecond > 0 {
		speedVal = Bold + Green + fmt.Sprintf("%.1f tok/s", prog.TokensPerSecond) + Reset
	}

	splitDetail := ""
	if prog.ThinkingTokens > 0 && prog.OutputTokens > 0 {
		candidate := fmt.Sprintf("  %s│%s %sRéfl:%d Sort:%d%s", Dim, Reset, Dim, prog.ThinkingTokens, prog.OutputTokens, Reset)
		baseLen := VisualLen(fmt.Sprintf("◔ Temps : %s  │  ▸ Débit : %s", timeVal, speedVal))
		if baseLen+VisualLen(candidate) <= innerWidth {
			splitDetail = candidate
		}
	} else if prog.ThinkingTokens > 0 {
		candidate := fmt.Sprintf("  %s│%s %sRéfl: %d tok%s", Dim, Reset, Yellow, prog.ThinkingTokens, Reset)
		baseLen := VisualLen(fmt.Sprintf("◔ Temps : %s  │  ▸ Débit : %s", timeVal, speedVal))
		if baseLen+VisualLen(candidate) <= innerWidth {
			splitDetail = candidate
		}
	}

	row2 := fmt.Sprintf("◔ Temps : %s  %s│%s  ▸ Débit : %s%s", timeVal, Dim, Reset, speedVal, splitDetail)
	line2 := fmt.Sprintf("%s│%s %s %s│%s", Cyan, Reset, PadRight(row2, innerWidth), Cyan, Reset)

	// Ligne 3 : Compteur de tokens (générés / prompt / total)
	promptPrefix := ""
	promptColor := Green + Bold
	if prog.PromptEstimated {
		promptPrefix = "~"
		promptColor = Yellow + Bold
	}
	promptStr := Dim + "0" + Reset
	if prog.PromptTokens > 0 {
		promptStr = fmt.Sprintf("%s%s%d%s", promptColor, promptPrefix, prog.PromptTokens, Reset)
	}

	compStr := Dim + "0" + Reset
	if prog.CompletionTokens > 0 {
		compStr = fmt.Sprintf("%s%d%s", Green+Bold, prog.CompletionTokens, Reset)
	}

	totalStr := Dim + "0" + Reset
	if prog.TotalTokens > 0 {
		totalStr = fmt.Sprintf("%s%s%d%s", Cyan+Bold, promptPrefix, prog.TotalTokens, Reset)
	}

	row3 := fmt.Sprintf("◈ Tokens : %s gén.  %s│%s  ↑ Prompt : %s  %s│%s  Σ Total : %s",
		compStr, Dim, Reset, promptStr, Dim, Reset, totalStr)
	line3 := fmt.Sprintf("%s│%s %s %s│%s", Cyan, Reset, PadRight(row3, innerWidth), Cyan, Reset)

	bottomBorder := Cyan + "╰" + strings.Repeat("─", width-2) + "╯" + Reset

	return []string{topBorder, line1, line2, line3, bottomBorder}
}
