# Panneau de Progression Temps Réel (Tokens & Durée)

Fichier source associé : src/cli/ui/progress.go

## Description

Ce module gère l'affichage temps réel pendant la génération IA (messages de commit et release notes) à l'aide des primitives concurrentes de Go (goroutines, channels bufferisés, `time.NewTicker` à 80 ms et `select`).

## Responsabilités

- animer un panneau TrueColor (`RenderProgressLines`) sans scintillement via réécriture ANSI en place (`\r\033[<n>A`) en mode terminal interactif (`isTerminalStdout`) ;
- afficher en continu le chronomètre (`FormatDurationSeconds`) même avant la réception du premier token ;
- afficher au fil de l'eau les compteurs transmis par le backend (`prompt_tokens`, `completion_tokens`, `total_tokens`, ventilation réflexion/sortie et débit en `tok/s`), en signalant par `~` les tokens d'entrée encore estimés avant confirmation finale d'Ollama ;
- animer le titre avec `ShimmerGradient` (palette harmonisée avec la phase courante : cyan/glacier, or/crème, émeraude/cyan, bleu ciel ou corail/or) et une barre d'activité TrueColor coordonnée (`vision`, `prompt`, `thinking`, `generating`, `retry`) ;
- consommer les événements via un channel non-bloquant (`Update`) et garantir un arrêt idempotent et sans fuite (`Stop`, `sync.Once`) en effaçant proprement le panneau temporaire.

## Fonctions exposées

- `NewLiveProgress(title)` : initialise l'afficheur temps réel.
- `LiveProgress.Start()` : démarre la goroutine d'animation et de lecture du channel.
- `LiveProgress.Update(prog)` : pousse un événement `models.GenerationProgress` sans bloquer le pont Python.
- `LiveProgress.Stop()` : arrête proprement la goroutine et nettoie le panneau.
- `RenderProgressLines(...)` : fonction pure construisant les 5 lignes du panneau (testable sans PTY).
- `FormatDurationSeconds(d)` / `FormatDurationMs(ms)` : formatage lisible des durées (`ms`, `s`, `m s`).
