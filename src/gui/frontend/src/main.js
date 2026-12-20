// ==========================================================================
// GITELLIGENCE GUI — LOGIQUE FRONTEND INTERACTIVE (WAILS v2)
// ==========================================================================

let appApi = null;
let currentDiffFiles = [];
let selectedDiffIndex = 0;
let eventListenersInitialized = false;
let rnAllCommits = [];
let rnSelectedStartSha = "";
let rnSelectedEndSha = "";
let dockerPollTimer = null;
let currentConflictFiles = [];
let selectedConflictPath = "";
let currentConflictRawContent = "";
let isDevMode = false;
let lastLoadedConfig = null;
let repoSelectionGeneration = 0;
let mergeSelectedTarget = "";
let mergeSelectedStrategy = "merge";
let mergeCurrentAnalysis = null;
let mergeListenersBound = false;
let activeGenerationCount = 0;

function isGenerationCanceledError(err) {
    const msg = (err?.message || String(err || '')).toLowerCase();
    return msg.includes("annulée par l'utilisateur") || msg.includes('generation canceled') || msg.includes('context canceled');
}

function setCancelButtonsDisabled(disabled) {
    document.querySelectorAll('.btn-cancel-generation').forEach(btn => {
        btn.disabled = disabled;
    });
}

async function cancelActiveGeneration() {
    if (!appApi || typeof appApi.CancelGeneration !== 'function') return;
    setCancelButtonsDisabled(true);
    try {
        const canceled = await appApi.CancelGeneration();
        if (canceled !== false) {
            showToast("Annulation de la génération demandée...", "info");
        }
    } catch (err) {
        showToast(`Impossible d'annuler : ${err?.message || err}`, "error");
    } finally {
        setCancelButtonsDisabled(false);
    }
}

// Initialisation au chargement du DOM ou immédiate si déjà chargé
function boot() {
    initNavigation();
    initThemeAndAccents();
    initEventListeners();
    initWailsConnection();
}

if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', boot);
} else {
    boot();
}

// --------------------------------------------------------------------------
// 1. GESTION DE LA NAVIGATION PAR ONGLETS
// --------------------------------------------------------------------------
function resetScrollPositions(targetView = null) {
    const containers = ['.content-stage', '.main-wrapper', '.app-layout'];
    containers.forEach(selector => {
        const el = document.querySelector(selector);
        if (el) {
            el.scrollTop = 0;
            el.scrollLeft = 0;
        }
    });
    if (targetView) {
        targetView.scrollTop = 0;
        targetView.scrollLeft = 0;
    }
    if (document.documentElement) {
        document.documentElement.scrollTop = 0;
        document.documentElement.scrollLeft = 0;
    }
    if (document.body) {
        document.body.scrollTop = 0;
        document.body.scrollLeft = 0;
    }
    window.scrollTo(0, 0);
}

function initNavigation() {
    const navButtons = document.querySelectorAll('.nav-item');
    const tabViews = document.querySelectorAll('.tab-view');
    const crumbActive = document.getElementById('crumb-active');

    navButtons.forEach(btn => {
        btn.addEventListener('click', () => {
            const tabName = btn.dataset.tab;
            if (!tabName) return;

            const targetView = document.getElementById(`view-${tabName}`);

            // Réinitialise les positions de scroll avant et après bascule pour
            // éviter tout blocage de ScrollableArea sous WebKitGTK
            resetScrollPositions(targetView);

            navButtons.forEach(b => b.classList.remove('active'));
            tabViews.forEach(v => v.classList.remove('active'));

            btn.classList.add('active');
            if (targetView) {
                targetView.classList.add('active');
            }

            // Mise à jour du fil d'Ariane
            const label = btn.querySelector('.nav-label')?.textContent || tabName;
            if (crumbActive) {
                crumbActive.textContent = label;
            }

            resetScrollPositions(targetView);
            requestAnimationFrame(() => resetScrollPositions(targetView));

            // Déclenchement des rafraîchissements ciblés à l'affichage
            onTabActivated(tabName);
        });
    });

    // Raccourcis clavier (Ctrl+1 à Ctrl+N pour les onglets, Échap pour annuler la génération LLM active)
    window.addEventListener('keydown', (e) => {
        if (e.key === 'Escape' && activeGenerationCount > 0) {
            e.preventDefault();
            cancelActiveGeneration();
            return;
        }
        if (e.ctrlKey && !e.shiftKey && !e.altKey) {
            const num = parseInt(e.key, 10);
            if (num >= 1 && num <= navButtons.length) {
                e.preventDefault();
                navButtons[num - 1].click();
            }
        }
    });

    // Sous-onglets Release Notes et Compte rendu de sprint (Rendu Formaté vs Brut)
    const subtabBtns = document.querySelectorAll('.subtab-btn');
    subtabBtns.forEach(btn => {
        btn.addEventListener('click', () => {
            const container = btn.closest('.rn-preview-tabs');
            if (container) {
                container.querySelectorAll('.subtab-btn').forEach(b => b.classList.remove('active'));
            }
            btn.classList.add('active');
            const subtab = btn.dataset.subtab;
            if (subtab === 'rn-preview' || subtab === 'rn-raw') {
                document.getElementById('rn-subtab-preview')?.classList.toggle('active', subtab === 'rn-preview');
                document.getElementById('rn-subtab-raw')?.classList.toggle('active', subtab === 'rn-raw');
            } else if (subtab === 'sr-preview' || subtab === 'sr-raw') {
                document.getElementById('sr-subtab-preview')?.classList.toggle('active', subtab === 'sr-preview');
                document.getElementById('sr-subtab-raw')?.classList.toggle('active', subtab === 'sr-raw');
            } else if (subtab === 'pr-review-preview' || subtab === 'pr-review-raw') {
                document.getElementById('pr-review-subtab-preview')?.classList.toggle('active', subtab === 'pr-review-preview');
                document.getElementById('pr-review-subtab-raw')?.classList.toggle('active', subtab === 'pr-review-raw');
                if (subtab === 'pr-review-preview') {
                    const md = document.getElementById('pr-review-markdown-input')?.value || '';
                    const rendered = document.getElementById('pr-review-rendered-html');
                    if (rendered) rendered.innerHTML = renderMarkdownBasic(md);
                }
            }
        });
    });
}

function onTabActivated(tabName) {
    if (tabName === 'dashboard') {
        refreshDashboard();
    } else if (tabName === 'commit') {
        refreshDiffs();
    } else if (tabName === 'release-notes') {
        loadReleaseNotesCommits();
    } else if (tabName === 'merge') {
        initMergeTab();
    } else if (tabName === 'pr') {
        refreshPRBranches();
    } else if (tabName === 'pr-review') {
        refreshPRReviewTargets();
    } else if (tabName === 'conflicts') {
        refreshConflicts();
    } else if (tabName === 'config') {
        loadConfig();
        const autoRefreshChecked = document.getElementById('cfg-docker-log-autorefresh')?.checked ?? false;
        updateDockerStatusAndLogs(autoRefreshChecked);
        if (autoRefreshChecked) {
            startDockerPolling();
        }
    }

    if (tabName !== 'config') {
        stopDockerPolling();
    }
}

// --------------------------------------------------------------------------
// 2. THÈME ET COULEURS D'ACCENTUATION
// --------------------------------------------------------------------------
function initThemeAndAccents() {
    const body = document.body;
    const themeBtn = document.getElementById('theme-toggle');

    // Restauration du thème sauvegardé
    const savedTheme = localStorage.getItem('gitelligence_theme') || 'dark';
    if (savedTheme === 'light') {
        body.classList.remove('theme-dark');
        body.classList.add('theme-light');
        if (themeBtn) themeBtn.textContent = '☀️';
    } else {
        body.classList.add('theme-dark');
        body.classList.remove('theme-light');
        if (themeBtn) themeBtn.textContent = '🌙';
    }

    if (themeBtn) {
        themeBtn.addEventListener('click', () => {
            const isLight = body.classList.contains('theme-light');
            if (isLight) {
                body.classList.remove('theme-light');
                body.classList.add('theme-dark');
                themeBtn.textContent = '🌙';
                localStorage.setItem('gitelligence_theme', 'dark');
            } else {
                body.classList.remove('theme-dark');
                body.classList.add('theme-light');
                themeBtn.textContent = '☀️';
                localStorage.setItem('gitelligence_theme', 'light');
            }
        });
    }
}

// --------------------------------------------------------------------------
// 3. INITIALISATION ET CONNEXION AUX BINDINGS WAILS
// --------------------------------------------------------------------------
function initWailsConnection() {
    let checkCount = 0;
    const interval = setInterval(async () => {
        if (window.go && window.go.main && window.go.main.App) {
            clearInterval(interval);
            appApi = window.go.main.App;
            onWailsReady();
        } else if (checkCount++ > 3) {
            clearInterval(interval);
            await connectHttpOrFallbackApi();
            onWailsReady();
        }
    }, 80);
}

async function connectHttpOrFallbackApi() {
    if (window.location && window.location.protocol && window.location.protocol.startsWith('http')) {
        try {
            const resp = await fetch('/api/health', { cache: 'no-store' });
            if (resp.ok) {
                const health = await resp.json();
                if (health && health.status === 'ok') {
                    setupHttpBridgeApi();
                    return;
                }
            }
        } catch (_) {
            // Mode Vite standalone sans serveur Go
        }
    }
    console.warn("Wails runtime non détecté après délai. Mode standalone/preview.");
    setupFallbackApi();
}

let progressEventSource = null;
const progressTimerState = new Map();

function stopProgressTimer(kind) {
    const state = progressTimerState.get(kind);
    if (!state) return;
    if (state.intervalId) {
        clearInterval(state.intervalId);
    }
    progressTimerState.delete(kind);
}

function formatProgressLabel(ev, liveElapsedMs = null) {
    if (!ev) return "";
    const phaseLabels = {
        prompt: "Préparation du prompt",
        context: "Contexte",
        thinking: "Réflexion",
        generating: "Génération",
    };
    const phase = phaseLabels[ev.phase] || ev.phase || "En cours";
    const parts = [phase];
    if (ev.model) parts.push(`modèle ${ev.model}`);
    if (ev.completion_tokens > 0 || ev.total_tokens > 0) {
        const toks = ev.completion_tokens || ev.total_tokens;
        parts.push(`${toks} tok`);
    }
    if (ev.tokens_per_second > 0) {
        parts.push(`${ev.tokens_per_second.toFixed(1)} tok/s`);
    }
    const elapsedMs = (liveElapsedMs !== null && liveElapsedMs > 0)
        ? liveElapsedMs
        : ev.elapsed_ms;
    if (elapsedMs > 0) {
        parts.push(`${(elapsedMs / 1000).toFixed(1)} s`);
    }
    return parts.join(" • ");
}

function handleGenerationProgress(ev) {
    if (!ev || !ev.kind) return;
    const targetByKind = {
        commit: 'commit-progress-meta',
        'release-notes': 'rn-progress-meta',
        pr: 'pr-progress-meta',
        'pr-review': 'pr-review-progress-meta',
        'sprint-report': 'sr-progress-meta',
        conflict: 'conflicts-progress-meta',
    };
    const elId = targetByKind[ev.kind];
    if (!elId) return;
    const el = document.getElementById(elId);
    if (!el) return;

    const now = Date.now();
    const evElapsed = (typeof ev.elapsed_ms === 'number' && ev.elapsed_ms > 0) ? ev.elapsed_ms : 0;
    let state = progressTimerState.get(ev.kind);
    if (!state || evElapsed < state.lastEventElapsed) {
        stopProgressTimer(ev.kind);
        state = {
            elId,
            startMs: now - evElapsed,
            lastEventElapsed: evElapsed,
            lastEvent: ev,
            intervalId: null,
        };
        progressTimerState.set(ev.kind, state);
    } else {
        state.lastEvent = ev;
        if (evElapsed > state.lastEventElapsed) {
            state.lastEventElapsed = evElapsed;
        }
    }

    el.textContent = formatProgressLabel(ev, Math.max(evElapsed, now - state.startMs));

    if (!state.intervalId) {
        state.intervalId = setInterval(() => {
            const currentEl = document.getElementById(state.elId);
            if (!currentEl || !currentEl.isConnected || currentEl.offsetParent === null) {
                stopProgressTimer(ev.kind);
                return;
            }
            const liveMs = Math.max(state.lastEventElapsed, Date.now() - state.startMs);
            currentEl.textContent = formatProgressLabel(state.lastEvent, liveMs);
        }, 100);
    }
}

function subscribeProgressEvents() {
    if (window.runtime && typeof window.runtime.EventsOn === 'function') {
        window.runtime.EventsOn('generation:progress', handleGenerationProgress);
    }
}

function setupHttpBridgeApi() {
    appApi = new Proxy({}, {
        get(_, methodName) {
            if (typeof methodName !== 'string') return undefined;
            return async (...args) => {
                const resp = await fetch(`/api/call/${encodeURIComponent(methodName)}`, {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ args }),
                });
                let payload = null;
                try {
                    payload = await resp.json();
                } catch (_) {
                    throw new Error(`Réponse HTTP invalide (${resp.status}) pour ${methodName}`);
                }
                if (!resp.ok || (payload && payload.error)) {
                    throw new Error((payload && payload.error) ? payload.error : `Erreur HTTP ${resp.status}`);
                }
                return payload ? payload.result : null;
            };
        }
    });

    if (typeof EventSource !== 'undefined' && !progressEventSource) {
        try {
            progressEventSource = new EventSource('/api/events');
            progressEventSource.addEventListener('generation:progress', (msg) => {
                try {
                    handleGenerationProgress(JSON.parse(msg.data));
                } catch (_) {
                    // Ignore les trames malformées
                }
            });
        } catch (_) {
            // SSE indisponible dans l'environnement
        }
    }
}

async function syncDevModeUI() {
    if (appApi && typeof appApi.IsDevMode === 'function') {
        try {
            isDevMode = !!(await appApi.IsDevMode());
        } catch (_) {
            isDevMode = false;
        }
    } else {
        isDevMode = false;
    }

    const devSection = document.getElementById('cfg-dev-section');
    if (devSection) {
        devSection.style.display = isDevMode ? '' : 'none';
    }

    const pythonSection = document.getElementById('cfg-python-section');
    if (pythonSection) {
        pythonSection.style.display = isDevMode ? '' : 'none';
    }
}

function onWailsReady() {
    if (!eventListenersInitialized) {
        initEventListeners();
    }
    subscribeProgressEvents();
    document.body.dataset.appReady = "true";
    syncDevModeUI();
    checkPythonStatus();
    refreshAll();
}

// --------------------------------------------------------------------------
// 4. ATTACHEMENT DES ÉVÉNEMENTS INTERACTIFS
// --------------------------------------------------------------------------
function initEventListeners() {
    if (eventListenersInitialized) return;
    eventListenersInitialized = true;
    // Onglet Merge / Rebase
    initMergeEventListeners();
    initPREventListeners();
    initPRReviewEventListeners();
    // Bouton de rafraîchissement global
    document.getElementById('btn-global-refresh')?.addEventListener('click', () => {
        refreshAll();
        showToast("Statut actualisé !", "info");
    });

    // Sélecteur de répertoire cible
    document.getElementById('btn-browse-repo')?.addEventListener('click', async () => {
        try {
            const dir = await appApi.ChooseDirectory();
            if (dir && dir.trim() !== "") {
                document.getElementById('target-repo-input').value = dir;
                await changeRepository(dir);
            }
        } catch (err) {
            showToast("Erreur sélection dossier : " + err, "error");
        }
    });

    document.getElementById('btn-apply-repo')?.addEventListener('click', async () => {
        const path = document.getElementById('target-repo-input')?.value?.trim();
        if (path) {
            await changeRepository(path);
        }
    });

    // Actions rapides Dashboard
    document.getElementById('dash-btn-gen-commit')?.addEventListener('click', () => {
        document.querySelector('.nav-item[data-tab="commit"]')?.click();
        triggerCommitGeneration();
    });

    document.getElementById('dash-btn-view-diff')?.addEventListener('click', () => {
        document.querySelector('.nav-item[data-tab="commit"]')?.click();
    });

    document.getElementById('dash-btn-stage-all')?.addEventListener('click', handleStageAll);
    document.getElementById('diff-stage-all-btn')?.addEventListener('click', handleStageAll);

    document.getElementById('dash-btn-push')?.addEventListener('click', handlePush);
    document.getElementById('dash-refresh-commits')?.addEventListener('click', loadRecentCommits);

    // Diffs
    document.getElementById('diff-copy-patch-btn')?.addEventListener('click', () => {
        const patch = document.getElementById('diff-patch-content')?.innerText;
        if (patch) {
            navigator.clipboard.writeText(patch);
            showToast("Patch copié dans le presse-papier !", "success");
        }
    });

    // Générateur de Commits
    document.getElementById('commit-generate-btn')?.addEventListener('click', () => triggerCommitGeneration(""));
    document.getElementById('commit-refine-btn')?.addEventListener('click', () => {
        const feedback = document.getElementById('commit-feedback-input')?.value?.trim() || "";
        triggerCommitGeneration(feedback);
    });

    document.getElementById('commit-apply-btn')?.addEventListener('click', handleApplyCommit);
    document.getElementById('commit-copy-btn')?.addEventListener('click', () => {
        const msg = document.getElementById('commit-full-message')?.value;
        if (msg) {
            navigator.clipboard.writeText(msg);
            showToast("Message copié dans le presse-papier !", "success");
        }
    });
    document.getElementById('commit-push-btn')?.addEventListener('click', handlePush);

    // Release Notes (Sélecteur de commits & Génération)
    document.getElementById('rn-generate-btn')?.addEventListener('click', handleGenerateReleaseNotes);
    document.getElementById('rn-refresh-commits-btn')?.addEventListener('click', () => {
        loadReleaseNotesCommits();
        showToast("Historique des commits actualisé !", "info");
    });
    document.getElementById('rn-save-file-btn')?.addEventListener('click', handleSaveReleaseNotes);
    document.getElementById('rn-copy-btn')?.addEventListener('click', () => {
        const md = document.getElementById('rn-raw-markdown')?.value;
        if (md) {
            navigator.clipboard.writeText(md);
            showToast("Release notes copiées dans le presse-papier !", "success");
        }
    });

    // Compte rendu de sprint
    initSprintReportDefaults();
    document.getElementById('sr-number-input')?.addEventListener('input', updateSprintReportTargetPath);
    document.getElementById('sr-generate-btn')?.addEventListener('click', handleGenerateSprintReport);
    document.getElementById('sr-save-file-btn')?.addEventListener('click', handleSaveSprintReport);
    document.querySelectorAll('.btn-cancel-generation').forEach(btn => {
        btn.addEventListener('click', cancelActiveGeneration);
    });
    document.getElementById('sr-copy-btn')?.addEventListener('click', () => {
        const md = document.getElementById('sr-raw-markdown')?.value;
        if (md) {
            navigator.clipboard.writeText(md);
            showToast("Compte rendu de sprint copié dans le presse-papier !", "success");
        }
    });

    // Filtres de recherche instantanés pour les listes de commits
    document.getElementById('rn-search-start')?.addEventListener('input', renderReleaseNotesCommitsList);
    document.getElementById('rn-search-end')?.addEventListener('input', renderReleaseNotesCommitsList);

    // Presets rapides Release Notes
    document.getElementById('rn-preset-all')?.addEventListener('click', () => {
        if (rnAllCommits.length > 0) {
            rnSelectedStartSha = rnAllCommits[rnAllCommits.length - 1].sha;
            rnSelectedEndSha = rnAllCommits[0].sha;
            renderReleaseNotesCommitsList();
            updateReleaseNotesSummary();
            showToast("Plage définie : Historique complet ➔ HEAD", "info");
        }
    });

    document.getElementById('rn-preset-last-tag')?.addEventListener('click', () => {
        if (rnAllCommits.length > 0) {
            // Cherche le premier commit avec tag (en dehors de HEAD)
            const tagged = rnAllCommits.slice(1).find(c => c.tag && c.tag.trim() !== "");
            if (tagged) {
                rnSelectedStartSha = tagged.sha;
            } else if (rnAllCommits[0].tag) {
                rnSelectedStartSha = rnAllCommits[0].sha;
            } else {
                showToast("Aucun tag antérieur détecté dans l'historique.", "warning");
                return;
            }
            rnSelectedEndSha = rnAllCommits[0].sha;
            renderReleaseNotesCommitsList();
            updateReleaseNotesSummary();
            showToast("Plage définie : Dernier tag ➔ HEAD", "info");
        }
    });

    document.getElementById('rn-preset-last-5')?.addEventListener('click', () => {
        if (rnAllCommits.length > 0) {
            const idx = Math.min(4, rnAllCommits.length - 1);
            rnSelectedStartSha = rnAllCommits[idx].sha;
            rnSelectedEndSha = rnAllCommits[0].sha;
            renderReleaseNotesCommitsList();
            updateReleaseNotesSummary();
            showToast("Plage définie : 5 derniers commits", "info");
        }
    });

    document.getElementById('rn-preset-last-10')?.addEventListener('click', () => {
        if (rnAllCommits.length > 0) {
            const idx = Math.min(9, rnAllCommits.length - 1);
            rnSelectedStartSha = rnAllCommits[idx].sha;
            rnSelectedEndSha = rnAllCommits[0].sha;
            renderReleaseNotesCommitsList();
            updateReleaseNotesSummary();
            showToast("Plage définie : 10 derniers commits", "info");
        }
    });

    // Bouton de redirection vers la config Python
    document.getElementById('btn-fix-python')?.addEventListener('click', () => {
        document.querySelector('.nav-item[data-tab="config"]')?.click();
    });

    // Pousser après validation du commit
    document.getElementById('btn-post-commit-push')?.addEventListener('click', async () => {
        document.getElementById('post-commit-push-prompt').style.display = 'none';
        await handlePush();
    });
    document.getElementById('btn-post-commit-dismiss')?.addEventListener('click', () => {
        document.getElementById('post-commit-push-prompt').style.display = 'none';
    });

    // Imposer un type Conventional Commit (Option [T] du CLI)
    document.querySelectorAll('.type-chip').forEach(chip => {
        chip.addEventListener('click', () => {
            const chosenType = chip.dataset.type;
            if (chosenType) {
                const comment = document.getElementById('commit-feedback-input')?.value?.trim() || "";
                triggerCommitGenerationWithType(chosenType, comment);
            }
        });
    });

    // Configuration, Docker & Python (enregistrement automatique)
    document.getElementById('cfg-ping-btn')?.addEventListener('click', handlePingOllama);
    bindConfigAutoSave();
    document.getElementById('cfg-docker-start')?.addEventListener('click', handleStartDocker);
    document.getElementById('cfg-docker-restart')?.addEventListener('click', handleRestartDocker);
    document.getElementById('cfg-docker-stop')?.addEventListener('click', handleStopDocker);
    document.getElementById('cfg-docker-delete')?.addEventListener('click', handleDeleteDocker);
    document.getElementById('cfg-docker-refresh-status-btn')?.addEventListener('click', () => {
        updateDockerStatusAndLogs(true);
        showToast("Statut Docker actualisé !", "info");
    });
    document.getElementById('cfg-docker-ping-btn')?.addEventListener('click', handleDockerPing);
    document.getElementById('cfg-docker-log-refresh')?.addEventListener('click', () => {
        fetchDockerLogs();
        showToast("Logs Docker actualisés !", "info");
    });
    document.getElementById('cfg-docker-log-autorefresh')?.addEventListener('change', (e) => {
        if (e.target.checked) {
            startDockerPolling();
            showToast("Auto-refresh des logs activé (5s)", "info");
        } else {
            stopDockerPolling();
            showToast("Auto-refresh des logs désactivé", "info");
        }
    });
    document.getElementById('cfg-docker-log-lines')?.addEventListener('change', () => fetchDockerLogs());
    document.getElementById('cfg-docker-log-copy')?.addEventListener('click', () => {
        const text = document.getElementById('cfg-docker-logs-terminal')?.textContent || "";
        if (text) {
            navigator.clipboard.writeText(text);
            showToast("Logs Docker copiés dans le presse-papier !", "success");
        }
    });
    document.getElementById('cfg-docker-log-clear')?.addEventListener('click', () => {
        const term = document.getElementById('cfg-docker-logs-terminal');
        if (term) term.textContent = "Console effacée. Cliquez sur Actualiser pour recharger.";
        showToast("Affichage des logs vidé.", "info");
    });

    // Actions rapides Python
    document.getElementById('cfg-py-quick-monenv')?.addEventListener('click', () => {
        const input = document.getElementById('cfg-python-bin');
        if (input) {
            input.value = '/usr/bin/python3';
            scheduleAutoSaveConfig(0);
        }
    });
    document.getElementById('cfg-py-quick-auto')?.addEventListener('click', () => {
        const input = document.getElementById('cfg-python-bin');
        if (input) {
            input.value = '';
            scheduleAutoSaveConfig(0);
        }
    });
    document.getElementById('cfg-py-test-candidate')?.addEventListener('click', handleTestPythonCandidate);
    document.getElementById('cfg-py-save-btn')?.addEventListener('click', handleSavePythonBin);
    document.getElementById('cfg-py-diagnose-btn')?.addEventListener('click', handleDiagnosePython);

    // Conflits Git
    document.getElementById('conflicts-refresh-btn')?.addEventListener('click', () => refreshConflicts());
    document.getElementById('conflicts-resolve-btn')?.addEventListener('click', handleResolveConflict);
    document.getElementById('conflicts-apply-btn')?.addEventListener('click', handleApplyConflictResolution);
    document.getElementById('conflicts-take-ours-btn')?.addEventListener('click', () => handleTakeSide('ours'));
    document.getElementById('conflicts-take-theirs-btn')?.addEventListener('click', () => handleTakeSide('theirs'));
    document.getElementById('conflicts-abort-btn')?.addEventListener('click', handleAbortOperation);

    // Sélecteur de modèle Ollama (liste déroulante + saisie personnalisée)
    document.getElementById('cfg-refresh-models-btn')?.addEventListener('click', () => refreshOllamaModels(false));
    document.getElementById('cfg-model')?.addEventListener('change', (e) => {
        const customInput = document.getElementById('cfg-model-custom');
        const isCustom = e.target.value === '__custom__';
        if (customInput) {
            customInput.style.display = isCustom ? 'block' : 'none';
            if (isCustom) customInput.focus();
        }
        if (!isCustom || customInput?.value?.trim()) {
            scheduleAutoSaveConfig(0);
        }
    });
}

// --------------------------------------------------------------------------
// 5. CHARGEMENT ET RAFRAÎCHISSEMENT GLOBAL DES DONNÉES
// --------------------------------------------------------------------------
async function refreshAll() {
    await refreshDashboard();
    await refreshDiffs();
    await refreshConflicts();
}

async function changeRepository(newPath) {
    if (!appApi) return;
    const generation = ++repoSelectionGeneration;
    try {
        const status = await appApi.SetTargetRepo(newPath);
        if (generation !== repoSelectionGeneration) return;
        showToast("Dépôt cible mis à jour : " + newPath, "success");

        // Réinitialisation des caches et panneaux liés au dépôt précédent
        selectedDiffIndex = 0;
        rnAllCommits = [];
        rnSelectedStartSha = "";
        rnSelectedEndSha = "";
        const rnResult = document.getElementById('rn-result-area');
        if (rnResult) rnResult.style.display = 'none';
        const postPrompt = document.getElementById('post-commit-push-prompt');
        if (postPrompt) postPrompt.style.display = 'none';
        currentConflictFiles = [];
        selectedConflictPath = "";
        const conflictResArea = document.getElementById('conflicts-resolution-area');
        if (conflictResArea) conflictResArea.style.display = 'none';
        const conflictErrBanner = document.getElementById('conflicts-error-banner');
        if (conflictErrBanner) conflictErrBanner.style.display = 'none';

        updateRepoStatusDisplay(status);
        await refreshAll();
    } catch (err) {
        showToast("Échec changement de dépôt : " + err, "error");
    }
}

async function refreshDashboard() {
    if (!appApi) return;
    const generation = repoSelectionGeneration;
    
    // 1. Récupération résiliente de l'état du dépôt
    try {
        const status = await appApi.GetRepoStatus();
        if (generation === repoSelectionGeneration) {
            updateRepoStatusDisplay(status);
        }
    } catch (err) {
        console.warn("Erreur GetRepoStatus :", err);
    }

    // 2. Préremplissage du chemin de dépôt cible
    try {
        const currentRepo = await appApi.GetTargetRepo();
        const input = document.getElementById('target-repo-input');
        if (generation === repoSelectionGeneration && input && currentRepo) {
            input.value = currentRepo;
        }
    } catch (err) {
        console.warn("Erreur GetTargetRepo :", err);
    }

    // 3. Chargement parallèle et indépendant des métriques, commits et serveur Ollama
    await Promise.allSettled([
        loadRecentCommits(),
        loadSystemSpecs(),
        checkOllamaStatus()
    ]);
}

function updateRepoStatusDisplay(status) {
    const branchEl = document.getElementById('kpi-branch');
    const repoStatusEl = document.getElementById('kpi-repo-status');
    const modCountEl = document.getElementById('kpi-modified-count');
    const stagedUnstagedEl = document.getElementById('kpi-staged-unstaged');
    const sideRepoName = document.getElementById('sidebar-repo-name');
    const sideBranch = document.getElementById('sidebar-branch-name');

    if (!status || !status.is_git_repo) {
        if (branchEl) branchEl.textContent = "Non-Git";
        if (repoStatusEl) repoStatusEl.textContent = "Répertoire cible non initialisé";
        if (sideRepoName) sideRepoName.textContent = "Aucun dépôt Git";
        if (sideBranch) sideBranch.textContent = "Invalide";
        return;
    }

    const branch = status.branch || "HEAD";
    const totalMod = (status.staged_count || 0) + (status.unstaged_count || 0);

    if (branchEl) branchEl.textContent = branch;
    if (sideBranch) sideBranch.textContent = branch;
    if (repoStatusEl) repoStatusEl.textContent = "Dépôt Git opérationnel";
    if (sideRepoName) {
        const parts = status.repo_path.split('/');
        sideRepoName.textContent = parts[parts.length - 1] || status.repo_path;
        sideRepoName.title = status.repo_path;
    }

    if (modCountEl) modCountEl.textContent = totalMod;
    if (stagedUnstagedEl) {
        stagedUnstagedEl.textContent = `${status.staged_count || 0} indexé(s) · ${status.unstaged_count || 0} non-indexé(s)`;
    }

    // Badge de diff dans la sidebar
    const badge = document.getElementById('sidebar-diff-badge');
    if (badge) {
        if (totalMod > 0) {
            badge.textContent = totalMod;
            badge.style.display = 'inline-block';
        } else {
            badge.style.display = 'none';
        }
    }
}

async function loadRecentCommits() {
    if (!appApi) return;
    const container = document.getElementById('dash-commits-list');
    if (!container) return;

    try {
        const resp = await appApi.GetRecentCommits(8);
        if (!resp || !resp.commits || resp.commits.length === 0) {
            container.innerHTML = '<div class="empty-state">Aucun commit trouvé dans l\'historique récent.</div>';
            return;
        }

        container.innerHTML = resp.commits.map(c => `
            <div class="commit-row">
                <span class="commit-sha">${escapeHtml(c.sha.substring(0, 7))}</span>
                <span class="commit-msg" title="${escapeHtml(c.message)}">${escapeHtml(c.message)}</span>
                <span class="commit-author">${escapeHtml(c.author)}</span>
                ${c.tag ? `<span class="badge badge-info">${escapeHtml(c.tag)}</span>` : ''}
            </div>
        `).join('');
    } catch (err) {
        container.innerHTML = `<div class="empty-state">Erreur de chargement : ${escapeHtml(err.toString())}</div>`;
    }
}

async function loadSystemSpecs() {
    if (!appApi) return;
    try {
        const specs = await appApi.GetSystemSpecs();
        if (!specs) return;

        document.getElementById('spec-os').textContent = specs.os || "Linux";
        document.getElementById('spec-arch').textContent = specs.arch || "amd64";
        document.getElementById('spec-go').textContent = specs.go_version || "1.27";
        document.getElementById('spec-mem').textContent = specs.alloc_mb || "0 MB";
        document.getElementById('spec-cpu').textContent = specs.cpus || "1";
        document.getElementById('spec-goroutines').textContent = specs.goroutines || "1";
        document.getElementById('spec-webview').textContent = specs.webview || "WebKitGTK 4.1";
    } catch (err) {
        console.error("Erreur specs :", err);
    }
}

async function checkOllamaStatus() {
    if (!appApi) return;
    const kpiModel = document.getElementById('kpi-ollama-model');
    const kpiStatus = document.getElementById('kpi-ollama-status');
    const kpiDocker = document.getElementById('kpi-docker-status');
    const kpiDockerSub = document.getElementById('kpi-docker-mode');

    // 1. Modèle configuré dans le .env
    try {
        const cfg = await appApi.GetConfig();
        if (cfg) {
            if (kpiModel) kpiModel.textContent = cfg.ollama_model || "Non défini";
            if (kpiDockerSub) {
                kpiDockerSub.textContent = cfg.docker_llm ? "Mode Conteneur Local" : "Mode Distant (.env)";
            }
        }
    } catch (err) {
        console.warn("Erreur GetConfig dashboard :", err);
    }

    // 2. État Docker Compose (isolé pour ne pas bloquer le ping)
    try {
        const dockerStatus = await appApi.DockerOllamaStatus();
        if (dockerStatus && kpiDocker) {
            kpiDocker.textContent = dockerStatus.running ? "Actif (En cours)" : "Inactif";
        }
    } catch (err) {
        if (kpiDocker) kpiDocker.textContent = "Inactif";
    }

    // 3. Test de ping direct sur l'API Ollama
    try {
        const ping = await appApi.PingOllama();
        if (ping && kpiStatus) {
            const isReachable = !!(ping.reachable || ping.available);
            kpiStatus.textContent = isReachable
                ? `En ligne (${ping.latency_ms} ms)`
                : "Indisponible / Hors-ligne";
            kpiStatus.style.color = isReachable ? "#34d399" : "#fb7185";
        }
    } catch (err) {
        if (kpiStatus) {
            kpiStatus.textContent = "Erreur de connexion";
            kpiStatus.style.color = "#fb7185";
        }
    }
}

// --------------------------------------------------------------------------
// 6. GESTION DES DIFFS
// --------------------------------------------------------------------------
async function refreshDiffs() {
    if (!appApi) return;
    const filesContainer = document.getElementById('diff-files-container');
    const fileCountEl = document.getElementById('diff-file-count');

    try {
        const diffResp = await appApi.GetDiff();
        if (!diffResp || !diffResp.files || diffResp.files.length === 0) {
            let unstagedCount = 0;
            try {
                const status = await appApi.GetRepoStatus();
                if (status) unstagedCount = status.unstaged_count || 0;
            } catch (_) {}

            if (filesContainer) {
                if (unstagedCount > 0) {
                    filesContainer.innerHTML = `
                        <div class="empty-state" style="padding: 24px 16px; text-align: center;">
                            <div style="font-size: 2rem; margin-bottom: 8px;">📂</div>
                            <div style="font-weight: 600; margin-bottom: 6px; color: var(--text-main);">Aucun fichier indexé (staged)</div>
                            <div class="text-muted" style="font-size: 0.85rem; margin-bottom: 16px;">${unstagedCount} fichier(s) modifié(s) en attente d'indexation.</div>
                            <button id="diff-empty-stage-all" class="btn btn-primary btn-sm" style="width: 100%; justify-content: center;">➕ Tout indexer (git add -A)</button>
                        </div>
                    `;
                    document.getElementById('diff-empty-stage-all')?.addEventListener('click', handleStageAll);
                } else {
                    filesContainer.innerHTML = '<div class="empty-state">Aucun fichier modifié détecté.</div>';
                }
            }
            if (fileCountEl) fileCountEl.textContent = '0';
            currentDiffFiles = [];
            renderPatch(null);
            return;
        }

        currentDiffFiles = diffResp.files;
        if (fileCountEl) fileCountEl.textContent = currentDiffFiles.length;

        if (filesContainer) {
            filesContainer.innerHTML = currentDiffFiles.map((file, idx) => `
                <div class="diff-file-item ${idx === selectedDiffIndex ? 'active' : ''}" data-idx="${idx}">
                    <span class="diff-file-status ${getStatusClass(file.status)}">${file.status || 'M'}</span>
                    <span class="diff-file-name" title="${escapeHtml(file.path)}">${escapeHtml(file.path)}</span>
                    <span class="diff-file-stat">
                        <span class="text-success">+${file.added}</span>
                        <span class="text-danger">-${file.removed}</span>
                    </span>
                </div>
            `).join('');

            // Clic sur un fichier
            filesContainer.querySelectorAll('.diff-file-item').forEach(item => {
                item.addEventListener('click', () => {
                    const idx = parseInt(item.dataset.idx, 10);
                    selectedDiffIndex = idx;
                    filesContainer.querySelectorAll('.diff-file-item').forEach(i => i.classList.remove('active'));
                    item.classList.add('active');
                    renderPatch(currentDiffFiles[idx]);
                });
            });
        }

        // Afficher le premier fichier par défaut
        if (currentDiffFiles.length > 0) {
            if (selectedDiffIndex >= currentDiffFiles.length) selectedDiffIndex = 0;
            renderPatch(currentDiffFiles[selectedDiffIndex]);
        }
    } catch (err) {
        if (filesContainer) filesContainer.innerHTML = `<div class="empty-state">Erreur : ${escapeHtml(err.toString())}</div>`;
    }
}

function renderPatch(file) {
    const currentFileEl = document.getElementById('diff-current-file');
    const addedBadge = document.getElementById('diff-added-badge');
    const deletedBadge = document.getElementById('diff-deleted-badge');
    const secretBadge = document.getElementById('diff-secret-badge');
    const binaryBadge = document.getElementById('diff-binary-badge');
    const viewer = document.getElementById('diff-patch-content');

    if (!file) {
        if (currentFileEl) currentFileEl.textContent = "Aucun fichier sélectionné";
        if (addedBadge) addedBadge.textContent = "+0";
        if (deletedBadge) deletedBadge.textContent = "-0";
        if (viewer) viewer.innerHTML = '<code class="diff-code">Aucune modification à afficher.</code>';
        return;
    }

    if (currentFileEl) currentFileEl.textContent = file.path;
    if (addedBadge) addedBadge.textContent = `+${file.added}`;
    if (deletedBadge) deletedBadge.textContent = `-${file.removed}`;

    if (secretBadge) secretBadge.style.display = file.has_secrets_masked ? 'inline-flex' : 'none';
    if (binaryBadge) binaryBadge.style.display = file.binary ? 'inline-flex' : 'none';

    if (viewer) {
        if (file.binary) {
            viewer.innerHTML = '<code class="diff-code text-muted">Contenu binaire non affiché.</code>';
            return;
        }

        // Coloration syntaxique ligne par ligne
        const lines = (file.patch || "").split('\n');
        const formatted = lines.map(line => {
            const escaped = escapeHtml(line);
            if (line.startsWith('+++') || line.startsWith('---')) {
                return `<span class="diff-line-hunk">${escaped}</span>`;
            } else if (line.startsWith('+')) {
                return `<span class="diff-line-add">${escaped}</span>`;
            } else if (line.startsWith('-')) {
                return `<span class="diff-line-del">${escaped}</span>`;
            } else if (line.startsWith('@@')) {
                return `<span class="diff-line-hunk">${escaped}</span>`;
            }
            return `<span>${escaped}</span>`;
        }).join('\n');

        viewer.innerHTML = `<code class="diff-code">${formatted || 'Aucun patch différentiel.'}</code>`;
    }
}

function getStatusClass(status) {
    switch (status) {
        case 'A': return 'text-success';
        case 'D': return 'text-danger';
        case 'M': return 'text-warning';
        default: return 'text-primary';
    }
}

// --------------------------------------------------------------------------
// 7. ACTIONS GIT : STAGE ALL & PUSH
// --------------------------------------------------------------------------
async function handleStageAll() {
    if (!appApi) return;
    try {
        const res = await appApi.StageAll();
        if (res && res.success) {
            showToast("Tous les fichiers ont été indexés !", "success");
            await refreshAll();
        } else {
            showToast("Erreur stage all : " + (res?.error || "Inconnue"), "error");
        }
    } catch (err) {
        showToast("Erreur : " + err, "error");
    }
}

async function handlePush() {
    if (!appApi) return;
    try {
        showToast("Envoi vers le dépôt distant en cours...", "info");
        const res = await appApi.Push();
        if (res && res.success) {
            showToast("Branches poussées avec succès vers le remote !", "success");
        } else {
            showToast("Échec git push : " + (res?.error || "Erreur distante"), "error");
        }
    } catch (err) {
        showToast("Erreur push : " + err, "error");
    }
}

// --------------------------------------------------------------------------
// 8. GÉNÉRATEUR CONVENTIONAL COMMITS
// --------------------------------------------------------------------------
async function runCommitGeneration(fetchProposal, errorPrefix, successToast = "") {
    if (!appApi) return;
    const loadingEl = document.getElementById('commit-loading');
    const proposalArea = document.getElementById('commit-proposal-area');
    const feedbackArea = document.getElementById('commit-feedback-area');
    const forcedTypeArea = document.getElementById('commit-forced-type-area');
    const postPrompt = document.getElementById('post-commit-push-prompt');
    const genBtn = document.getElementById('commit-generate-btn');
    const errBanner = document.getElementById('commit-error-banner');
    const errText = document.getElementById('commit-error-text');

    if (loadingEl) loadingEl.style.display = 'flex';
    const progressEl = document.getElementById('commit-progress-meta');
    if (progressEl) progressEl.textContent = '';
    if (errBanner) errBanner.style.display = 'none';
    if (errText) errText.textContent = '';
    if (proposalArea) proposalArea.style.display = 'none';
    if (feedbackArea) feedbackArea.style.display = 'none';
    if (forcedTypeArea) forcedTypeArea.style.display = 'none';
    if (postPrompt) postPrompt.style.display = 'none';
    if (genBtn) genBtn.disabled = true;

    activeGenerationCount++;
    try {
        const proposal = await fetchProposal();
        applyCommitProposalToView(proposal);
        if (successToast && proposal && proposal.success) {
            showToast(successToast, "info");
        }
    } catch (err) {
        if (isGenerationCanceledError(err)) {
            showToast("Génération de commit annulée.", "warning");
        } else {
            const msg = err?.message || String(err);
            if (errBanner) errBanner.style.display = 'flex';
            if (errText) errText.textContent = msg;
            showToast(`${errorPrefix} : ${msg}`, "error");
        }
    } finally {
        activeGenerationCount = Math.max(0, activeGenerationCount - 1);
        if (loadingEl) loadingEl.style.display = 'none';
        if (genBtn) genBtn.disabled = false;
    }
}

async function triggerCommitGeneration(feedback = "") {
    return runCommitGeneration(
        () => appApi.GenerateCommit(feedback),
        "Erreur génération commit"
    );
}

async function triggerCommitGenerationWithType(chosenType, comment = "") {
    return runCommitGeneration(
        () => appApi.ImposeCommitType(chosenType, comment),
        "Erreur type imposé",
        `Commit régénéré avec le type imposé : ${chosenType}`
    );
}

function applyCommitProposalToView(proposal) {
    const proposalArea = document.getElementById('commit-proposal-area');
    const feedbackArea = document.getElementById('commit-feedback-area');
    const forcedTypeArea = document.getElementById('commit-forced-type-area');

    if (!proposal || !proposal.success) {
        const msg = proposal?.error || "IA non joignable";
        const errBanner = document.getElementById('commit-error-banner');
        const errText = document.getElementById('commit-error-text');
        if (errBanner) errBanner.style.display = 'flex';
        if (errText) errText.textContent = msg;
        showToast("Échec génération commit : " + msg, "error");
        return;
    }

    // Remplissage des métadonnées
    document.getElementById('commit-type-badge').textContent = proposal.type || 'feat';
    document.getElementById('commit-scope-badge').textContent = proposal.scope || 'core';
    document.getElementById('commit-subject-display').textContent = proposal.subject || '';

    // Remplissage de la zone de texte éditable
    const fullMsgArea = document.getElementById('commit-full-message');
    if (fullMsgArea) {
        if (proposal.raw_formatted) {
            fullMsgArea.value = proposal.raw_formatted;
        } else {
            let full = `${proposal.type}${proposal.scope ? '(' + proposal.scope + ')' : ''}: ${proposal.subject}`;
            if (proposal.body) full += `\n\n${proposal.body}`;
            fullMsgArea.value = full;
        }
    }

    if (proposalArea) {
        proposalArea.style.display = 'block';
        proposalArea.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
    }
    if (feedbackArea) feedbackArea.style.display = 'block';
    if (forcedTypeArea) forcedTypeArea.style.display = 'block';
    showToast("Message de commit généré avec succès !", "success");
}

async function handleApplyCommit() {
    if (!appApi) return;
    const msg = document.getElementById('commit-full-message')?.value?.trim();
    if (!msg) {
        showToast("Le message de commit ne peut pas être vide !", "warning");
        return;
    }

    try {
        const res = await appApi.ApplyCommit(msg);
        if (res && res.success) {
            showToast("Commit créé et enregistré avec succès ! (" + (res.sha ? res.sha.substring(0, 7) : "OK") + ")", "success");
            await refreshAll();
            // Affiche la proposition de push
            const postPrompt = document.getElementById('post-commit-push-prompt');
            if (postPrompt) postPrompt.style.display = 'flex';
        } else {
            showToast("Échec de l'application du commit : " + (res?.error || "Inconnu"), "error");
        }
    } catch (err) {
        showToast("Erreur : " + err, "error");
    }
}

// --------------------------------------------------------------------------
// 9. RELEASE NOTES & CHANGELOGS (AVEC SÉLECTEUR INTERACTIF DE COMMITS)
// --------------------------------------------------------------------------

async function loadReleaseNotesCommits() {
    if (!appApi) return;
    const startList = document.getElementById('rn-commits-list-start');
    const endList = document.getElementById('rn-commits-list-end');

    try {
        // Chargement de l'historique complet (0 = tous les commits comme dans la CLI)
        const resp = await appApi.GetRecentCommits(0);
        if (!resp || !resp.commits || resp.commits.length === 0) {
            const emptyHtml = '<div class="loading-commits-text">Aucun commit trouvé dans ce dépôt Git.</div>';
            if (startList) startList.innerHTML = emptyHtml;
            if (endList) endList.innerHTML = emptyHtml;
            return;
        }

        rnAllCommits = resp.commits;

        // Pré-sélection intelligente (comme dans la CLI) :
        // 1. ARRIVÉE : toujours HEAD (le commit le plus récent, index 0)
        if (!rnSelectedEndSha || !rnAllCommits.some(c => c.sha === rnSelectedEndSha)) {
            rnSelectedEndSha = rnAllCommits[0].sha;
        }

        // 2. DÉPART : recherche du premier commit taggé antérieur à HEAD, sinon 5 derniers commits
        if (!rnSelectedStartSha || !rnAllCommits.some(c => c.sha === rnSelectedStartSha)) {
            const tagged = rnAllCommits.slice(1).find(c => c.tag && c.tag.trim() !== "");
            if (tagged) {
                rnSelectedStartSha = tagged.sha;
            } else if (rnAllCommits.length > 5) {
                rnSelectedStartSha = rnAllCommits[4].sha;
            } else {
                rnSelectedStartSha = rnAllCommits[rnAllCommits.length - 1].sha;
            }
        }

        renderReleaseNotesCommitsList();
        updateReleaseNotesSummary();
    } catch (err) {
        console.error("Erreur chargement commits release notes:", err);
        const errHtml = `<div class="loading-commits-text text-danger">Erreur : ${escapeHtml(err.toString())}</div>`;
        if (startList) startList.innerHTML = errHtml;
        if (endList) endList.innerHTML = errHtml;
    }
}

function renderReleaseNotesCommitsList() {
    const startList = document.getElementById('rn-commits-list-start');
    const endList = document.getElementById('rn-commits-list-end');
    const qStart = (document.getElementById('rn-search-start')?.value || "").toLowerCase().trim();
    const qEnd = (document.getElementById('rn-search-end')?.value || "").toLowerCase().trim();

    if (startList) {
        const filteredStart = rnAllCommits.filter(c => matchesCommitFilter(c, qStart));
        if (filteredStart.length === 0) {
            startList.innerHTML = '<div class="loading-commits-text">Aucun commit correspondant.</div>';
        } else {
            startList.innerHTML = filteredStart.map(c => `
                <div class="picker-commit-item ${c.sha === rnSelectedStartSha ? 'selected-start' : ''}" data-sha="${escapeHtml(c.sha)}">
                    <div class="picker-item-top">
                        <div class="picker-item-sha-group">
                            <span class="picker-item-sha">${escapeHtml(c.sha.substring(0, 7))}</span>
                            ${c.tag ? `<span class="tag-badge">🏷️ ${escapeHtml(c.tag)}</span>` : ''}
                        </div>
                        <span class="picker-item-date">${escapeHtml(c.date || '')}</span>
                    </div>
                    <div class="picker-item-msg" title="${escapeHtml(c.message)}">${escapeHtml(c.message)}</div>
                    <div class="picker-item-author">${escapeHtml(c.author || '')}</div>
                </div>
            `).join('');

            startList.querySelectorAll('.picker-commit-item').forEach(item => {
                item.addEventListener('click', () => {
                    rnSelectedStartSha = item.dataset.sha;
                    renderReleaseNotesCommitsList();
                    updateReleaseNotesSummary();
                });
            });
        }
    }

    if (endList) {
        const filteredEnd = rnAllCommits.filter(c => matchesCommitFilter(c, qEnd));
        if (filteredEnd.length === 0) {
            endList.innerHTML = '<div class="loading-commits-text">Aucun commit correspondant.</div>';
        } else {
            endList.innerHTML = filteredEnd.map(c => `
                <div class="picker-commit-item ${c.sha === rnSelectedEndSha ? 'selected-end' : ''}" data-sha="${escapeHtml(c.sha)}">
                    <div class="picker-item-top">
                        <div class="picker-item-sha-group">
                            <span class="picker-item-sha">${escapeHtml(c.sha.substring(0, 7))}</span>
                            ${c.tag ? `<span class="tag-badge">🏷️ ${escapeHtml(c.tag)}</span>` : ''}
                        </div>
                        <span class="picker-item-date">${escapeHtml(c.date || '')}</span>
                    </div>
                    <div class="picker-item-msg" title="${escapeHtml(c.message)}">${escapeHtml(c.message)}</div>
                    <div class="picker-item-author">${escapeHtml(c.author || '')}</div>
                </div>
            `).join('');

            endList.querySelectorAll('.picker-commit-item').forEach(item => {
                item.addEventListener('click', () => {
                    rnSelectedEndSha = item.dataset.sha;
                    renderReleaseNotesCommitsList();
                    updateReleaseNotesSummary();
                });
            });
        }
    }
}

function matchesCommitFilter(commit, query) {
    if (!query) return true;
    return (
        commit.sha.toLowerCase().includes(query) ||
        (commit.message && commit.message.toLowerCase().includes(query)) ||
        (commit.author && commit.author.toLowerCase().includes(query)) ||
        (commit.tag && commit.tag.toLowerCase().includes(query))
    );
}

function updateReleaseNotesSummary() {
    const startShaEl = document.getElementById('rn-selected-start-sha');
    const startTagEl = document.getElementById('rn-selected-start-tag');
    const startMsgEl = document.getElementById('rn-selected-start-msg');

    const endShaEl = document.getElementById('rn-selected-end-sha');
    const endTagEl = document.getElementById('rn-selected-end-tag');
    const endMsgEl = document.getElementById('rn-selected-end-msg');

    const intervalCountEl = document.getElementById('rn-interval-count-badge');
    const genBtn = document.getElementById('rn-generate-btn');

    const startCommit = rnAllCommits.find(c => c.sha === rnSelectedStartSha);
    const endCommit = rnAllCommits.find(c => c.sha === rnSelectedEndSha);

    if (startCommit) {
        if (startShaEl) startShaEl.textContent = startCommit.sha.substring(0, 7);
        if (startTagEl) {
            if (startCommit.tag) {
                startTagEl.textContent = `🏷️ ${startCommit.tag}`;
                startTagEl.style.display = 'inline-block';
            } else {
                startTagEl.style.display = 'none';
            }
        }
        if (startMsgEl) startMsgEl.textContent = startCommit.message;
    } else {
        if (startShaEl) startShaEl.textContent = "Sélectionnez...";
        if (startTagEl) startTagEl.style.display = 'none';
        if (startMsgEl) startMsgEl.textContent = "Cliquez sur un commit dans la colonne de départ";
    }

    if (endCommit) {
        const isHead = rnAllCommits.length > 0 && rnAllCommits[0].sha === endCommit.sha;
        if (endShaEl) endShaEl.textContent = isHead ? `HEAD (${endCommit.sha.substring(0, 7)})` : endCommit.sha.substring(0, 7);
        if (endTagEl) {
            if (endCommit.tag) {
                endTagEl.textContent = `🏷️ ${endCommit.tag}`;
                endTagEl.style.display = 'inline-block';
            } else {
                endTagEl.style.display = 'none';
            }
        }
        if (endMsgEl) endMsgEl.textContent = endCommit.message;
    } else {
        if (endShaEl) endShaEl.textContent = "Sélectionnez...";
        if (endTagEl) endTagEl.style.display = 'none';
        if (endMsgEl) endMsgEl.textContent = "Cliquez sur un commit dans la colonne d'arrivée";
    }

    // Calcul du nombre de commits dans l'intervalle sélectionné
    if (startCommit && endCommit) {
        const idxStart = rnAllCommits.findIndex(c => c.sha === rnSelectedStartSha);
        const idxEnd = rnAllCommits.findIndex(c => c.sha === rnSelectedEndSha);
        if (idxStart !== -1 && idxEnd !== -1) {
            const count = Math.abs(idxStart - idxEnd) + 1;
            if (intervalCountEl) intervalCountEl.textContent = `${count} commit(s) sélectionné(s)`;
        }
        if (genBtn) {
            genBtn.textContent = `⚡ Rédiger les Release Notes (${startCommit.sha.substring(0, 7)} ➔ ${endCommit.sha.substring(0, 7)})`;
            genBtn.disabled = false;
        }
    } else {
        if (intervalCountEl) intervalCountEl.textContent = "0 commit(s)";
        if (genBtn) {
            genBtn.textContent = "⚡ Rédiger les Release Notes";
            genBtn.disabled = true;
        }
    }
}

async function handleGenerateReleaseNotes() {
    if (!appApi) return;
    if (!rnSelectedStartSha || !rnSelectedEndSha) {
        showToast("Veuillez sélectionner un commit de départ et un commit d'arrivée !", "warning");
        return;
    }

    const loadingEl = document.getElementById('rn-loading');
    const resultArea = document.getElementById('rn-result-area');
    const genBtn = document.getElementById('rn-generate-btn');
    const rnErrBanner = document.getElementById('rn-error-banner');
    const rnErrText = document.getElementById('rn-error-text');

    if (rnErrBanner) rnErrBanner.style.display = 'none';
    if (rnErrText) rnErrText.textContent = '';
    if (loadingEl) {
        loadingEl.style.display = 'flex';
        const progressEl = document.getElementById('rn-progress-meta');
        if (progressEl) progressEl.textContent = '';
        const loadingText = loadingEl.querySelector('.loading-text');
        if (loadingText) {
            loadingText.textContent = `Extraction des commits (${rnSelectedStartSha.substring(0, 7)} ➔ ${rnSelectedEndSha.substring(0, 7)}) et synthèse par le LLM...`;
        }
    }
    if (resultArea) resultArea.style.display = 'none';
    if (genBtn) genBtn.disabled = true;

    activeGenerationCount++;
    try {
        const notes = await appApi.GetReleaseNotes(rnSelectedStartSha, rnSelectedEndSha);
        if (!notes || !notes.success) {
            const msg = notes?.error || "Erreur LLM";
            if (rnErrBanner) rnErrBanner.style.display = 'flex';
            if (rnErrText) rnErrText.textContent = msg;
            showToast("Échec génération release notes : " + msg, "error");
            return;
        }

        const countBadge = document.getElementById('rn-commit-count-badge');
        if (countBadge) countBadge.textContent = `${notes.commit_count || 0} commit(s) analysé(s)`;

        const rawArea = document.getElementById('rn-raw-markdown');
        if (rawArea) rawArea.value = notes.markdown || "";

        const renderedEl = document.getElementById('rn-rendered-html');
        if (renderedEl) {
            renderedEl.innerHTML = renderMarkdownBasic(notes.markdown || "");
        }

        if (resultArea) {
            resultArea.style.display = 'block';
            const scrollContainer = document.getElementById('view-release-notes');
            if (scrollContainer) {
                const containerTop = scrollContainer.getBoundingClientRect().top;
                const targetTop = resultArea.getBoundingClientRect().top;
                const offset = targetTop - containerTop + scrollContainer.scrollTop - 16;
                scrollContainer.scrollTo({ top: Math.max(0, offset), behavior: 'smooth' });
            }
        }
        showToast("Release notes rédigées avec succès !", "success");
    } catch (err) {
        if (isGenerationCanceledError(err)) {
            showToast("Génération des release notes annulée.", "warning");
        } else {
            const msg = err?.message || String(err);
            if (rnErrBanner) rnErrBanner.style.display = 'flex';
            if (rnErrText) rnErrText.textContent = msg;
            showToast("Erreur : " + msg, "error");
        }
    } finally {
        activeGenerationCount = Math.max(0, activeGenerationCount - 1);
        if (loadingEl) loadingEl.style.display = 'none';
        if (genBtn) genBtn.disabled = false;
    }
}

async function handleSaveReleaseNotes() {
    if (!appApi) return;
    const filename = document.getElementById('rn-filename-input')?.value?.trim() || "RELEASE_NOTES.md";
    const content = document.getElementById('rn-raw-markdown')?.value;

    if (!content) {
        showToast("Aucun contenu à enregistrer !", "warning");
        return;
    }

    try {
        await appApi.SaveReleaseNotesMarkdown(filename, content);
        showToast(`Fichier ${filename} enregistré avec succès à la racine !`, "success");
    } catch (err) {
        showToast("Erreur enregistrement : " + err, "error");
    }
}

// --------------------------------------------------------------------------
// 9b. RÉSOLUTION ASSISTÉE DES CONFLITS GIT
// --------------------------------------------------------------------------
async function refreshConflicts() {
    if (!appApi || !appApi.ListConflicts) return;
    const filesContainer = document.getElementById('conflicts-files-container');
    const countEl = document.getElementById('conflicts-file-count');
    const opBadge = document.getElementById('conflicts-operation-badge');
    const sidebarBadge = document.getElementById('sidebar-conflicts-badge');
    const resolveBtn = document.getElementById('conflicts-resolve-btn');

    try {
        const resp = await appApi.ListConflicts();
        const conflicts = (resp && resp.conflicts) ? resp.conflicts : [];
        currentConflictFiles = conflicts;

        if (countEl) countEl.textContent = conflicts.length;
        if (sidebarBadge) {
            if (conflicts.length > 0) {
                sidebarBadge.textContent = conflicts.length;
                sidebarBadge.style.display = 'inline-block';
            } else {
                sidebarBadge.style.display = 'none';
            }
        }
        const abortBtn = document.getElementById('conflicts-abort-btn');
        const oursBtn = document.getElementById('conflicts-take-ours-btn');
        const theirsBtn = document.getElementById('conflicts-take-theirs-btn');

        if (opBadge) {
            if (resp && resp.in_progress) {
                opBadge.textContent = `Opération en cours : ${resp.operation || 'merge'}`;
                opBadge.className = 'badge badge-warning';
                if (abortBtn) abortBtn.style.display = 'inline-flex';
            } else {
                opBadge.textContent = 'Aucune fusion en cours';
                opBadge.className = 'badge badge-info';
                if (abortBtn) abortBtn.style.display = 'none';
            }
        }

        if (!conflicts.length) {
            selectedConflictPath = "";
            if (filesContainer) {
                filesContainer.innerHTML = '<div class="empty-state">Aucun conflit Git actif dans ce dépôt.</div>';
            }
            if (resolveBtn) resolveBtn.disabled = true;
            if (oursBtn) oursBtn.disabled = true;
            if (theirsBtn) theirsBtn.disabled = true;
            const pathEl = document.getElementById('conflicts-selected-path');
            if (pathEl) pathEl.textContent = 'Sélectionnez un fichier en conflit';
            const typeBadge = document.getElementById('conflicts-type-badge');
            if (typeBadge) typeBadge.style.display = 'none';
            const resArea = document.getElementById('conflicts-resolution-area');
            if (resArea) resArea.style.display = 'none';
            const vscodePreview = document.getElementById('conflicts-vscode-preview');
            if (vscodePreview) vscodePreview.style.display = 'none';
            const placeholder = document.getElementById('conflicts-placeholder');
            if (placeholder) placeholder.style.display = 'block';
            return;
        }

        const previousSelectedPath = selectedConflictPath;
        if (!selectedConflictPath || !conflicts.some(c => c.path === selectedConflictPath)) {
            selectedConflictPath = conflicts[0].path;
        }

        if (filesContainer) {
            filesContainer.innerHTML = conflicts.map(cf => `
                <div class="diff-file-item ${cf.path === selectedConflictPath ? 'active' : ''}" data-conflict-path="${escapeHtml(cf.path)}">
                    <span class="diff-file-status text-warning">!</span>
                    <span class="diff-file-name" title="${escapeHtml(cf.path)}">${escapeHtml(cf.path)}</span>
                    <span class="diff-file-stat">${cf.section_count || 0} bloc(s)</span>
                </div>
            `).join('');

            filesContainer.querySelectorAll('.diff-file-item').forEach(item => {
                item.addEventListener('click', () => {
                    const p = item.dataset.conflictPath;
                    const found = currentConflictFiles.find(c => c.path === p);
                    if (found) selectConflictFile(found);
                });
            });
        }

        const selected = conflicts.find(c => c.path === selectedConflictPath) || conflicts[0];
        selectConflictFile(selected, selected && selected.path === previousSelectedPath);
    } catch (err) {
        if (filesContainer) {
            filesContainer.innerHTML = `<div class="empty-state">Erreur détection conflits : ${escapeHtml(err.toString())}</div>`;
        }
    }
}

function selectConflictFile(conflict, preserveIfVisible = false) {
    selectedConflictPath = conflict.path;
    const filesContainer = document.getElementById('conflicts-files-container');
    if (filesContainer) {
        filesContainer.querySelectorAll('.diff-file-item').forEach(el => {
            el.classList.toggle('active', el.dataset.conflictPath === conflict.path);
        });
    }
    const pathEl = document.getElementById('conflicts-selected-path');
    if (pathEl) pathEl.textContent = conflict.path;
    const typeBadge = document.getElementById('conflicts-type-badge');
    if (typeBadge) {
        typeBadge.textContent = conflict.conflict_type || 'both_modified';
        typeBadge.style.display = 'inline-flex';
    }
    const resolveBtn = document.getElementById('conflicts-resolve-btn');
    if (resolveBtn) {
        resolveBtn.disabled = !conflict.resolution_supported;
        resolveBtn.title = conflict.resolution_supported ? '' : (conflict.reason || 'Résolution assistée indisponible');
    }
    const oursBtn = document.getElementById('conflicts-take-ours-btn');
    const theirsBtn = document.getElementById('conflicts-take-theirs-btn');
    if (oursBtn) oursBtn.disabled = false;
    if (theirsBtn) theirsBtn.disabled = false;

    // Réinitialise l'ancienne proposition IA puis charge immédiatement la vue VS Code du fichier,
    // sauf lors d'un rafraîchissement sur le même fichier alors qu'une résolution est en cours d'édition.
    const resArea = document.getElementById('conflicts-resolution-area');
    const isEditingResolution = preserveIfVisible && resArea && resArea.style.display !== 'none';
    if (!isEditingResolution) {
        if (resArea) resArea.style.display = 'none';
        const errBanner = document.getElementById('conflicts-error-banner');
        if (errBanner) errBanner.style.display = 'none';
        loadConflictFilePreview(conflict);
    }
}

function parseConflictSegments(content) {
    const lines = (content || "").replace(/\r\n/g, '\n').split('\n');
    const segments = [];
    let textLines = [];
    let textStartLine = 1;
    let conflictIdx = 0;
    let i = 0;

    const flushText = () => {
        if (textLines.length > 0) {
            segments.push({ type: 'text', startLine: textStartLine, lines: textLines });
            textLines = [];
        }
    };

    while (i < lines.length) {
        if (lines[i].startsWith('<<<<<<<')) {
            const startIdx = i;
            const oursLabel = lines[i];
            const oursLines = [];
            let baseLabel = "";
            const baseLines = [];
            const theirsLines = [];
            let theirsLabel = "";
            let mode = 'ours';
            let sepLineIdx = -1;
            let endIdx = -1;

            let j = i + 1;
            while (j < lines.length) {
                const l = lines[j];
                if (mode === 'ours' && l.startsWith('|||||||')) {
                    baseLabel = l;
                    mode = 'base';
                } else if ((mode === 'ours' || mode === 'base') && l.startsWith('=======')) {
                    sepLineIdx = j;
                    mode = 'theirs';
                } else if (mode === 'theirs' && l.startsWith('>>>>>>>')) {
                    theirsLabel = l;
                    endIdx = j;
                    break;
                } else if (mode === 'ours') {
                    oursLines.push(l);
                } else if (mode === 'base') {
                    baseLines.push(l);
                } else {
                    theirsLines.push(l);
                }
                j++;
            }

            if (endIdx !== -1) {
                flushText();
                segments.push({
                    type: 'conflict',
                    index: conflictIdx++,
                    startLine: startIdx + 1,
                    endLine: endIdx + 1,
                    sepLine: sepLineIdx + 1,
                    oursLabel,
                    oursLines,
                    baseLabel,
                    baseLines,
                    theirsLabel,
                    theirsLines,
                });
                i = endIdx + 1;
                textStartLine = i + 1;
                continue;
            }
        }
        if (textLines.length === 0) {
            textStartLine = i + 1;
        }
        textLines.push(lines[i]);
        i++;
    }
    flushText();
    return segments;
}

function renderCodeLine(lineNum, text, extraClass = '') {
    return `<div class="vscode-code-line ${extraClass}"><span class="vscode-line-num">${lineNum}</span><span class="vscode-line-text">${escapeHtml(text)}</span></div>`;
}

function applyManualConflictChoice(conflictIndex, choice) {
    const segments = parseConflictSegments(currentConflictRawContent);
    const rebuilt = [];
    for (const seg of segments) {
        if (seg.type === 'text') {
            rebuilt.push(...seg.lines);
        } else if (seg.index === conflictIndex) {
            if (choice === 'ours') {
                rebuilt.push(...seg.oursLines);
            } else if (choice === 'theirs') {
                rebuilt.push(...seg.theirsLines);
            } else if (choice === 'both') {
                rebuilt.push(...seg.oursLines, ...seg.theirsLines);
            }
        } else {
            rebuilt.push(seg.oursLabel, ...seg.oursLines);
            if (seg.baseLabel) rebuilt.push(seg.baseLabel, ...seg.baseLines);
            rebuilt.push('=======', ...seg.theirsLines, seg.theirsLabel);
        }
    }
    currentConflictRawContent = rebuilt.join('\n');
    renderVSCodeConflictContent(selectedConflictPath, currentConflictRawContent, false);

    // Pré-remplit l'éditeur complet et affiche le bouton Appliquer
    const editor = document.getElementById('conflicts-resolved-editor');
    if (editor) editor.value = currentConflictRawContent;
    const resArea = document.getElementById('conflicts-resolution-area');
    if (resArea) resArea.style.display = 'block';
    showToast(`Conflit #${conflictIndex + 1} résolu (${choice === 'ours' ? 'Actuel' : choice === 'theirs' ? 'Entrant' : 'Les deux'}) — cliquez sur Appliquer pour enregistrer.`, "info");
}

function renderVSCodeConflictContent(filePath, content, truncated) {
    const previewBox = document.getElementById('conflicts-vscode-preview');
    const summaryEl = document.getElementById('conflicts-vscode-summary');
    const bodyEl = document.getElementById('conflicts-vscode-body');
    const placeholder = document.getElementById('conflicts-placeholder');
    if (!previewBox || !bodyEl) return;

    const segments = parseConflictSegments(content);
    const conflictCount = segments.filter(s => s.type === 'conflict').length;

    if (summaryEl) {
        let label = conflictCount > 0
            ? `${filePath} — ${conflictCount} conflit(s) détecté(s)`
            : `${filePath} — aucun marqueur de conflit restant`;
        if (truncated) label += " (aperçu tronqué)";
        summaryEl.textContent = label;
    }

    const htmlParts = [];
    for (const seg of segments) {
        if (seg.type === 'text') {
            seg.lines.forEach((line, idx) => {
                htmlParts.push(renderCodeLine(seg.startLine + idx, line));
            });
        } else {
            let lineCursor = seg.startLine;
            const blockLines = [];
            blockLines.push(renderCodeLine(lineCursor++, `${seg.oursLabel}  (Changement actuel — Ours)`, 'vscode-ours-header'));
            seg.oursLines.forEach(l => blockLines.push(renderCodeLine(lineCursor++, l, 'vscode-ours-line')));
            if (seg.baseLabel) {
                blockLines.push(renderCodeLine(lineCursor++, `${seg.baseLabel}  (Base commune)`, 'vscode-base-header'));
                seg.baseLines.forEach(l => blockLines.push(renderCodeLine(lineCursor++, l, 'vscode-base-line')));
            }
            blockLines.push(renderCodeLine(lineCursor++, '=======', 'vscode-sep-line'));
            seg.theirsLines.forEach(l => blockLines.push(renderCodeLine(lineCursor++, l, 'vscode-theirs-line')));
            blockLines.push(renderCodeLine(lineCursor++, `${seg.theirsLabel}  (Changement entrant — Theirs)`, 'vscode-theirs-header'));

            htmlParts.push(`
                <div class="vscode-conflict-block" data-conflict-index="${seg.index}">
                    <div class="vscode-codelens">
                        <span class="vscode-codelens-label">⚔️ Conflit #${seg.index + 1}</span>
                        <button type="button" class="vscode-codelens-btn" data-conflict-index="${seg.index}" data-choice="ours">Accepter actuel (Ours)</button>
                        <button type="button" class="vscode-codelens-btn" data-conflict-index="${seg.index}" data-choice="theirs">Accepter entrant (Theirs)</button>
                        <button type="button" class="vscode-codelens-btn" data-conflict-index="${seg.index}" data-choice="both">Accepter les deux</button>
                    </div>
                    ${blockLines.join('')}
                </div>
            `);
        }
    }

    bodyEl.innerHTML = htmlParts.join('');
    bodyEl.querySelectorAll('.vscode-codelens-btn').forEach(btn => {
        btn.addEventListener('click', () => {
            const idx = parseInt(btn.dataset.conflictIndex, 10);
            const choice = btn.dataset.choice;
            if (!Number.isNaN(idx) && choice) {
                applyManualConflictChoice(idx, choice);
            }
        });
    });

    previewBox.style.display = 'block';
    if (placeholder) placeholder.style.display = 'none';
}

async function loadConflictFilePreview(conflict) {
    const previewBox = document.getElementById('conflicts-vscode-preview');
    const summaryEl = document.getElementById('conflicts-vscode-summary');
    const bodyEl = document.getElementById('conflicts-vscode-body');
    const placeholder = document.getElementById('conflicts-placeholder');
    if (!appApi || !appApi.GetConflictFilePreview || !conflict) return;

    const targetPath = conflict.path;
    try {
        const preview = await appApi.GetConflictFilePreview(targetPath);
        if (selectedConflictPath !== targetPath) return; // L'utilisateur a changé de fichier entre-temps

        if (!preview || !preview.success) {
            if (previewBox) previewBox.style.display = 'none';
            if (placeholder) {
                placeholder.textContent = preview?.error
                    ? `Impossible de lire '${targetPath}' : ${preview.error}`
                    : `Aperçu indisponible pour '${targetPath}'.`;
                placeholder.style.display = 'block';
            }
            return;
        }

        if (preview.is_binary) {
            if (summaryEl) summaryEl.textContent = `${targetPath} — Fichier binaire`;
            if (bodyEl) {
                bodyEl.innerHTML = '<div class="empty-state">Fichier binaire : utilisez « Garder Ours » ou « Garder Theirs » ci-dessus pour choisir la version à conserver.</div>';
            }
            if (previewBox) previewBox.style.display = 'block';
            if (placeholder) placeholder.style.display = 'none';
            return;
        }

        currentConflictRawContent = preview.content || "";
        renderVSCodeConflictContent(targetPath, currentConflictRawContent, !!preview.truncated);
    } catch (err) {
        if (previewBox) previewBox.style.display = 'none';
        if (placeholder) {
            placeholder.textContent = `Erreur chargement aperçu : ${err?.message || err}`;
            placeholder.style.display = 'block';
        }
    }
}

async function handleResolveConflict() {
    if (!appApi || !selectedConflictPath) return;
    const loadingEl = document.getElementById('conflicts-loading');
    const errBanner = document.getElementById('conflicts-error-banner');
    const errText = document.getElementById('conflicts-error-text');
    const resArea = document.getElementById('conflicts-resolution-area');
    const placeholder = document.getElementById('conflicts-placeholder');
    const resolveBtn = document.getElementById('conflicts-resolve-btn');

    if (loadingEl) loadingEl.style.display = 'flex';
    const progressEl = document.getElementById('conflicts-progress-meta');
    if (progressEl) progressEl.textContent = '';
    if (errBanner) errBanner.style.display = 'none';
    if (errText) errText.textContent = '';
    if (resArea) resArea.style.display = 'none';
    if (placeholder) placeholder.style.display = 'none';
    if (resolveBtn) resolveBtn.disabled = true;

    activeGenerationCount++;
    try {
        const res = await appApi.ResolveConflict(selectedConflictPath);
        if (!res || !res.success) {
            const msg = res?.error || "Échec de la résolution par l'IA";
            if (errBanner) errBanner.style.display = 'flex';
            if (errText) errText.textContent = msg;
            showToast("Erreur résolution : " + msg, "error");
            return;
        }

        const sectionsEl = document.getElementById('conflicts-sections-list');
        if (sectionsEl) {
            const sections = res.sections || [];
            sectionsEl.innerHTML = sections.map(sec => `
                <div class="conflict-section-card">
                    <div class="conflict-section-header">
                        <span>Section #${(sec.section_index ?? 0) + 1} (lignes ${sec.start_line}–${sec.end_line})</span>
                    </div>
                    ${sec.explanation ? `<div class="conflict-section-explanation">${escapeHtml(sec.explanation)}</div>` : ''}
                    <div class="conflict-diff-grid">
                        <div class="conflict-code-box">
                            <div class="conflict-code-title">OURS (branche courante)</div>
                            <pre>${escapeHtml(sec.ours || '')}</pre>
                        </div>
                        <div class="conflict-code-box">
                            <div class="conflict-code-title">THEIRS (branche entrante)</div>
                            <pre>${escapeHtml(sec.theirs || '')}</pre>
                        </div>
                        <div class="conflict-code-box">
                            <div class="conflict-code-title">✨ Proposition IA</div>
                            <pre>${escapeHtml(sec.resolved_code || '')}</pre>
                        </div>
                    </div>
                </div>
            `).join('');
        }

        const editor = document.getElementById('conflicts-resolved-editor');
        if (editor) editor.value = res.resolved_full_content || '';

        if (resArea) resArea.style.display = 'block';
        showToast(`Proposition générée pour ${selectedConflictPath}`, "success");
    } catch (err) {
        if (isGenerationCanceledError(err)) {
            showToast("Résolution du conflit annulée.", "warning");
        } else {
            const msg = err?.message || String(err);
            if (errBanner) errBanner.style.display = 'flex';
            if (errText) errText.textContent = msg;
            showToast("Erreur résolution : " + msg, "error");
        }
    } finally {
        activeGenerationCount = Math.max(0, activeGenerationCount - 1);
        if (loadingEl) loadingEl.style.display = 'none';
        if (resolveBtn) resolveBtn.disabled = false;
    }
}

async function handleApplyConflictResolution() {
    if (!appApi || !selectedConflictPath) return;
    const editor = document.getElementById('conflicts-resolved-editor');
    const resolvedContent = editor ? editor.value : '';
    if (!resolvedContent && resolvedContent !== "") return;

    try {
        const res = await appApi.ApplyConflictResolution(selectedConflictPath, resolvedContent);
        if (res && res.success) {
            showToast(res.message || `Conflit résolu pour ${selectedConflictPath}`, "success");
            await refreshAll();
        } else {
            showToast("Échec application résolution : " + (res?.error || "Inconnu"), "error");
        }
    } catch (err) {
        showToast("Erreur application résolution : " + (err?.message || err), "error");
    }
}

async function handleTakeSide(side) {
    if (!appApi || !selectedConflictPath) return;
    try {
        const res = await appApi.TakeSide(selectedConflictPath, side);
        if (res && res.success) {
            showToast(res.message || `Version '${side}' conservée pour ${selectedConflictPath}`, "success");
            await refreshAll();
        } else {
            showToast("Échec conservation version : " + (res?.error || "Inconnu"), "error");
        }
    } catch (err) {
        showToast("Erreur conservation version : " + (err?.message || err), "error");
    }
}

async function handleAbortOperation() {
    if (!appApi) return;
    try {
        const res = await appApi.AbortOperation();
        if (res && res.success) {
            showToast(res.message || "Opération Git annulée avec succès.", "success");
            await refreshAll();
        } else {
            showToast("Échec annulation : " + (res?.error || "Inconnu"), "error");
        }
    } catch (err) {
        showToast("Erreur annulation : " + (err?.message || err), "error");
    }
}

// --------------------------------------------------------------------------
// 10. CONFIGURATION & DIAGNOSTICS
// --------------------------------------------------------------------------
// --------------------------------------------------------------------------
// 10. CONFIGURATION & DIAGNOSTICS PYTHON ET OLLAMA (COPIE CONFORME CLI)
// --------------------------------------------------------------------------
async function checkPythonStatus() {
    if (!appApi) return;
    const backendLabel = document.getElementById('sidebar-backend-label');
    const backendSub = document.getElementById('sidebar-backend-sub');
    const backendDot = document.getElementById('sidebar-backend-dot');
    const errBanner = document.getElementById('python-error-banner');
    const errDetail = document.getElementById('python-error-detail');

    try {
        const report = await appApi.VerifyPythonEnvironment();
        if (report && report.success) {
            if (backendLabel) backendLabel.textContent = `Python ${report.version || "OK"}`;
            if (backendSub) backendSub.textContent = report.mode ? `Mode ${report.mode}` : "Backend opérationnel";
            if (backendDot) {
                backendDot.classList.remove('dot-error');
                backendDot.style.background = '#34d399';
            }
            if (errBanner) errBanner.style.display = 'none';
        } else {
            const reason = (report && report.missing_deps && report.missing_deps.length > 0)
                ? `Dépendance(s) manquante(s) : ${report.missing_deps.join(', ')}`
                : (report?.app_load_error || "Interpréteur non configuré ou invalide");

            if (backendLabel) backendLabel.textContent = "Erreur Python";
            if (backendSub) backendSub.textContent = "Backend non opérationnel";
            if (backendDot) {
                backendDot.classList.add('dot-error');
                backendDot.style.background = '#ef4444';
            }
            if (errBanner) {
                errBanner.style.display = 'flex';
                if (errDetail) errDetail.textContent = reason;
            }
        }
    } catch (err) {
        if (backendLabel) backendLabel.textContent = "Erreur Python";
        if (backendSub) backendSub.textContent = "Échec du diagnostic";
        if (backendDot) {
            backendDot.classList.add('dot-error');
            backendDot.style.background = '#ef4444';
        }
        if (errBanner) {
            errBanner.style.display = 'flex';
            if (errDetail) errDetail.textContent = err.toString();
        }
    }
}

const RECOMMENDED_OLLAMA_MODELS = ["gemma4:26b", "gemma4:12b"];
let cachedOllamaModels = [];

function populateModelSelect(models, currentModel, serverChecked = false) {
    const selectEl = document.getElementById('cfg-model');
    const customInput = document.getElementById('cfg-model-custom');
    const hintEl = document.getElementById('cfg-model-hint');
    if (!selectEl) return;

    const cleanCurrent = (currentModel || "").trim();
    const list = Array.isArray(models) ? models.filter(Boolean) : [];
    const options = [];
    const seen = new Set();

    const pushOption = (value, label) => {
        if (!value || seen.has(value)) return;
        seen.add(value);
        options.push({ value, label });
    };

    if (list.length > 0) {
        if (cleanCurrent && !list.includes(cleanCurrent)) {
            const suffix = serverChecked ? " (actuel — absent du serveur)" : " (actuel)";
            pushOption(cleanCurrent, `${cleanCurrent}${suffix}`);
        }
        list.forEach(m => pushOption(m, m));
        if (hintEl) {
            hintEl.textContent = `${list.length} modèle(s) détecté(s) sur le serveur Ollama.`;
        }
    } else {
        if (cleanCurrent) {
            pushOption(cleanCurrent, `${cleanCurrent} (actuel)`);
        }
        RECOMMENDED_OLLAMA_MODELS.forEach(m => pushOption(m, `${m} (recommandé)`));
        if (hintEl) {
            hintEl.textContent = serverChecked
                ? "Serveur Ollama injoignable ou aucun modèle installé : modèles recommandés proposés."
                : "Cliquez sur 🔄 pour charger les modèles installés sur le serveur Ollama.";
        }
    }

    selectEl.innerHTML =
        options.map(o => `<option value="${escapeHtml(o.value)}">${escapeHtml(o.label)}</option>`).join('') +
        `<option value="__custom__">✏️ Autre modèle (saisie manuelle)...</option>`;

    if (cleanCurrent && seen.has(cleanCurrent)) {
        selectEl.value = cleanCurrent;
    } else if (options.length > 0) {
        selectEl.value = options[0].value;
    }

    if (customInput) {
        customInput.style.display = selectEl.value === '__custom__' ? 'block' : 'none';
        if (selectEl.value !== '__custom__') customInput.value = '';
    }
}

function getSelectedModelValue() {
    const selectEl = document.getElementById('cfg-model');
    const customInput = document.getElementById('cfg-model-custom');
    if (!selectEl) return "";
    if (selectEl.value === '__custom__') {
        return customInput?.value?.trim() || "";
    }
    return selectEl.value.trim();
}

function selectModelInDropdown(modelName) {
    const clean = (modelName || "").trim();
    if (!clean) return;
    if (!cachedOllamaModels.includes(clean)) {
        populateModelSelect(cachedOllamaModels, clean, cachedOllamaModels.length > 0);
    } else {
        const selectEl = document.getElementById('cfg-model');
        const customInput = document.getElementById('cfg-model-custom');
        if (selectEl) selectEl.value = clean;
        if (customInput) {
            customInput.style.display = 'none';
            customInput.value = '';
        }
    }
}

async function refreshOllamaModels(silent = true) {
    if (!appApi || !appApi.PingOllama) return;
    const refreshBtn = document.getElementById('cfg-refresh-models-btn');
    const current = getSelectedModelValue();
    if (refreshBtn) refreshBtn.disabled = true;

    try {
        const ping = await appApi.PingOllama();
        if (ping && (ping.available || ping.reachable) && Array.isArray(ping.installed_models)) {
            cachedOllamaModels = ping.installed_models;
            populateModelSelect(cachedOllamaModels, current, true);
            if (!silent) {
                showToast(`${cachedOllamaModels.length} modèle(s) chargé(s) depuis Ollama.`, "success");
            }
        } else {
            cachedOllamaModels = [];
            populateModelSelect([], current, true);
            if (!silent) {
                showToast("Serveur Ollama injoignable : liste non actualisée.", "warning");
            }
        }
    } catch (err) {
        cachedOllamaModels = [];
        populateModelSelect([], current, true);
        if (!silent) {
            showToast("Erreur récupération modèles Ollama : " + err, "error");
        }
    } finally {
        if (refreshBtn) refreshBtn.disabled = false;
    }
}

async function loadConfig() {
    if (!appApi) return;
    try {
        await syncDevModeUI();
        const cfg = await appApi.GetConfig();
        if (!cfg) return;
        lastLoadedConfig = cfg;

        document.getElementById('cfg-base-url').value = cfg.ollama_base_url || "";
        populateModelSelect(cachedOllamaModels, cfg.ollama_model || "", false);
        document.getElementById('cfg-timeout').value = cfg.timeout_s || 30;
        document.getElementById('cfg-docker-llm').checked = !!cfg.docker_llm;

        // Mode IA : Ollama vs Clé API Cloud
        const provider = (cfg.llm_provider || 'ollama').toLowerCase();
        const isCloud = provider !== '' && provider !== 'ollama';
        const modeSelect = document.getElementById('cfg-llm-mode');
        if (modeSelect) modeSelect.value = isCloud ? 'cloud' : 'ollama';
        updateLLMModeUI(isCloud);

        const keyStatusEl = document.getElementById('cfg-llm-key-status');
        const hasKey = !!(cfg.llm_api_key_set || cfg.openai_api_key_set || cfg.anthropic_api_key_set);
        if (keyStatusEl) {
            if (hasKey) {
                keyStatusEl.style.display = 'inline-block';
                keyStatusEl.className = 'badge badge-success';
                keyStatusEl.textContent = isCloud ? `Clé configurée (${provider})` : 'Clé enregistrée';
            } else {
                keyStatusEl.style.display = 'none';
            }
        }
        populateCloudModelSelect(cachedCloudModels, cfg.llm_model || "", false);
        const llmBaseUrlEl = document.getElementById('cfg-llm-base-url');
        if (llmBaseUrlEl) llmBaseUrlEl.value = cfg.llm_base_url || "";
        const llmKeyInput = document.getElementById('cfg-llm-api-key');
        if (llmKeyInput) llmKeyInput.value = "";
        const llmSaveRes = document.getElementById('cfg-llm-save-result');
        if (llmSaveRes) llmSaveRes.textContent = "";
        const mockInterfaceEl = document.getElementById('cfg-mock-interface');
        if (mockInterfaceEl) mockInterfaceEl.checked = !!cfg.mock_interface;
        const mockAIEl = document.getElementById('cfg-mock-ai');
        if (mockAIEl) mockAIEl.checked = !!cfg.mock_ai;
        document.getElementById('cfg-notifications').checked = !!cfg.enable_notifications;

        // Configuration Python
        const pyInput = document.getElementById('cfg-python-bin');
        if (pyInput) pyInput.value = cfg.python_bin || "";

        const resolvedBinEl = document.getElementById('cfg-py-resolved-bin');
        if (resolvedBinEl) resolvedBinEl.textContent = cfg.resolved_python_bin || "Non résolu";

        const pyModeEl = document.getElementById('cfg-py-mode');
        if (pyModeEl) {
            pyModeEl.textContent = cfg.python_bin ? "Personnalisé (PYTHON_BIN)" : "Automatique (.venv)";
        }

        await updateDockerStatusAndLogs(true);
        await updatePythonBadgeInConfig();
        await refreshOllamaModels(true);
    } catch (err) {
        console.error("Erreur chargement config :", err);
    }
}

async function updatePythonBadgeInConfig() {
    if (!appApi) return;
    const badge = document.getElementById('cfg-py-badge');
    try {
        const report = await appApi.VerifyPythonEnvironment();
        if (badge) {
            if (report && report.success) {
                badge.className = 'badge badge-success';
                badge.textContent = `Opérationnel (Python ${report.version})`;
            } else {
                badge.className = 'badge badge-danger';
                badge.textContent = 'Invalide';
            }
        }
    } catch (_) {
        if (badge) {
            badge.className = 'badge badge-danger';
            badge.textContent = 'Inaccessible';
        }
    }
}

async function handleTestPythonCandidate() {
    if (!appApi) return;
    const input = document.getElementById('cfg-python-bin')?.value?.trim() || "";
    const isAuto = input === "";
    showToast("Vérification de l'interpréteur candidat en cours...", "info");

    try {
        const report = await appApi.VerifyPythonCandidate(input, isAuto);
        if (report && report.success) {
            showToast(`Interpréteur validé ! (Python ${report.version})`, "success");
        } else {
            const err = (report?.missing_deps?.length > 0)
                ? `Dépendances manquantes : ${report.missing_deps.join(', ')}`
                : (report?.app_load_error || "Erreur inconnue");
            showToast(`Candidat invalide : ${err}`, "error");
        }
    } catch (err) {
        showToast(`Échec du test : ${err}`, "error");
    }
}

async function handleSavePythonBin() {
    if (!appApi) return;
    const input = document.getElementById('cfg-python-bin')?.value?.trim() || "";
    const isAuto = input === "";

    try {
        const res = await appApi.SavePythonBin(input, isAuto);
        if (res && res.success) {
            showToast("Interpréteur Python enregistré et validé !", "success");
            await loadConfig();
            await checkPythonStatus();
            await refreshDashboard();
        } else {
            showToast("Modification refusée : " + (res?.error || "Candidat invalide"), "error");
        }
    } catch (err) {
        showToast("Erreur modification Python : " + err, "error");
    }
}

async function handleDiagnosePython() {
    if (!appApi) return;
    const reportBox = document.getElementById('cfg-py-report-card');
    if (!reportBox) return;

    reportBox.style.display = 'block';
    reportBox.innerHTML = '<span class="text-muted">Analyse approfondie de l\'environnement Python et des dépendances en cours...</span>';

    try {
        const report = await appApi.VerifyPythonEnvironment();
        if (report && report.success) {
            reportBox.innerHTML = `
                <div style="color: #34d399; font-weight: 600; margin-bottom: 6px;">✔ Environnement Python validé et complet</div>
                <div><strong>Exécutable :</strong> <code class="font-mono text-cyan">${escapeHtml(report.executable)}</code></div>
                <div><strong>Version :</strong> Python ${escapeHtml(report.version)}</div>
                <div><strong>Mode d'attribution :</strong> ${escapeHtml(report.mode || "Automatique")}</div>
                <div><strong>Dépendances requises :</strong> <span class="badge badge-success">Toutes installées (GitPython, PyYAML)</span></div>
                <div><strong>Module Backend :</strong> <span class="badge badge-success">Succès (backend_python)</span></div>
            `;
        } else {
            const missing = report?.missing_deps || [];
            const loadErr = report?.app_load_error || "Inconnu";
            reportBox.innerHTML = `
                <div style="color: #f87171; font-weight: 600; margin-bottom: 6px;">❌ Environnement Python non conforme</div>
                <div><strong>Exécutable :</strong> <code>${escapeHtml(report?.executable || "Introuvable")}</code></div>
                ${missing.length > 0 ? `<div><strong class="text-danger">Dépendances manquantes :</strong> ${escapeHtml(missing.join(', '))}</div>` : ''}
                ${loadErr ? `<div><strong class="text-danger">Erreur backend :</strong> ${escapeHtml(loadErr)}</div>` : ''}
                <div class="text-muted" style="margin-top: 8px; font-size: 11px;">
                    Astuce : utilisez le bouton <code>~/monenv</code> ci-dessus ou lancez <code>python scripts/setup_python_env.py</code>.
                </div>
            `;
        }
    } catch (err) {
        reportBox.innerHTML = `<div style="color: #f87171;">Échec du diagnostic : ${escapeHtml(err.toString())}</div>`;
    }
}

// --------------------------------------------------------------------------
// GESTION AVANCÉE DU CONTENEUR DOCKER & JOURNAUX D'EXÉCUTION
// --------------------------------------------------------------------------

function startDockerPolling() {
    stopDockerPolling();
    dockerPollTimer = setInterval(async () => {
        const autoRefreshChecked = document.getElementById('cfg-docker-log-autorefresh')?.checked ?? false;
        if (!autoRefreshChecked) {
            stopDockerPolling();
            return;
        }
        await updateDockerStatusAndLogs(true);
    }, 5000);
}

function startActiveDockerWatch() {
    stopDockerPolling();
    let checks = 0;
    dockerPollTimer = setInterval(async () => {
        checks++;
        const status = await updateDockerStatusAndLogs(true);
        if ((status && status.is_ready) || checks >= 15) {
            const autoChecked = document.getElementById('cfg-docker-log-autorefresh')?.checked ?? false;
            if (!autoChecked) {
                stopDockerPolling();
            }
        }
    }, 3000);
}

function stopDockerPolling() {
    if (dockerPollTimer) {
        clearInterval(dockerPollTimer);
        dockerPollTimer = null;
    }
}

function inferDockerStateFromLogs(logsRaw) {
    const result = {
        is_ready: false,
        is_pulling: false,
        health: 'starting',
        pull_info: '',
        status_text: ''
    };
    if (!logsRaw || !logsRaw.trim()) return result;

    const lines = logsRaw.split('\n').map(l => l.trim()).filter(Boolean);
    let lastWaitingIdx = -1;
    let lastPullStartIdx = -1;
    let lastAlreadyPresentIdx = -1;
    let lastPullSuccessIdx = -1;
    let lastErrorIdx = -1;
    let lastPullLine = '';

    for (let i = 0; i < lines.length; i++) {
        const lower = lines[i].toLowerCase();
        if (lower.includes('waiting for ollama server')) {
            lastWaitingIdx = i;
        } else if (lower.includes('pulling model ')) {
            lastPullStartIdx = i;
            lastPullLine = lines[i];
        } else if (lower.includes('already present')) {
            lastAlreadyPresentIdx = i;
        } else if (lastPullStartIdx !== -1 && i > lastPullStartIdx && /\bsuccess\b/.test(lower)) {
            lastPullSuccessIdx = i;
        } else if (lower.includes('erreur : impossible de télécharger') || lower.includes('erreur : le serveur ollama')) {
            lastErrorIdx = i;
        } else if (lastPullStartIdx !== -1 && i > lastPullStartIdx && (lower.includes('pulling') || lower.includes('downloading') || lower.includes('verifying') || lower.includes('writing manifest') || lower.includes('%'))) {
            lastPullLine = lines[i];
        }
    }

    if (lastErrorIdx > lastPullStartIdx && lastErrorIdx > lastAlreadyPresentIdx && lastErrorIdx > lastWaitingIdx) {
        result.health = 'unhealthy';
        result.status_text = lines[lastErrorIdx];
        return result;
    }

    if (lastAlreadyPresentIdx !== -1 && lastAlreadyPresentIdx > lastWaitingIdx && lastAlreadyPresentIdx > lastPullStartIdx) {
        result.is_ready = true;
        result.health = 'healthy';
        result.status_text = 'Serveur Ollama prêt à répondre';
        return result;
    }

    if (lastPullStartIdx !== -1 && lastPullStartIdx >= lastWaitingIdx) {
        if (lastPullSuccessIdx > lastPullStartIdx) {
            result.is_ready = true;
            result.health = 'healthy';
            result.status_text = 'Modèle téléchargé — Serveur Ollama prêt';
        } else {
            result.is_pulling = true;
            result.health = 'starting';
            result.pull_info = lastPullLine || 'Téléchargement du modèle en cours...';
            result.status_text = 'Téléchargement du modèle en cours...';
        }
        return result;
    }

    return result;
}

async function updateDockerStatusAndLogs(shouldFetchLogs = false) {
    if (!appApi) return;
    const pulseEl = document.getElementById('cfg-docker-pulse');
    const badgeEl = document.getElementById('cfg-docker-badge');
    const stateIconEl = document.getElementById('cfg-docker-state-icon');
    const statusTextEl = document.getElementById('cfg-docker-status-text');
    const subTextEl = document.getElementById('cfg-docker-sub-text');
    const pullBoxEl = document.getElementById('cfg-docker-pull-box');
    const pullInfoEl = document.getElementById('cfg-docker-pull-info');
    const metaModelEl = document.getElementById('cfg-docker-meta-model');
    const metaCidEl = document.getElementById('cfg-docker-meta-cid');
    const metaHealthEl = document.getElementById('cfg-docker-meta-health');
    const metaStateEl = document.getElementById('cfg-docker-meta-state');
    const kpiDocker = document.getElementById('kpi-docker-status');

    try {
        const status = await appApi.DockerOllamaStatus();
        if (!status) return;

        // Le pont Go ne retourne que success/running/container_id : on déduit l'état réel
        // du conteneur depuis ses propres logs (entrypoint.sh), jamais via PingOllama()
        // qui pourrait interroger un autre serveur Ollama configuré dans le .env.
        if (status.running && typeof status.is_ready === 'undefined' && typeof status.is_pulling === 'undefined') {
            status.state = status.state || 'running';
            if (appApi.GetDockerLogs) {
                try {
                    const logsRes = await appApi.GetDockerLogs(150);
                    if (logsRes && logsRes.success) {
                        const inferred = inferDockerStateFromLogs(logsRes.logs || '');
                        status.is_ready = inferred.is_ready;
                        status.is_pulling = inferred.is_pulling;
                        status.health = status.health || inferred.health;
                        if (inferred.pull_info) status.pull_info = inferred.pull_info;
                        if (inferred.status_text) status.status_text = inferred.status_text;
                    }
                } catch (_) {
                    // En cas d'échec de lecture des logs, on reste en état d'initialisation
                }
            }
        }

        // Modèle cible et conteneur
        if (metaModelEl) metaModelEl.textContent = getSelectedModelValue() || status.target_model || "—";
        if (metaCidEl) metaCidEl.textContent = status.container_id ? status.container_id.substring(0, 12) : "Aucun";

        // État de santé
        if (metaHealthEl) {
            if (status.health === 'healthy') {
                metaHealthEl.innerHTML = '<span class="text-green font-semibold">🟢 Sain (Healthy)</span>';
            } else if (status.health === 'starting') {
                metaHealthEl.innerHTML = '<span class="text-yellow">⏳ Démarrage (Starting)</span>';
            } else if (status.health === 'unhealthy') {
                metaHealthEl.innerHTML = '<span class="text-danger">🔴 Anomalie (Unhealthy)</span>';
            } else {
                metaHealthEl.textContent = status.health || 'Non configuré';
            }
        }

        // État Docker brut
        if (metaStateEl) {
            metaStateEl.textContent = status.state || (status.running ? 'running' : 'exited');
        }

        // Gestion fine de l'état (prêt, téléchargement, démarrage, arrêté)
        if (status.is_pulling) {
            if (pulseEl) pulseEl.className = 'pulse-indicator pulse-pulling';
            if (badgeEl) {
                badgeEl.className = 'badge badge-info';
                badgeEl.textContent = 'Téléchargement du modèle...';
            }
            if (stateIconEl) stateIconEl.textContent = '📥';
            if (statusTextEl) statusTextEl.textContent = status.status_text || 'Téléchargement du modèle en cours...';
            if (subTextEl) subTextEl.textContent = "Le conteneur télécharge les couches du modèle Ollama";
            if (pullBoxEl) pullBoxEl.style.display = 'flex';
            if (pullInfoEl) pullInfoEl.textContent = status.pull_info || "Téléchargement en cours...";
            if (kpiDocker) {
                kpiDocker.textContent = "Téléchargement...";
                kpiDocker.style.color = "#38bdf8";
            }
        } else if (status.is_ready) {
            if (pulseEl) pulseEl.className = 'pulse-indicator pulse-ready';
            if (badgeEl) {
                badgeEl.className = 'badge badge-success';
                badgeEl.textContent = 'Opérationnel & Prêt';
            }
            if (stateIconEl) stateIconEl.textContent = '🟢';
            if (statusTextEl) statusTextEl.textContent = status.status_text || 'Serveur Ollama prêt à répondre';
            if (subTextEl) subTextEl.textContent = "Le démon et le modèle sont chargés et prêts";
            if (pullBoxEl) pullBoxEl.style.display = 'none';
            const feedbackEl = document.getElementById('cfg-docker-action-feedback');
            if (feedbackEl && feedbackEl.textContent.includes('Initialisation en cours')) {
                feedbackEl.textContent = "";
            }
            if (kpiDocker) {
                kpiDocker.textContent = "Actif (Prêt)";
                kpiDocker.style.color = "#34d399";
            }
        } else if (status.running) {
            if (pulseEl) pulseEl.className = 'pulse-indicator pulse-starting';
            if (badgeEl) {
                badgeEl.className = 'badge badge-warning';
                badgeEl.textContent = 'Initialisation...';
            }
            if (stateIconEl) stateIconEl.textContent = '⏳';
            if (statusTextEl) statusTextEl.textContent = status.status_text || 'Conteneur actif, initialisation du démon...';
            if (subTextEl) subTextEl.textContent = "Attente de la disponibilité de l'API Ollama";
            if (pullBoxEl) pullBoxEl.style.display = 'none';
            if (kpiDocker) {
                kpiDocker.textContent = "Démarrage...";
                kpiDocker.style.color = "#fbbf24";
            }
        } else {
            if (pulseEl) pulseEl.className = 'pulse-indicator pulse-stopped';
            if (badgeEl) {
                badgeEl.className = 'badge badge-danger';
                badgeEl.textContent = 'Arrêté';
            }
            if (stateIconEl) stateIconEl.textContent = '⏹';
            if (statusTextEl) statusTextEl.textContent = status.status_text || 'Conteneur Ollama arrêté';
            if (subTextEl) subTextEl.textContent = "Cliquez sur Démarrer ci-dessous pour lancer l'orchestration";
            if (pullBoxEl) pullBoxEl.style.display = 'none';
            if (kpiDocker) {
                kpiDocker.textContent = "Inactif";
                kpiDocker.style.color = "var(--text-muted)";
            }
        }

        // Si demandé, rafraîchir les logs
        if (shouldFetchLogs) {
            await fetchDockerLogs();
        }
        return status;
    } catch (err) {
        if (badgeEl) {
            badgeEl.className = 'badge badge-danger';
            badgeEl.textContent = 'Erreur Docker';
        }
        if (pulseEl) pulseEl.className = 'pulse-indicator pulse-error';
        if (statusTextEl) statusTextEl.textContent = 'Démon Docker inaccessible ou arrêté';
        if (subTextEl) subTextEl.textContent = err.toString();
        return null;
    }
}

async function fetchDockerLogs() {
    if (!appApi || !appApi.GetDockerLogs) return;
    const terminal = document.getElementById('cfg-docker-logs-terminal');
    const timestampEl = document.getElementById('cfg-docker-logs-timestamp');
    const linesSelect = document.getElementById('cfg-docker-log-lines');
    const autoScroll = document.getElementById('cfg-docker-log-autoscroll')?.checked ?? true;
    const lines = parseInt(linesSelect?.value || "100", 10);

    try {
        const res = await appApi.GetDockerLogs(lines);
        if (res && res.success) {
            if (timestampEl) {
                const now = new Date();
                timestampEl.textContent = `Actualisé à ${now.toLocaleTimeString()}`;
            }

            if (terminal) {
                const logsRaw = res.logs || "";
                if (!logsRaw.trim()) {
                    terminal.textContent = "Aucun log disponible pour le service ollama (conteneur arrêté ou sans sortie).";
                } else {
                    terminal.innerHTML = formatDockerLogsHtml(logsRaw);
                    if (autoScroll) {
                        const wrap = terminal.parentElement;
                        if (wrap) wrap.scrollTop = wrap.scrollHeight;
                    }
                }
            }
        } else if (terminal) {
            terminal.textContent = `Erreur récupération logs : ${res?.error || "Inconnue"}`;
        }
    } catch (err) {
        if (terminal) {
            terminal.textContent = `Erreur communication backend : ${err}`;
        }
    }
}

function formatDockerLogsHtml(raw) {
    const lines = raw.split('\n');
    return lines.map(line => {
        if (!line.trim()) return '';
        const escaped = escapeHtml(line);
        const lower = line.toLowerCase();

        let extraClass = '';
        if (lower.includes('pulling') || lower.includes('downloading') || lower.includes('%') || lower.includes('verifying')) {
            extraClass = ' log-pull';
        } else if (lower.includes('ready') || lower.includes('already present') || lower.includes('success') || lower.includes('health check passed')) {
            extraClass = ' log-ready';
        } else if (lower.includes('error') || lower.includes('failed') || lower.includes('fatal') || lower.includes('erreur')) {
            extraClass = ' log-error';
        }

        const tsMatch = escaped.match(/^(\d{4}-\d{2}-\d{2}T[^\s]+)\s(.*)$/);
        if (tsMatch) {
            return `<span class="log-line${extraClass}"><span class="log-timestamp">${tsMatch[1]}</span>${tsMatch[2]}</span>`;
        }

        return `<span class="log-line${extraClass}">${escaped}</span>`;
    }).join('');
}

async function handleStartDocker() {
    if (!appApi) return;
    const feedback = document.getElementById('cfg-docker-action-feedback');
    if (feedback) feedback.textContent = "Lancement de docker compose up...";
    showToast("Démarrage du conteneur Ollama...", "info");

    try {
        const res = await appApi.StartDockerOllama();
        if (res && res.success) {
            showToast("Conteneur Ollama démarré !", "success");
            if (feedback) feedback.textContent = "Conteneur démarré ! Initialisation en cours...";
            await updateDockerStatusAndLogs(true);
            startActiveDockerWatch();
        } else {
            showToast("Échec démarrage Docker : " + (res?.error || "Vérifier docker compose"), "error");
            if (feedback) feedback.textContent = "Échec du démarrage";
        }
    } catch (err) {
        showToast("Erreur : " + err, "error");
        if (feedback) feedback.textContent = "Erreur : " + err;
    }
}

async function handleRestartDocker() {
    if (!appApi) return;
    const feedback = document.getElementById('cfg-docker-action-feedback');
    if (feedback) feedback.textContent = "Redémarrage du service ollama...";
    showToast("Redémarrage du conteneur Ollama...", "info");

    try {
        const res = await appApi.RestartDockerOllama();
        if (res && res.success) {
            showToast("Conteneur Ollama redémarré !", "success");
            if (feedback) feedback.textContent = "Redémarrage effectué";
            await updateDockerStatusAndLogs(true);
            startActiveDockerWatch();
        } else {
            showToast("Échec redémarrage Docker : " + (res?.error || "Inconnu"), "error");
            if (feedback) feedback.textContent = "Échec redémarrage";
        }
    } catch (err) {
        showToast("Erreur : " + err, "error");
        if (feedback) feedback.textContent = "Erreur : " + err;
    }
}

async function handleStopDocker() {
    if (!appApi) return;
    const feedback = document.getElementById('cfg-docker-action-feedback');
    if (feedback) feedback.textContent = "Arrêt de docker compose down...";
    showToast("Arrêt du conteneur Ollama...", "info");
    stopDockerPolling();

    try {
        const res = await appApi.StopDockerOllama();
        if (res && res.success) {
            showToast("Conteneur Ollama arrêté !", "success");
            if (feedback) feedback.textContent = "Conteneur arrêté";
            await updateDockerStatusAndLogs(false);
        } else {
            showToast("Échec arrêt Docker : " + (res?.error || "Inconnu"), "error");
            if (feedback) feedback.textContent = "Échec arrêt";
        }
    } catch (err) {
        showToast("Erreur : " + err, "error");
        if (feedback) feedback.textContent = "Erreur : " + err;
    }
}

async function handleDeleteDocker() {
    if (!appApi || !appApi.StopDockerOllamaWithVolumes) return;
    const confirmed = window.confirm(
        "Supprimer le conteneur Ollama et tous ses volumes (docker compose down -v) ?\nLes modèles téléchargés seront perdus et devront être re-téléchargés."
    );
    if (!confirmed) return;

    const feedback = document.getElementById('cfg-docker-action-feedback');
    if (feedback) feedback.textContent = "Suppression (docker compose down -v)...";
    showToast("Suppression du conteneur et des volumes...", "info");
    stopDockerPolling();

    try {
        const res = await appApi.StopDockerOllamaWithVolumes(true);
        if (res && res.success) {
            showToast("Conteneur et volumes Ollama supprimés !", "success");
            if (feedback) feedback.textContent = "Conteneur et volumes supprimés";
            const terminal = document.getElementById('cfg-docker-logs-terminal');
            if (terminal) terminal.textContent = "Conteneur supprimé (volumes effacés).";
            await updateDockerStatusAndLogs(false);
        } else {
            showToast("Échec suppression Docker : " + (res?.error || "Inconnu"), "error");
            if (feedback) feedback.textContent = "Échec suppression";
        }
    } catch (err) {
        showToast("Erreur : " + err, "error");
        if (feedback) feedback.textContent = "Erreur : " + err;
    }
}

async function handleDockerPing() {
    if (!appApi) return;
    const feedback = document.getElementById('cfg-docker-action-feedback');
    if (feedback) feedback.textContent = "Test HTTP local http://localhost:11434...";

    try {
        const ping = await appApi.PingOllama();
        if (ping && (ping.available || ping.reachable)) {
            showToast(`Ollama local répond (latence : ${ping.latency_ms || 0} ms) !`, "success");
            if (feedback) feedback.textContent = `🟢 Joignable (${ping.latency_ms || 0} ms)`;
        } else {
            showToast("Ollama local ne répond pas encore sur le port 11434", "warning");
            if (feedback) feedback.textContent = "🔴 Non joignable sur 11434";
        }
        await updateDockerStatusAndLogs(true);
    } catch (err) {
        showToast("Erreur test HTTP Docker : " + err, "error");
        if (feedback) feedback.textContent = "Erreur ping : " + err;
    }
}

let configAutoSaveTimer = null;
let configSaveInFlight = false;
let configSaveQueued = false;

function setConfigAutoSaveStatus(text, isError = false) {
    const statusEl = document.getElementById('config-autosave-status');
    if (!statusEl) return;
    statusEl.textContent = text;
    statusEl.style.color = isError ? '#fb7185' : '';
}

function scheduleAutoSaveConfig(delayMs = 500) {
    if (configAutoSaveTimer) {
        clearTimeout(configAutoSaveTimer);
        configAutoSaveTimer = null;
    }
    setConfigAutoSaveStatus('Enregistrement...');
    configAutoSaveTimer = setTimeout(() => {
        configAutoSaveTimer = null;
        handleSaveConfig(true);
    }, delayMs);
}

let cachedCloudModels = [];

function populateCloudModelSelect(models, currentModel, serverChecked = false) {
    const selectEl = document.getElementById('cfg-llm-model');
    const customInput = document.getElementById('cfg-llm-model-custom');
    const hintEl = document.getElementById('cfg-llm-model-hint');
    if (!selectEl) return;

    const cleanCurrent = (currentModel || "").trim();
    const list = Array.isArray(models) ? models.filter(Boolean) : [];
    const options = [];
    const seen = new Set();

    const pushOption = (value, label) => {
        if (!value || seen.has(value)) return;
        seen.add(value);
        options.push({ value, label });
    };

    if (list.length > 0) {
        if (cleanCurrent && !list.includes(cleanCurrent)) {
            const suffix = serverChecked ? " (actuel — absent de la liste)" : " (actuel)";
            pushOption(cleanCurrent, `${cleanCurrent}${suffix}`);
        }
        list.forEach(m => pushOption(m, m));
        if (hintEl) {
            hintEl.textContent = `${list.length} modèle(s) disponible(s) chez le fournisseur.`;
        }
    } else {
        if (cleanCurrent) {
            pushOption(cleanCurrent, `${cleanCurrent} (actuel)`);
        }
        pushOption("", "Modèle par défaut du fournisseur");
        if (hintEl) {
            hintEl.textContent = serverChecked
                ? "Impossible de récupérer la liste : enregistrez la clé puis cliquez sur 🔄."
                : "Enregistrez votre clé API puis cliquez sur 🔄 pour charger les modèles disponibles.";
        }
    }

    selectEl.innerHTML =
        options.map(o => `<option value="${escapeHtml(o.value)}">${escapeHtml(o.label)}</option>`).join('') +
        `<option value="__custom__">✏️ Autre modèle (saisie manuelle)...</option>`;

    if (cleanCurrent && seen.has(cleanCurrent)) {
        selectEl.value = cleanCurrent;
    } else if (options.length > 0) {
        selectEl.value = options[0].value;
    }

    if (customInput) {
        customInput.style.display = selectEl.value === '__custom__' ? 'block' : 'none';
        if (selectEl.value !== '__custom__') customInput.value = '';
    }
}

function getSelectedCloudModelValue() {
    const selectEl = document.getElementById('cfg-llm-model');
    const customInput = document.getElementById('cfg-llm-model-custom');
    if (!selectEl) return "";
    if (selectEl.value === '__custom__') {
        return customInput?.value?.trim() || "";
    }
    return selectEl.value.trim();
}

async function refreshCloudModels(silent = true) {
    if (!appApi || !appApi.PingOllama) return;
    const refreshBtn = document.getElementById('cfg-llm-refresh-models-btn');
    const current = getSelectedCloudModelValue();
    if (refreshBtn) refreshBtn.disabled = true;

    try {
        const ping = await appApi.PingOllama();
        if (ping && (ping.available || ping.reachable) && Array.isArray(ping.installed_models)) {
            cachedCloudModels = ping.installed_models;
            populateCloudModelSelect(cachedCloudModels, current, true);
            if (!silent) {
                showToast(`${cachedCloudModels.length} modèle(s) chargé(s) depuis le fournisseur.`, "success");
            }
        } else {
            populateCloudModelSelect(cachedCloudModels, current, true);
            if (!silent) {
                showToast("Impossible de charger les modèles : vérifiez votre clé API.", "warning");
            }
        }
    } catch (err) {
        populateCloudModelSelect(cachedCloudModels, current, true);
        if (!silent) {
            showToast("Erreur lors du chargement des modèles : " + err, "error");
        }
    } finally {
        if (refreshBtn) refreshBtn.disabled = false;
    }
}

function updateLLMModeUI(isCloud) {
    const ollamaFields = document.getElementById('cfg-ollama-fields');
    const cloudFields = document.getElementById('cfg-cloud-fields');
    if (ollamaFields) ollamaFields.style.display = isCloud ? 'none' : 'block';
    if (cloudFields) cloudFields.style.display = isCloud ? 'block' : 'none';
}

async function handleSaveLLMKeyConfig() {
    if (!appApi || !appApi.SaveLLMKeyConfig) return;
    const apiKey = document.getElementById('cfg-llm-api-key')?.value?.trim() || "";
    const model = getSelectedCloudModelValue();
    const baseUrl = document.getElementById('cfg-llm-base-url')?.value?.trim() || "";
    const resEl = document.getElementById('cfg-llm-save-result');
    const saveBtn = document.getElementById('cfg-llm-save-btn');
    if (saveBtn) saveBtn.disabled = true;
    if (resEl) resEl.textContent = "Enregistrement...";
    try {
        const res = await appApi.SaveLLMKeyConfig(apiKey, model, baseUrl);
        if (res && res.success) {
            if (resEl) resEl.textContent = "✅ " + (res.message || "Clé API enregistrée");
            showToast(res.message || "Clé API enregistrée.", "success");
            await loadConfig();
            await refreshDashboard();
        } else {
            const errMsg = res?.error || "Impossible d'enregistrer la clé API";
            if (resEl) resEl.textContent = "❌ " + errMsg;
            showToast(errMsg, "error");
        }
    } catch (err) {
        if (resEl) resEl.textContent = "❌ " + err;
        showToast("Erreur : " + err, "error");
    } finally {
        if (saveBtn) saveBtn.disabled = false;
    }
}

function bindConfigAutoSave() {
    document.getElementById('cfg-llm-mode')?.addEventListener('change', async (e) => {
        const isCloud = e.target.value === 'cloud';
        updateLLMModeUI(isCloud);
        if (!isCloud && appApi?.SetOllamaProvider) {
            try {
                await appApi.SetOllamaProvider();
                showToast("Mode Ollama activé.", "success");
                await loadConfig();
                await refreshDashboard();
            } catch (err) {
                showToast("Erreur bascule Ollama : " + err, "error");
            }
        }
    });
    document.getElementById('cfg-llm-toggle-key-btn')?.addEventListener('click', () => {
        const input = document.getElementById('cfg-llm-api-key');
        if (!input) return;
        input.type = input.type === 'password' ? 'text' : 'password';
    });
    document.getElementById('cfg-llm-save-btn')?.addEventListener('click', handleSaveLLMKeyConfig);
    document.getElementById('cfg-llm-refresh-models-btn')?.addEventListener('click', () => refreshCloudModels(false));
    document.getElementById('cfg-llm-model')?.addEventListener('change', (e) => {
        const customInput = document.getElementById('cfg-llm-model-custom');
        if (customInput) {
            customInput.style.display = e.target.value === '__custom__' ? 'block' : 'none';
            if (e.target.value === '__custom__') customInput.focus();
        }
    });

    const immediateIds = [
        'cfg-docker-llm',
        'cfg-mock-interface',
        'cfg-mock-ai',
        'cfg-notifications'
    ];
    immediateIds.forEach((id) => {
        document.getElementById(id)?.addEventListener('change', () => scheduleAutoSaveConfig(0));
    });

    const debouncedIds = [
        'cfg-base-url',
        'cfg-model-custom',
        'cfg-timeout',
        'cfg-python-bin'
    ];
    debouncedIds.forEach((id) => {
        const el = document.getElementById(id);
        if (!el) return;
        el.addEventListener('input', () => scheduleAutoSaveConfig(600));
        el.addEventListener('change', () => scheduleAutoSaveConfig(0));
    });
}

async function handleSaveConfig(isAutoSave = false) {
    if (!appApi) return;
    if (configSaveInFlight) {
        configSaveQueued = true;
        return;
    }
    const baseUrl = document.getElementById('cfg-base-url')?.value?.trim() || "";
    const baseUrlChanged = baseUrl !== ((lastLoadedConfig?.ollama_base_url || "").trim());
    const model = getSelectedModelValue();
    if (!model) {
        if (!isAutoSave) {
            showToast("Veuillez sélectionner ou saisir un modèle Ollama.", "warning");
        }
        setConfigAutoSaveStatus('En attente d’un modèle valide', true);
        return;
    }
    const metaModelEl = document.getElementById('cfg-docker-meta-model');
    if (metaModelEl) metaModelEl.textContent = model;
    const timeout = parseFloat(document.getElementById('cfg-timeout')?.value || "30");
    const dockerLLM = document.getElementById('cfg-docker-llm')?.checked || false;
    const mockInterface = isDevMode
        ? (document.getElementById('cfg-mock-interface')?.checked || false)
        : !!(lastLoadedConfig?.mock_interface);
    const mockAI = isDevMode
        ? (document.getElementById('cfg-mock-ai')?.checked || false)
        : !!(lastLoadedConfig?.mock_ai);
    const notifications = document.getElementById('cfg-notifications')?.checked ?? true;
    const pyInput = document.getElementById('cfg-python-bin')?.value?.trim() || "";

    configSaveInFlight = true;
    try {
        const res = await appApi.SaveConfig(baseUrl, model, timeout, mockInterface, dockerLLM, mockAI);
        if (res && res.success) {
            // Sauvegarde de l'état des notifications si supporté
            if (appApi.SaveNotifications) {
                try {
                    await appApi.SaveNotifications(notifications);
                } catch (e) {
                    console.warn("Échec sauvegarde notifications :", e);
                }
            }

            // Si le champ Python a été modifié par rapport à l'existant (en mode --dev uniquement), on le valide et l'enregistre
            if (isDevMode && appApi.SavePythonBin) {
                const currentCfg = await appApi.GetConfig();
                const configuredPy = (currentCfg?.python_bin || "").trim();
                if (pyInput !== configuredPy) {
                    const isAuto = pyInput === "";
                    const pyRes = await appApi.SavePythonBin(pyInput, isAuto);
                    if (!pyRes || !pyRes.success) {
                        showToast("Avertissement Python : " + (pyRes?.error || "Interpréteur non validé"), "warning");
                    }
                }
            }

            lastLoadedConfig = {
                ...(lastLoadedConfig || {}),
                ollama_base_url: baseUrl,
                ollama_model: model,
                timeout_s: timeout,
                mock_interface: mockInterface,
                docker_llm: dockerLLM,
                mock_ai: mockAI,
                enable_notifications: notifications,
                python_bin: pyInput
            };
            setConfigAutoSaveStatus('✓ Enregistré automatiquement');
            if (!isAutoSave) {
                await loadConfig();
            } else if (baseUrlChanged) {
                await refreshOllamaModels(true);
            }
            await refreshDashboard();
        } else {
            setConfigAutoSaveStatus('⚠️ Erreur d’enregistrement', true);
            showToast("Erreur enregistrement config : " + (res?.error || "Inconnue"), "error");
        }
    } catch (err) {
        setConfigAutoSaveStatus('⚠️ Erreur d’enregistrement', true);
        showToast("Erreur : " + err, "error");
    } finally {
        configSaveInFlight = false;
        if (configSaveQueued) {
            configSaveQueued = false;
            if (configAutoSaveTimer) {
                clearTimeout(configAutoSaveTimer);
                configAutoSaveTimer = null;
            }
            await handleSaveConfig(isAutoSave);
        }
    }
}

async function handlePingOllama() {
    if (!appApi) return;
    const resultEl = document.getElementById('cfg-ping-result');
    const modelsBox = document.getElementById('cfg-installed-models-box');
    const modelsList = document.getElementById('cfg-installed-models-list');
    if (resultEl) resultEl.textContent = "Test en cours...";

    try {
        const ping = await appApi.PingOllama();
        if (ping && (ping.available || ping.reachable)) {
            const latency = ping.latency_ms || 0;
            if (resultEl) {
                resultEl.style.color = '#34d399';
                resultEl.textContent = `🟢 Joignable (${latency} ms, v${ping.version || 'Ollama'})`;
            }

            // Affichage des modèles installés comme l'option [T] du CLI (synchronisé avec la liste déroulante)
            if (ping.installed_models && ping.installed_models.length > 0) {
                cachedOllamaModels = ping.installed_models;
                populateModelSelect(cachedOllamaModels, getSelectedModelValue(), true);
                if (modelsBox) modelsBox.style.display = 'block';
                if (modelsList) {
                    modelsList.innerHTML = ping.installed_models
                        .map(m => `<button type="button" class="model-chip" data-model="${escapeHtml(m)}" title="Utiliser le modèle ${escapeHtml(m)}">${escapeHtml(m)}</button>`)
                        .join('');
                    modelsList.querySelectorAll('.model-chip').forEach(chip => {
                        chip.addEventListener('click', () => {
                            if (chip.dataset.model) {
                                selectModelInDropdown(chip.dataset.model);
                                showToast(`Modèle sélectionné : ${chip.dataset.model}`, "info");
                            }
                        });
                    });
                }
            } else if (modelsBox) {
                modelsBox.style.display = 'none';
            }

            showToast("Serveur Ollama joignable !", "success");
        } else {
            if (resultEl) {
                resultEl.style.color = '#f87171';
                resultEl.textContent = `🔴 Injoignable : ${ping?.error || 'Serveur hors-ligne'}`;
            }
            if (modelsBox) modelsBox.style.display = 'none';
            showToast("Serveur Ollama injoignable", "warning");
        }
    } catch (err) {
        if (resultEl) {
            resultEl.style.color = '#f87171';
            resultEl.textContent = `🔴 Erreur : ${err}`;
        }
        if (modelsBox) modelsBox.style.display = 'none';
    }
}

// --------------------------------------------------------------------------
// 11. UTILITAIRES & NOTIFICATIONS TOAST
// --------------------------------------------------------------------------
function showToast(message, type = 'info', duration = 3500) {
    const container = document.getElementById('toast-container');
    if (!container) return;

    const toast = document.createElement('div');
    toast.className = `toast toast-${type}`;

    let icon = 'ℹ';
    if (type === 'success') icon = '✅';
    if (type === 'error') icon = '❌';
    if (type === 'warning') icon = '⚠️';

    toast.innerHTML = `<span>${icon}</span> <span>${escapeHtml(message)}</span>`;
    container.appendChild(toast);

    setTimeout(() => {
        toast.style.opacity = '0';
        toast.style.transform = 'translateX(30px)';
        toast.style.transition = 'all 0.3s ease';
        setTimeout(() => toast.remove(), 300);
    }, duration);
}

function escapeHtml(text) {
    if (!text) return '';
    return text
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;')
        .replace(/'/g, '&#039;');
}

// Convertisseur Markdown basique et robuste pour les Release Notes
function renderMarkdownBasic(md) {
    if (!md) return '<p>Aucun contenu.</p>';
    const lines = md.split('\n');
    let html = '';
    let inList = false;

    for (let line of lines) {
        line = line.trim();
        if (line.startsWith('# ')) {
            if (inList) { html += '</ul>'; inList = false; }
            html += `<h2>${escapeHtml(line.substring(2))}</h2>`;
        } else if (line.startsWith('## ')) {
            if (inList) { html += '</ul>'; inList = false; }
            html += `<h3>${escapeHtml(line.substring(3))}</h3>`;
        } else if (line.startsWith('### ')) {
            if (inList) { html += '</ul>'; inList = false; }
            html += `<h4>${escapeHtml(line.substring(4))}</h4>`;
        } else if (line.startsWith('- ') || line.startsWith('* ')) {
            if (!inList) { html += '<ul>'; inList = true; }
            const content = escapeHtml(line.substring(2))
                .replace(/\*\*(.*?)\*\*/g, '<strong>$1</strong>')
                .replace(/`(.*?)`/g, '<code>$1</code>');
            html += `<li>${content}</li>`;
        } else if (line === '') {
            if (inList) { html += '</ul>'; inList = false; }
        } else {
            if (inList) { html += '</ul>'; inList = false; }
            const content = escapeHtml(line)
                .replace(/\*\*(.*?)\*\*/g, '<strong>$1</strong>')
                .replace(/`(.*?)`/g, '<code>$1</code>');
            html += `<p>${content}</p>`;
        }
    }
    if (inList) html += '</ul>';
    return html;
}

// API de secours si prévisualisé directement dans un navigateur sans Wails
function setupFallbackApi() {
    let mockStagedCount = 1;
    let mockUnstagedCount = 2;
    let mockCurrentRepo = "/workspace/gitelligence-demo";
    let mockPythonBin = "/usr/bin/python3";

    let mockCommits = [
        { sha: "f7a3b1c8d9e01234", message: "feat(gui): interface graphique Wails v2 avec mode Mock IA", author: "Alice Dev", tag: "v1.0.0", date: "2026-11-24" },
        { sha: "e6b2c0a7d8e90123", message: "refactor(bridge): synchronisation des variables d'environnement", author: "Alice Dev", tag: "", date: "2026-11-23" },
        { sha: "d5a1b9f6c7d89012", message: "docs(architecture): mise à jour de la documentation miroir", author: "Bob Ops", tag: "", date: "2026-11-22" },
        { sha: "c4f0a8e5b6c78901", message: "test(mock): ajout des suites de tests unitaires mock IA", author: "Clara QA", tag: "v0.9.0", date: "2026-11-21" },
        { sha: "b3e9f7d4a5b67890", message: "feat(commit): support du forçage de type Conventional Commits", author: "Alice Dev", tag: "", date: "2026-11-20" },
        { sha: "a2d8e6c3f4a56789", message: "fix(service): élimination des sorties parasites sur stdout", author: "Bob Ops", tag: "", date: "2026-11-19" },
        { sha: "91c7d5b2e3f45678", message: "chore(docker): configuration ollama docker compose", author: "Clara QA", tag: "", date: "2026-11-18" },
        { sha: "80b6c4a1d2e34567", message: "feat(core): initialisation du générateur intelligent", author: "Alice Dev", tag: "v0.1.0", date: "2026-11-17" },
    ];

    let mockDiffFiles = [
        { path: "src/gui/app.go", status: "M", added: 42, removed: 8, patch: "@@ -80,12 +80,16 @@ func NewApp()\n- mockActive := forceMockInterface\n+ mockActive := forceMockInterface || ReadMockSettingFromEnv(appRoot)\n+ mockIAActive := forceMockIA || ReadMockAISettingFromEnv(appRoot)\n+ if mockIAActive {\n+     _ = os.Setenv(\"MOCK_AI\", \"true\")\n+ }" },
        { path: "src/gui/frontend/src/main.js", status: "M", added: 85, removed: 12, patch: "@@ -176,7 +176,7 @@ function initWailsConnection()\n- } else if (checkCount++ > 25) {\n+ } else if (checkCount++ > 4) {\n      clearInterval(interval);\n+     setupFallbackApi();" },
        { path: "src/gui/frontend/src/style.css", status: "A", added: 30, removed: 0, patch: "@@ -0,0 +1,30 @@\n+.badge-mock-ai {\n+    background: rgba(56, 189, 248, 0.2);\n+    color: #38bdf8;\n+}" },
    ];

    let mockConfig = {
        ollama_base_url: "http://localhost:11434",
        ollama_model: "gemma4:26b",
        timeout_s: 30,
        docker_llm: false,
        mock_interface: false,
        mock_ai: true,
        enable_notifications: true,
        python_bin: mockPythonBin,
        resolved_python_bin: mockPythonBin
    };

    appApi = {
        GetRepoStatus: async () => ({
            is_git_repo: true,
            repo_path: mockCurrentRepo,
            branch: "feature/gui-wails",
            staged_count: mockStagedCount,
            unstaged_count: mockUnstagedCount
        }),
        GetTargetRepo: async () => mockCurrentRepo,
        SetTargetRepo: async (p) => {
            mockCurrentRepo = p || mockCurrentRepo;
            return { is_git_repo: true, repo_path: mockCurrentRepo, branch: "feature/gui-wails", staged_count: mockStagedCount, unstaged_count: mockUnstagedCount };
        },
        ChooseDirectory: async () => mockCurrentRepo,
        GetDiff: async () => ({
            success: true,
            files: mockDiffFiles
        }),
        StageAll: async () => {
            mockStagedCount += mockUnstagedCount;
            mockUnstagedCount = 0;
            return { success: true, message: "Tous les fichiers ont été indexés (git add -A)." };
        },
        GenerateCommit: async (fb) => {
            const subject = fb ? `adaptation selon retour : ${fb}` : "intégration complète de l'interface graphique Wails avec Mock IA";
            const body = fb
                ? `Prise en compte de la directive utilisateur :\n- ${fb}\n\nValidation locale effectuée en mode simulation Mock IA.`
                : "Synchronisation de tous les modules graphiques avec le pontage Python et support du mode Mock IA.\n\n- src/gui/app.go : enrichissement des méthodes exposées à Wails\n- src/gui/frontend/src/main.js : implémentation de tous les écouteurs interactifs";
            return {
                success: true,
                type: "feat",
                scope: "gui",
                subject: subject,
                body: body,
                raw_formatted: `feat(gui): ${subject}\n\n${body}`
            };
        },
        ImposeCommitType: async (type, comment) => {
            const subject = `mise à jour de l'interface Wails (${type})`;
            const body = comment
                ? `Commentaire appliqué : ${comment}`
                : `Type imposé [${type}] pour le commit selon les règles Conventional Commits.`;
            return {
                success: true,
                type: type,
                scope: "gui",
                subject: subject,
                body: body,
                raw_formatted: `${type}(gui): ${subject}\n\n${body}`
            };
        },
        ApplyCommit: async (msg) => {
            const newSha = Math.random().toString(16).substring(2, 10);
            const firstLine = msg.split('\n')[0] || "commit généré";
            mockCommits.unshift({
                sha: newSha + "a1b2c3d4",
                message: firstLine,
                author: "Alice Dev",
                tag: "",
                date: new Date().toISOString().split('T')[0]
            });
            mockStagedCount = 0;
            mockDiffFiles = [];
            return { success: true, sha: newSha };
        },
        Push: async () => ({ success: true, message: "Branches poussées vers le serveur distant avec succès !" }),
        GetReleaseNotes: async (fromTag, toTag) => {
            let count = mockCommits.length;
            if (fromTag && toTag) {
                const idxStart = mockCommits.findIndex(c => c.sha === fromTag);
                const idxEnd = mockCommits.findIndex(c => c.sha === toTag);
                if (idxStart !== -1 && idxEnd !== -1) {
                    count = Math.abs(idxStart - idxEnd) + 1;
                }
            }
            return {
                success: true,
                commit_count: count,
                markdown: `# Release Notes (${(fromTag || "HEAD").substring(0, 7)} ➔ ${(toTag || "HEAD").substring(0, 7)})\n\n## 🚀 Nouvelles Fonctionnalités\n- **feat(gui)**: Interface graphique native Wails v2 avec support complet du Mock IA.\n- **feat(commit)**: Assistant Conventional Commits interactif avec imposition de type.\n\n## 🛠️ Améliorations & Réfactorisation\n- **refactor(bridge)**: Communication fluide en JSON pur via sous-processus Python.\n- **docs**: Documentation miroir MkDocs synchronisée.\n\n## 📋 Résumé des commits (${count} analysés)\n- ${mockCommits.slice(0, count).map(c => `${c.sha.substring(0, 7)} — ${c.message} (${c.author})`).join('\n- ')}`
            };
        },
        GetRecentCommits: async () => ({
            success: true,
            commits: mockCommits
        }),
        GetConfig: async () => ({ ...mockConfig }),
        SaveConfig: async (baseUrl, model, timeout, mockInterface, dockerLLM, mockAI) => {
            mockConfig.ollama_base_url = baseUrl;
            mockConfig.ollama_model = model;
            mockConfig.timeout_s = timeout;
            mockConfig.mock_interface = mockInterface;
            mockConfig.docker_llm = dockerLLM;
            mockConfig.mock_ai = mockAI;
            return { success: true, message: "Configuration enregistrée avec succès." };
        },
        SaveNotifications: async (enabled) => {
            mockConfig.enable_notifications = enabled;
            return { success: true };
        },
        PingOllama: async () => ({
            success: true,
            reachable: true,
            latency_ms: 14,
            installed_models: ["gemma4:26b", "gemma4:12b", "smollm:135m"]
        }),
        SaveReleaseNotesMarkdown: async (filename, content) => {
            console.log(`[Mock Save] Release notes enregistrées dans ${filename} (${content.length} octets).`);
            return null;
        },
        DockerOllamaStatus: async () => ({
            success: true,
            running: true,
            is_ready: true,
            is_pulling: false,
            state: "running",
            health: "healthy",
            status_text: "Opérationnel & Prêt (Modèle gemma4:26b chargé)",
            target_model: "gemma4:26b",
            container_id: "a89d71c43021"
        }),
        StartDockerOllama: async () => ({ success: true, message: "Docker Ollama démarré avec succès." }),
        RestartDockerOllama: async () => ({ success: true, message: "Docker Ollama redémarré avec succès." }),
        StopDockerOllama: async () => ({ success: true, message: "Docker Ollama arrêté avec succès." }),
        StopDockerOllamaWithVolumes: async (removeVolumes) => ({
            success: true,
            message: removeVolumes ? "Conteneur et volumes Docker Ollama supprimés." : "Docker Ollama arrêté avec succès."
        }),
        CancelGeneration: async () => true,
        GetDockerLogs: async (lines) => ({
            success: true,
            logs: "2026-11-24T18:00:00Z [entrypoint] Démarre le serveur Ollama en arrière-plan...\n2026-11-24T18:00:01Z [entrypoint] Waiting for Ollama server... (1/30)\n2026-11-24T18:00:02Z [ollama] Listening on 0.0.0.0:11434 (schema: http)\n2026-11-24T18:00:03Z [entrypoint] Ollama server is ready.\n2026-11-24T18:00:04Z [entrypoint] Model gemma4:26b already present.\n2026-11-24T18:00:05Z [ollama] Health check passed (HTTP 200 OK)",
            tail_lines: lines,
            running: true
        }),
        GetSystemSpecs: async () => ({
            os: "linux",
            arch: "amd64",
            go_version: "go1.27.0",
            alloc_mb: "14.20 MB",
            sys_mb: "32.50 MB",
            cpus: 8,
            goroutines: 6,
            webview: "WebKitGTK 4.1 (Wails v2)",
            server_time: new Date().toLocaleTimeString(),
            app_version: "1.0.0"
        }),
        VerifyPythonEnvironment: async () => ({
            success: true,
            executable: mockPythonBin,
            version: "3.14.9",
            mode: "Personnalisé (PYTHON_BIN)",
            missing_deps: [],
            app_load_error: ""
        }),
        VerifyPythonCandidate: async (bin, isAuto) => ({
            success: true,
            executable: bin || mockPythonBin,
            version: "3.14.9",
            mode: isAuto ? "Automatique (.venv)" : "Personnalisé",
            missing_deps: [],
            app_load_error: ""
        }),
        SavePythonBin: async (bin, isAuto) => {
            mockPythonBin = isAuto ? "/usr/bin/python3" : bin;
            mockConfig.python_bin = mockPythonBin;
            mockConfig.resolved_python_bin = mockPythonBin;
            return { success: true, message: `Interpréteur Python validé et configuré avec succès (${isAuto ? 'Automatique' : 'Personnalisé'}, Python 3.14.9) !` };
        },
        ListConflicts: async () => ({
            success: true,
            operation: "none",
            in_progress: false,
            conflicts: []
        }),
        GetConflictFilePreview: async (filePath) => ({
            success: true,
            file_path: filePath,
            content: "",
            is_binary: false,
            truncated: false
        }),
        ResolveConflict: async (filePath) => ({
            success: true,
            file_path: filePath,
            sections: [],
            resolved_full_content: ""
        }),
        ApplyConflictResolution: async (filePath) => ({
            success: true,
            message: `Résolution appliquée pour ${filePath}.`
        }),
        TakeSide: async (filePath, side) => ({
            success: true,
            result: "kept",
            message: `Version '${side}' conservée pour ${filePath}.`
        }),
        AbortOperation: async () => ({
            success: true,
            message: "Opération Git annulée (simulation)."
        }),
        ListBranches: async () => ({
            success: true,
            current: "feat/demo",
            local: ["feat/demo", "dev", "main"],
            remote: ["origin/dev", "origin/main"]
        }),
        AnalyzeIntegration: async (target) => ({
            success: true,
            current_branch: "feat/demo",
            target,
            ahead: 2,
            behind: 1,
            can_fast_forward: false,
            current_published: false,
            recommended: "rebase",
            reason: "Branche locale uniquement : rebase recommandé pour un historique linéaire.",
            blockers: []
        }),
        Integrate: async (target, strategy) => ({
            success: true,
            status: "ok",
            strategy,
            message: `Intégration simulée (${strategy}) de '${target}' terminée.`
        }),
        RunMergeQuickFix: async (action) => `Action '${action}' simulée avec succès.`,
        ListPRBranches: async () => ({
            success: true,
            current_branch: "feat/pr-gui-153",
            is_pushed: true,
            default_base: "dev",
            base_branches: ["dev", "main"],
            gh_available: true,
            gh_authenticated: true
        }),
        GeneratePR: async (baseBranch, feedback) => ({
            success: true,
            title: "feat(gui): ajouter l'interface graphique de création de Pull Request",
            body: `## Contexte\n\nBranche cible : \`${baseBranch || "dev"}\`.\n${feedback ? `\nInstructions : ${feedback}\n` : ""}\n## Changements\n- Ajout de l'onglet Pull Request dans la GUI.\n- Réutilisation du backend existant via le bridge Go.`,
            base_branch: baseBranch || "dev",
            head_branch: "feat/pr-gui-153",
            commit_count: 3
        }),
        CreatePR: async (req) => ({
            success: true,
            url: "https://github.com/HembertD/SAE_sujet_8_application_intelligente/pull/999",
            draft: Boolean(req && req.draft),
            message: "Pull Request simulée créée avec succès."
        }),
        ListReviewTargets: async () => ({
            success: true,
            gh_available: true,
            gh_warning: "",
            current_branch: "feat/pr-review-gui-154",
            recommended_base: "dev",
            local_branches: ["dev", "main", "feat/pr-review-gui-154"],
            remote_branches: ["origin/dev", "origin/main"],
            prs: [
                {
                    number: 154,
                    title: "feat(gui): ajouter l'interface graphique de review de Pull Request",
                    author: "MaxenceLAURENCE",
                    base_ref: "dev",
                    head_ref: "feat/pr-review-gui-154",
                    url: "https://github.com/HembertD/SAE_sujet_8_application_intelligente/pull/154"
                }
            ]
        }),
        GeneratePRReview: async (opts) => ({
            success: true,
            base_ref: (opts && opts.BaseRef) || "dev",
            head_ref: (opts && opts.HeadRef) || "feat/pr-review-gui-154",
            pr_number: (opts && opts.PRNumber) || 0,
            commit_count: 2,
            summary: "Review simulée : l'implémentation respecte les conventions du projet.",
            positives: ["Réutilise le bridge Go existant", "Structure UI alignée sur l'onglet Pull Request"],
            blocking_issues: [],
            suggestions: ["Vérifier la couverture des tests E2E Playwright"],
            verdict: "approve",
            markdown: "## Résumé\n\nReview simulée de la Pull Request.\n\n### Verdict\n`APPROVE`"
        }),
        PublishPRReview: async (prNumber, verdict) => ({
            success: true,
            message: `Review simulée (${verdict}) publiée sur la PR #${prNumber}.`
        }),
        GetGenerationProgress: async () => null,
        GetSprintReport: async (sprintNumber, since, until) => ({
            success: true,
            sprint_number: sprintNumber || 1,
            since: since || "",
            until: until || "",
            commit_count: 5,
            markdown: `# Sprint ${sprintNumber || 1}\n\nSimulation du compte rendu de sprint (${since} -> ${until}).`
        }),
        SaveSprintReportMarkdown: async () => {},
        IsDevMode: async () => true
    };
}

// --------------------------------------------------------------------------
// MODULE MERGE / REBASE (INTÉGRATION DE BRANCHES)
// --------------------------------------------------------------------------

function initMergeEventListeners() {
    if (mergeListenersBound) return;
    mergeListenersBound = true;

    document.getElementById('merge-refresh-branches-btn')?.addEventListener('click', () => {
        initMergeTab();
    });

    document.querySelectorAll('.merge-strategy-option').forEach(btn => {
        btn.addEventListener('click', () => {
            const strat = btn.dataset.strategy;
            if (!strat) return;
            selectMergeStrategy(strat);
        });
    });

    document.getElementById('merge-execute-btn')?.addEventListener('click', () => {
        executeMergeIntegration();
    });

    document.getElementById('merge-goto-conflicts-btn')?.addEventListener('click', () => {
        switchToTab('conflicts');
    });

    document.getElementById('merge-result-conflicts-btn')?.addEventListener('click', () => {
        switchToTab('conflicts');
    });

    document.getElementById('merge-banner-abort-btn')?.addEventListener('click', () => {
        abortMergeOperation();
    });

    document.getElementById('merge-result-abort-btn')?.addEventListener('click', () => {
        abortMergeOperation();
    });

    document.getElementById('merge-result-reset-btn')?.addEventListener('click', () => {
        initMergeTab();
    });
}

function switchToTab(tabName) {
    const btn = document.querySelector(`.nav-item[data-tab="${tabName}"]`);
    if (btn) btn.click();
}

function setMergeLoading(loading, text = "Chargement en cours...") {
    const el = document.getElementById('merge-loading');
    const txt = document.getElementById('merge-loading-text');
    if (el) el.style.display = loading ? 'flex' : 'none';
    if (txt) txt.textContent = text;
}

function showMergeError(msg) {
    const banner = document.getElementById('merge-error-banner');
    const text = document.getElementById('merge-error-text');
    if (text) text.textContent = msg || "";
    if (banner) banner.style.display = msg ? 'flex' : 'none';
}

function resetMergeCards() {
    const analysisCard = document.getElementById('merge-analysis-card');
    const strategyCard = document.getElementById('merge-strategy-card');
    const resultCard = document.getElementById('merge-result-card');
    const blockersBox = document.getElementById('merge-blockers-box');
    const warnBox = document.getElementById('merge-rebase-warning');
    if (analysisCard) analysisCard.style.display = 'none';
    if (strategyCard) strategyCard.style.display = 'none';
    if (resultCard) {
        resultCard.style.display = 'none';
        resultCard.classList.remove('success', 'warning');
    }
    if (blockersBox) blockersBox.style.display = 'none';
    if (warnBox) warnBox.style.display = 'none';
    mergeCurrentAnalysis = null;
}

async function initMergeTab() {
    if (!appApi) return;
    showMergeError("");
    resetMergeCards();
    mergeSelectedTarget = "";

    const inProgressBanner = document.getElementById('merge-in-progress-banner');
    const inProgressText = document.getElementById('merge-in-progress-text');
    const currentBranchEl = document.getElementById('merge-current-branch');
    const listEl = document.getElementById('merge-branches-list');

    setMergeLoading(true, "Vérification de l'état du dépôt et chargement des branches...");
    try {
        const [status, branches] = await Promise.all([
            appApi.GetRepoStatus().catch(() => null),
            appApi.ListBranches()
        ]);

        const op = status?.operation || "";
        const hasOp = op && op !== "none";
        if (inProgressBanner) {
            inProgressBanner.style.display = hasOp ? 'flex' : 'none';
        }
        if (hasOp && inProgressText) {
            const count = status?.conflict_count ?? 0;
            inProgressText.textContent = `Une opération (${op}) est déjà en cours${count > 0 ? ` (${count} conflit(s))` : ''}. Terminez-la ou annulez-la avant d'intégrer une autre branche.`;
        }

        const current = branches?.current || status?.branch || "...";
        if (currentBranchEl) currentBranchEl.textContent = current;

        if (!branches || !branches.success) {
            showMergeError(branches?.error || "Impossible de lister les branches du dépôt.");
            if (listEl) listEl.innerHTML = `<div class="empty-state">Aucune branche chargée.</div>`;
            return;
        }

        renderMergeBranches(branches, current);
    } catch (err) {
        showMergeError(String(err));
    } finally {
        setMergeLoading(false);
    }
}

function renderMergeBranches(branchesResp, currentBranch) {
    const listEl = document.getElementById('merge-branches-list');
    if (!listEl) return;

    const seen = new Set();
    const items = [];
    (branchesResp.local || []).forEach(name => {
        if (!name || name === currentBranch || seen.has(name)) return;
        seen.add(name);
        items.push({ name, isRemote: false });
    });
    (branchesResp.remote || []).forEach(name => {
        if (!name || name === currentBranch || seen.has(name)) return;
        seen.add(name);
        items.push({ name, isRemote: true });
    });

    if (items.length === 0) {
        listEl.innerHTML = `<div class="empty-state">Aucune autre branche disponible à intégrer dans <strong>${escapeHtml(currentBranch)}</strong>.</div>`;
        return;
    }

    listEl.innerHTML = "";
    items.forEach(item => {
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'merge-branch-item';
        btn.dataset.branch = item.name;
        const badgeClass = item.isRemote ? 'badge-info' : 'badge-success';
        const badgeLabel = item.isRemote ? 'distante' : 'locale';
        btn.innerHTML = `<span class="merge-branch-name" title="${escapeHtml(item.name)}">🌿 ${escapeHtml(item.name)}</span><span class="badge ${badgeClass}">${badgeLabel}</span>`;
        btn.addEventListener('click', () => {
            document.querySelectorAll('.merge-branch-item').forEach(el => el.classList.remove('selected'));
            btn.classList.add('selected');
            analyzeMergeTarget(item.name);
        });
        listEl.appendChild(btn);
    });
}

async function analyzeMergeTarget(target) {
    if (!appApi || !target) return;
    mergeSelectedTarget = target;
    showMergeError("");
    resetMergeCards();
    setMergeLoading(true, `Analyse de l'intégration de '${target}'...`);

    try {
        const analysis = await appApi.AnalyzeIntegration(target);
        if (!analysis || !analysis.success) {
            showMergeError(analysis?.error || `Impossible d'analyser l'intégration de '${target}'.`);
            return;
        }
        mergeCurrentAnalysis = analysis;
        renderMergeAnalysis(analysis);
    } catch (err) {
        showMergeError(String(err));
    } finally {
        setMergeLoading(false);
    }
}

function renderMergeAnalysis(a) {
    const analysisCard = document.getElementById('merge-analysis-card');
    const summaryEl = document.getElementById('merge-analysis-summary');
    const reasonEl = document.getElementById('merge-analysis-reason');
    const blockersBox = document.getElementById('merge-blockers-box');
    const strategyCard = document.getElementById('merge-strategy-card');

    if (analysisCard) analysisCard.style.display = 'block';
    if (summaryEl) {
        const ffBadge = a.can_fast_forward ? `<span class="badge badge-success">fast-forward possible</span>` : '';
        const pubBadge = a.current_published ? `<span class="badge badge-warning">branche publiée</span>` : `<span class="badge badge-info">locale uniquement</span>`;
        summaryEl.innerHTML = `
            <strong>${escapeHtml(a.current_branch)}</strong>
            <span>←</span>
            <strong>${escapeHtml(a.target)}</strong>
            <span class="badge badge-info">${a.ahead} en avance</span>
            <span class="badge badge-warning">${a.behind} en retard</span>
            ${ffBadge}
            ${pubBadge}
        `;
    }
    if (reasonEl) {
        reasonEl.textContent = a.reason ? `Analyse : ${a.reason}` : '';
    }

    const blockers = a.blockers || [];
    if (blockers.length > 0) {
        if (blockersBox) {
            blockersBox.style.display = 'block';
            renderMergeDiagnosticCard(blockersBox, blockers.join('\n'));
        }
        if (strategyCard) strategyCard.style.display = 'none';
        return;
    }

    if (blockersBox) blockersBox.style.display = 'none';

    if ((a.behind || 0) === 0) {
        if (strategyCard) strategyCard.style.display = 'none';
        return;
    }

    if (strategyCard) strategyCard.style.display = 'block';

    document.querySelectorAll('.merge-rec-badge').forEach(badge => {
        badge.style.display = badge.dataset.rec === a.recommended ? 'inline-flex' : 'none';
    });

    const initialStrat = (a.recommended === 'rebase' || a.recommended === 'merge-no-ff' || a.recommended === 'merge')
        ? a.recommended
        : 'merge';
    selectMergeStrategy(initialStrat);
}

function selectMergeStrategy(strategy) {
    mergeSelectedStrategy = strategy;
    document.querySelectorAll('.merge-strategy-option').forEach(btn => {
        btn.classList.toggle('selected', btn.dataset.strategy === strategy);
    });

    const a = mergeCurrentAnalysis;
    const warnBox = document.getElementById('merge-rebase-warning');
    const warnText = document.getElementById('merge-rebase-warning-text');
    const questionEl = document.getElementById('merge-confirm-question');

    if (warnBox && warnText) {
        const showWarn = strategy === 'rebase' && a && a.current_published;
        warnBox.style.display = showWarn ? 'flex' : 'none';
        if (showWarn) {
            warnText.textContent = `La branche '${a.current_branch}' est déjà poussée sur le dépôt distant. Un rebase réécrit ${a.ahead} commit(s) déjà partagés et nécessitera un « git push --force-with-lease ».`;
        }
    }

    if (questionEl && a) {
        if (strategy === 'rebase') {
            questionEl.textContent = `Rebaser '${a.current_branch}' sur '${a.target}' ?`;
        } else if (strategy === 'merge-no-ff') {
            questionEl.textContent = `Fusionner '${a.target}' dans '${a.current_branch}' (--no-ff) ?`;
        } else {
            questionEl.textContent = `Fusionner '${a.target}' dans '${a.current_branch}' ?`;
        }
    }
}

async function executeMergeIntegration() {
    if (!appApi || !mergeSelectedTarget || !mergeSelectedStrategy) return;
    showMergeError("");
    const execBtn = document.getElementById('merge-execute-btn');
    if (execBtn) execBtn.disabled = true;

    setMergeLoading(true, `Exécution de ${mergeSelectedStrategy} avec '${mergeSelectedTarget}'...`);
    try {
        const res = await appApi.Integrate(mergeSelectedTarget, mergeSelectedStrategy);
        if (!res || !res.success) {
            showMergeError(res?.error || "Échec de l'intégration.");
            return;
        }
        renderMergeResult(res);
        refreshAll();
    } catch (err) {
        showMergeError(String(err));
    } finally {
        setMergeLoading(false);
        if (execBtn) execBtn.disabled = false;
    }
}

function renderMergeResult(res) {
    const resultCard = document.getElementById('merge-result-card');
    const titleEl = document.getElementById('merge-result-title');
    const bodyEl = document.getElementById('merge-result-body');
    const conflictsBtn = document.getElementById('merge-result-conflicts-btn');
    const abortBtn = document.getElementById('merge-result-abort-btn');
    const strategyCard = document.getElementById('merge-strategy-card');

    if (strategyCard) strategyCard.style.display = 'none';
    if (!resultCard) return;

    resultCard.style.display = 'block';
    resultCard.classList.remove('success', 'warning');

    if (res.status === 'conflicts') {
        resultCard.classList.add('warning');
        if (titleEl) titleEl.textContent = `⚔️ Conflits détectés (${res.conflict_count || 0} fichier(s))`;
        if (bodyEl) bodyEl.textContent = res.message || "Des conflits doivent être résolus avant de finaliser l'intégration.";
        if (conflictsBtn) conflictsBtn.style.display = 'inline-flex';
        if (abortBtn) abortBtn.style.display = 'inline-flex';
        showToast("Conflits détectés lors de l'intégration", "warning");
    } else {
        resultCard.classList.add('success');
        if (titleEl) titleEl.textContent = res.status === 'up_to_date' ? "ℹ️ Déjà à jour" : "✅ Intégration terminée";
        const parts = [];
        if (res.message) parts.push(res.message);
        if (res.sha) parts.push(`SHA : ${res.sha}`);
        if (res.fast_forward) parts.push("Mode : fast-forward");
        if (bodyEl) bodyEl.textContent = parts.join(" — ");
        if (conflictsBtn) conflictsBtn.style.display = 'none';
        if (abortBtn) abortBtn.style.display = 'none';
        showToast(res.message || "Intégration terminée !", "success");
    }
}

async function abortMergeOperation() {
    if (!appApi) return;
    setMergeLoading(true, "Annulation de l'opération Git en cours...");
    try {
        const res = await appApi.AbortOperation();
        if (!res || !res.success) {
            showMergeError(res?.error || "Impossible d'annuler l'opération en cours.");
            return;
        }
        showToast("Opération Git annulée avec succès.", "success");
        await refreshAll();
        await initMergeTab();
    } catch (err) {
        showMergeError(String(err));
    } finally {
        setMergeLoading(false);
    }
}

// Diagnostic des 11 cas de blocage Git (parité avec src/cli/tui/merge_diagnosis.go)
function diagnoseMergeIssue(raw) {
    const text = String(raw || "");
    const low = text.toLowerCase();

    if (low.includes("would be overwritten by merge") && low.includes("untracked")) {
        return {
            title: "Fichiers non suivis en conflit",
            cause: "Un fichier local non suivi par Git (untracked) porte le même chemin qu'un fichier ajouté dans la branche à merger.",
            solution: "Sauvegardez le fichier avec « git stash -u », ou commitez-le avant de relancer.",
            actions: [
                { id: "stash_u", label: "Sauvegarder (git stash -u)", desc: "Met de côté les fichiers non suivis et relance l'analyse." },
                { id: "commit", label: "Commiter les modifications", desc: "Bascule vers le studio Commit IA." }
            ]
        };
    }

    if (
        low.includes("would be overwritten by merge") ||
        low.includes("local changes") ||
        low.includes("modifications locales") ||
        low.includes("non commitées") ||
        low.includes("working tree")
    ) {
        return {
            title: "Modifications locales non commitées",
            cause: "Des fichiers suivis (tracked) modifiés localement seraient écrasés par les changements entrants.",
            solution: "Mettez de côté avec « git stash », commitez avec « git commit », ou restaurez les fichiers.",
            actions: [
                { id: "commit", label: "Commiter les modifications", desc: "Bascule directement vers le studio Commit IA." },
                { id: "stash", label: "Mettre de côté (git stash)", desc: "Sauvegarde temporairement vos modifications locales." },
                { id: "restore", label: "Annuler les modifications (git restore .)", desc: "Restaure l'état propre du dépôt (irréversible)." }
            ]
        };
    }

    if (low.includes("conflict")) {
        return {
            title: "Conflits de fusion",
            cause: "Les deux branches ont modifié les mêmes lignes d'un fichier, ou l'une a supprimé/renommé un fichier modifié par l'autre.",
            solution: "Résolvez les conflits dans le studio Conflits Git ou annulez l'opération.",
            actions: [
                { id: "conflicts", label: "Résoudre les conflits (IA)", desc: "Ouvre le studio Conflits Git." },
                { id: "abort", label: "Annuler l'opération (abort)", desc: "Revient à l'état précédent." }
            ]
        };
    }

    if (low.includes("unrelated histories")) {
        return {
            title: "Historiques sans ancêtre commun",
            cause: "Les deux branches proviennent de deux historiques distincts sans aucun commit parent en commun.",
            solution: "Autorisez explicitement la fusion avec « --allow-unrelated-histories ».",
            actions: [
                { id: "unrelated", label: "Fusionner (--allow-unrelated-histories)", desc: "Lance git merge avec l'option --allow-unrelated-histories." }
            ]
        };
    }

    if (low.includes("not possible to fast-forward") || low.includes("fast-forward")) {
        return {
            title: "Fast-forward impossible",
            cause: "L'option --ff-only (ou merge.ff=only) est active alors que les deux branches ont divergé.",
            solution: "Créez un commit de merge (--no-ff) ou réalignez l'historique via rebase.",
            actions: [
                { id: "merge_noff", label: "Créer un commit de merge (--no-ff)", desc: "Relance l'intégration avec la stratégie merge --no-ff." },
                { id: "rebase", label: "Rebaser la branche", desc: "Relance l'intégration avec la stratégie rebase." }
            ]
        };
    }

    if (
        low.includes("merge_head exists") ||
        low.includes("not concluded your merge") ||
        (low.includes("opération") && low.includes("en cours"))
    ) {
        return {
            title: "Opération précédente inachevée",
            cause: "Un merge, un rebase ou un cherry-pick précédent a été interrompu et n'a jamais été finalisé ni annulé.",
            solution: "Terminez l'opération en cours dans Conflits Git ou annulez-la.",
            actions: [
                { id: "conflicts", label: "Terminer dans Conflits Git", desc: "Ouvre le studio Conflits Git." },
                { id: "abort", label: "Annuler l'opération (abort)", desc: "Annule le merge/rebase en cours." }
            ]
        };
    }

    if (low.includes("not something we can merge") || low.includes("introuvable")) {
        return {
            title: "Référence ou branche introuvable",
            cause: "Nom de branche erroné, branche inexistante en local ou pas encore récupérée depuis le dépôt distant.",
            solution: "Mettez à jour les références distantes avec « git fetch --all ».",
            actions: [
                { id: "fetch", label: "Actualiser les branches (git fetch --all)", desc: "Récupère les références distantes et recharge la liste." }
            ]
        };
    }

    if (low.includes("gpg failed") || low.includes("verify-signatures")) {
        return {
            title: "Échec de signature GPG / SSH",
            cause: "L'agent GPG/SSH est verrouillé ou expiré pour signer le commit de merge, ou la vérification des signatures échoue.",
            solution: "Déverrouillez votre agent GPG/SSH, vérifiez « git config user.signingkey », puis réessayez.",
            actions: []
        };
    }

    if (low.includes("pre-merge-commit") || low.includes("commit-msg") || low.includes("hook")) {
        return {
            title: "Hook Git en échec",
            cause: "Un script local (Husky, linter, Commitlint) renvoie une erreur et bloque la création du commit de merge.",
            solution: "Corrigez l'erreur remontée par le hook, ou contournez ponctuellement avec « git merge --no-verify ».",
            actions: []
        };
    }

    if (low.includes("must be run in a work tree") || low.includes("bare")) {
        return {
            title: "Dépôt nu (bare repository)",
            cause: "Exécution de git merge dans un dépôt sans répertoire de travail.",
            solution: "Clonez le dépôt dans un répertoire standard, effectuez le merge localement, puis poussez.",
            actions: []
        };
    }

    if (low.includes("merging is blocked")) {
        return {
            title: "Blocage sur forge (GitHub / GitLab)",
            cause: "Règles de protection de branche : pipelines CI rouges, approbations manquantes, discussions non résolues ou branche en retard.",
            solution: "Corrigez la CI, obtenez les reviews requises, clorez les discussions et mettez à jour la branche source.",
            actions: []
        };
    }

    return {
        title: "Intégration refusée",
        cause: text,
        solution: "Vérifiez l'état du dépôt et réessayez.",
        actions: []
    };
}

function renderMergeDiagnosticCard(container, rawText) {
    const diag = diagnoseMergeIssue(rawText);
    const actionsHtml = (diag.actions && diag.actions.length > 0)
        ? `
            <div class="merge-diag-actions-title">Options disponibles :</div>
            <div class="merge-diag-actions">
                ${diag.actions.map(act => `
                    <button type="button" class="merge-diag-action-btn" data-fix-action="${escapeHtml(act.id)}">
                        <span class="merge-diag-action-label">▸ ${escapeHtml(act.label)}</span>
                        <span class="merge-diag-action-desc">${escapeHtml(act.desc)}</span>
                    </button>
                `).join('')}
            </div>
        `
        : '';

    container.innerHTML = `
        <div class="merge-diag-title">⛔ ${escapeHtml(diag.title)}</div>
        <div class="merge-diag-row"><span class="merge-diag-label">Pourquoi :</span> ${escapeHtml(diag.cause)}</div>
        <div class="merge-diag-row"><span class="merge-diag-label">Solution :</span> ${escapeHtml(diag.solution)}</div>
        ${actionsHtml}
    `;

    container.querySelectorAll('.merge-diag-action-btn').forEach(btn => {
        btn.addEventListener('click', () => {
            const actionId = btn.dataset.fixAction;
            if (!actionId) return;
            executeMergeQuickFix(actionId);
        });
    });
}

async function executeMergeQuickFix(actionId) {
    if (actionId === 'commit') {
        switchToTab('commit');
        return;
    }
    if (actionId === 'conflicts') {
        switchToTab('conflicts');
        return;
    }
    if (actionId === 'abort') {
        await abortMergeOperation();
        return;
    }
    if (actionId === 'merge_noff') {
        selectMergeStrategy('merge-no-ff');
        await executeMergeIntegration();
        return;
    }
    if (actionId === 'rebase') {
        selectMergeStrategy('rebase');
        await executeMergeIntegration();
        return;
    }

    if (!appApi || typeof appApi.RunMergeQuickFix !== 'function') {
        showMergeError("L'action rapide n'est pas disponible dans ce mode.");
        return;
    }

    showMergeError("");
    setMergeLoading(true, `Exécution de l'action rapide '${actionId}'...`);
    try {
        await appApi.RunMergeQuickFix(actionId, mergeSelectedTarget || "");
        showToast(`Action '${actionId}' effectuée avec succès.`, "success");
        await refreshAll();
        if (actionId === 'fetch' || !mergeSelectedTarget) {
            await initMergeTab();
        } else {
            await analyzeMergeTarget(mergeSelectedTarget);
        }
    } catch (err) {
        showMergeError(String(err));
    } finally {
        setMergeLoading(false);
    }
}

// --------------------------------------------------------------------------
// MODULE : CRÉATION DE PULL REQUEST (#153)
// --------------------------------------------------------------------------
let selectedPRBaseBranch = "";

function setPRLoading(visible, message = "Génération de la Pull Request par l'IA...") {
    const loading = document.getElementById('pr-loading');
    const loadingText = document.getElementById('pr-loading-text');
    if (loading) loading.style.display = visible ? 'flex' : 'none';
    if (loadingText && message) loadingText.textContent = message;
}

function setPRStatusBanner(kind, message, url = "") {
    const banner = document.getElementById('pr-status-banner');
    const icon = document.getElementById('pr-status-icon');
    const text = document.getElementById('pr-status-text');
    if (!banner || !icon || !text) return;

    banner.classList.remove('banner-alert-danger', 'banner-alert-success');
    if (!message) {
        banner.style.display = 'none';
        return;
    }

    if (kind === 'error') {
        banner.classList.add('banner-alert-danger');
        icon.textContent = '❌';
    } else if (kind === 'success') {
        banner.classList.add('banner-alert-success');
        icon.textContent = '✅';
    } else {
        icon.textContent = 'ℹ️';
    }

    text.textContent = '';
    const msgSpan = document.createElement('span');
    msgSpan.textContent = message;
    text.appendChild(msgSpan);

    if (url) {
        const sep = document.createTextNode(' — ');
        const link = document.createElement('a');
        link.href = url;
        link.target = '_blank';
        link.rel = 'noopener noreferrer';
        link.textContent = url;
        link.style.color = 'inherit';
        link.style.textDecoration = 'underline';
        text.appendChild(sep);
        text.appendChild(link);
    }

    banner.style.display = 'flex';
}

function parseCommaList(raw) {
    return (raw || '')
        .split(',')
        .map(item => item.trim())
        .filter(Boolean);
}

async function refreshPRBranches() {
    if (!appApi || typeof appApi.ListPRBranches !== 'function') return;

    const headEl = document.getElementById('pr-head-branch');
    const listEl = document.getElementById('pr-branches-list');
    const branchStep = document.getElementById('pr-branch-step');
    const reviewCard = document.getElementById('pr-review-card');
    const ghWarning = document.getElementById('pr-gh-warning');
    const ghWarningText = document.getElementById('pr-gh-warning-text');
    const unpushedWarning = document.getElementById('pr-unpushed-warning');
    const createBtn = document.getElementById('btn-pr-create');

    if (headEl) headEl.textContent = '...';
    if (branchStep) branchStep.style.display = 'block';
    if (reviewCard) reviewCard.style.display = 'none';
    setPRStatusBanner('', '');
    setPRLoading(true, 'Chargement des branches...');

    try {
        const res = await appApi.ListPRBranches();
        if (!res || !res.success) {
            const errMsg = res?.error || 'Impossible de récupérer les branches pour la PR.';
            if (headEl) headEl.textContent = 'inconnue';
            if (listEl) listEl.innerHTML = `<div class="empty-state">${errMsg}</div>`;
            setPRStatusBanner('error', errMsg);
            return;
        }

        if (headEl) headEl.textContent = res.current_branch || 'inconnue';

        if (listEl) {
            listEl.innerHTML = '';
            const branches = Array.isArray(res.base_branches) ? res.base_branches : [];
            if (branches.length === 0) {
                listEl.innerHTML = '<div class="empty-state">Aucune branche cible disponible.</div>';
            } else {
                branches.forEach(branch => {
                    const btn = document.createElement('button');
                    btn.type = 'button';
                    btn.className = 'merge-branch-item';
                    btn.dataset.branch = branch;

                    const nameSpan = document.createElement('span');
                    nameSpan.className = 'merge-branch-name font-mono';
                    nameSpan.textContent = branch;
                    btn.appendChild(nameSpan);

                    if (res.default_base && branch === res.default_base) {
                        const badge = document.createElement('span');
                        badge.className = 'badge badge-info';
                        badge.textContent = 'défaut';
                        btn.appendChild(badge);
                    }

                    btn.addEventListener('click', () => {
                        selectedPRBaseBranch = branch;
                        generatePRProposal(branch);
                    });
                    listEl.appendChild(btn);
                });
            }
        }

        let ghBlocked = false;
        if (!res.gh_available) {
            ghBlocked = true;
            if (ghWarningText) {
                ghWarningText.textContent = res.gh_error || "GitHub CLI (gh) n'est pas installé sur ce poste. La création de PR est désactivée.";
            }
        } else if (!res.gh_authenticated) {
            ghBlocked = true;
            if (ghWarningText) {
                ghWarningText.textContent = res.gh_error || "GitHub CLI (gh) n'est pas authentifié (exécutez `gh auth login`).";
            }
        }

        if (ghWarning) ghWarning.style.display = ghBlocked ? 'flex' : 'none';
        if (unpushedWarning) unpushedWarning.style.display = res.is_pushed === false ? 'flex' : 'none';
        if (createBtn) createBtn.disabled = ghBlocked;
    } catch (err) {
        if (headEl) headEl.textContent = 'inconnue';
        setPRStatusBanner('error', `Erreur lors du chargement des branches : ${err}`);
    } finally {
        setPRLoading(false);
    }
}

async function generatePRProposal(targetBranch = "") {
    if (!appApi || typeof appApi.GeneratePR !== 'function') return;

    const baseBranch = (targetBranch || selectedPRBaseBranch || '').trim();
    if (!baseBranch) {
        setPRStatusBanner('error', 'Veuillez choisir une branche cible.');
        return;
    }
    selectedPRBaseBranch = baseBranch;

    const branchStep = document.getElementById('pr-branch-step');
    const reviewCard = document.getElementById('pr-review-card');
    const selectedBaseEl = document.getElementById('pr-selected-base');
    const feedbackInput = document.getElementById('pr-feedback');
    const titleInput = document.getElementById('pr-title-input');
    const bodyInput = document.getElementById('pr-body-input');
    const genBtn = document.getElementById('btn-pr-generate');
    const progressMeta = document.getElementById('pr-progress-meta');
    const commitBadge = document.getElementById('pr-commit-count-badge');

    const feedback = (feedbackInput?.value || '').trim();

    if (branchStep) branchStep.style.display = 'none';
    if (reviewCard) reviewCard.style.display = 'none';
    if (genBtn) genBtn.disabled = true;
    if (progressMeta) progressMeta.textContent = 'Initialisation de la génération...';
    setPRStatusBanner('', '');
    const prCancelBtn = document.getElementById('pr-cancel-btn');
    if (prCancelBtn) prCancelBtn.style.display = 'inline-flex';
    setPRLoading(true, `Génération de la Pull Request vers « ${baseBranch} »...`);

    activeGenerationCount++;
    try {
        const res = await appApi.GeneratePR(baseBranch, feedback);
        if (!res || !res.success) {
            setPRStatusBanner('error', res?.error || 'Échec de la génération de la Pull Request.');
            if (branchStep) branchStep.style.display = 'block';
            return;
        }
        if (selectedBaseEl) selectedBaseEl.textContent = baseBranch;
        if (titleInput) titleInput.value = res.title || '';
        if (bodyInput) bodyInput.value = res.body || '';
        if (commitBadge && typeof res.commit_count === 'number') {
            commitBadge.textContent = `${res.commit_count} commit${res.commit_count > 1 ? 's' : ''}`;
            commitBadge.style.display = 'inline-flex';
        }
        if (reviewCard) reviewCard.style.display = 'block';
        showToast('Proposition de Pull Request générée !', 'success');
    } catch (err) {
        if (isGenerationCanceledError(err)) {
            showToast('Génération de la Pull Request annulée.', 'warning');
        } else {
            setPRStatusBanner('error', `Erreur lors de la génération de la PR : ${err}`);
        }
        if (branchStep) branchStep.style.display = 'block';
    } finally {
        activeGenerationCount = Math.max(0, activeGenerationCount - 1);
        if (prCancelBtn) prCancelBtn.style.display = 'none';
        setPRLoading(false);
        if (genBtn) genBtn.disabled = false;
    }
}

async function submitCreatePR() {
    if (!appApi || typeof appApi.CreatePR !== 'function') return;

    const baseBranch = (selectedPRBaseBranch || '').trim();
    const title = (document.getElementById('pr-title-input')?.value || '').trim();
    const body = document.getElementById('pr-body-input')?.value || '';
    const draft = Boolean(document.getElementById('pr-draft-checkbox')?.checked);
    const createBtn = document.getElementById('btn-pr-create');

    if (!baseBranch) {
        setPRStatusBanner('error', 'Veuillez sélectionner une branche cible.');
        return;
    }
    if (!title) {
        setPRStatusBanner('error', 'Le titre de la Pull Request est obligatoire.');
        return;
    }

    if (createBtn) {
        createBtn.disabled = true;
        createBtn.textContent = '⏳ Création en cours...';
    }
    setPRStatusBanner('info', 'Création de la Pull Request sur GitHub en cours...');

    try {
        const res = await appApi.CreatePR({
            base_branch: baseBranch,
            title,
            body,
            draft
        });
        if (!res || !res.success) {
            setPRStatusBanner('error', res?.error || 'Échec de la création de la Pull Request.');
            return;
        }
        const label = res.draft ? 'Pull Request (brouillon) créée avec succès' : 'Pull Request créée avec succès';
        setPRStatusBanner('success', res.message || label, res.url || '');
        showToast(label, 'success');
    } catch (err) {
        setPRStatusBanner('error', `Erreur lors de la création de la PR : ${err}`);
    } finally {
        if (createBtn) {
            createBtn.disabled = false;
            createBtn.textContent = '🚀 Créer la Pull Request';
        }
    }
}

function resetPRForm() {
    selectedPRBaseBranch = "";
    const branchStep = document.getElementById('pr-branch-step');
    const reviewCard = document.getElementById('pr-review-card');
    const feedbackInput = document.getElementById('pr-feedback');
    const titleInput = document.getElementById('pr-title-input');
    const bodyInput = document.getElementById('pr-body-input');
    const draftCheckbox = document.getElementById('pr-draft-checkbox');
    const progressMeta = document.getElementById('pr-progress-meta');
    const commitBadge = document.getElementById('pr-commit-count-badge');

    if (branchStep) branchStep.style.display = 'block';
    if (reviewCard) reviewCard.style.display = 'none';
    if (feedbackInput) feedbackInput.value = '';
    if (titleInput) titleInput.value = '';
    if (bodyInput) bodyInput.value = '';
    if (draftCheckbox) draftCheckbox.checked = false;
    if (progressMeta) progressMeta.textContent = '';
    if (commitBadge) commitBadge.style.display = 'none';
    setPRStatusBanner('', '');
}

function initPREventListeners() {
    document.getElementById('btn-pr-refresh')?.addEventListener('click', refreshPRBranches);
    document.getElementById('btn-pr-generate')?.addEventListener('click', () => generatePRProposal());
    document.getElementById('btn-pr-create')?.addEventListener('click', submitCreatePR);
    document.getElementById('btn-pr-reset')?.addEventListener('click', resetPRForm);
}

// =========================================================================
// REVIEW DE PULL REQUEST (PR REVIEW)
// =========================================================================

let prReviewSelectedNumber = 0;
let prReviewLastVerdict = 'comment';

function setPRReviewStatusBanner(type, message) {
    const banner = document.getElementById('pr-review-status-banner');
    const icon = document.getElementById('pr-review-status-icon');
    const text = document.getElementById('pr-review-status-text');
    if (!banner || !icon || !text) return;
    if (!message) {
        banner.style.display = 'none';
        return;
    }
    banner.className = 'banner-alert';
    if (type === 'success') {
        banner.classList.add('banner-alert-success');
        icon.textContent = '✅';
    } else if (type === 'error') {
        banner.classList.add('banner-alert-danger');
        icon.textContent = '❌';
    } else {
        icon.textContent = 'ℹ️';
    }
    text.textContent = message;
    banner.style.display = 'flex';
}

function renderPRReviewList(containerId, groupId, items) {
    const list = document.getElementById(containerId);
    const group = document.getElementById(groupId);
    if (!list || !group) return;
    list.innerHTML = '';
    if (!Array.isArray(items) || items.length === 0) {
        group.style.display = 'none';
        return;
    }
    items.forEach((item) => {
        const li = document.createElement('li');
        li.textContent = item;
        list.appendChild(li);
    });
    group.style.display = 'block';
}

async function refreshPRReviewTargets() {
    if (!appApi || typeof appApi.ListReviewTargets !== 'function') return;
    const warning = document.getElementById('pr-review-gh-warning');
    const warningText = document.getElementById('pr-review-gh-warning-text');
    const prsList = document.getElementById('pr-review-prs-list');
    const baseSelect = document.getElementById('pr-review-base-select');
    const headSelect = document.getElementById('pr-review-head-select');

    if (prsList) {
        prsList.innerHTML = '<div class="empty-state">Chargement des Pull Requests...</div>';
    }
    setPRReviewStatusBanner('', '');

    try {
        const res = await appApi.ListReviewTargets();
        if (!res || res.success === false) {
            setPRReviewStatusBanner('error', (res && res.error) || 'Impossible de charger les cibles de review.');
            return;
        }

        if (warning && warningText) {
            if (res.gh_available === false) {
                warningText.textContent = res.gh_warning || "GitHub CLI (gh) n'est pas disponible. Vous pouvez toujours analyser des branches locales.";
                warning.style.display = 'flex';
            } else if (res.gh_warning) {
                warningText.textContent = res.gh_warning;
                warning.style.display = 'flex';
            } else {
                warning.style.display = 'none';
            }
        }

        const localBranches = Array.isArray(res.local_branches) ? res.local_branches : [];
        const remoteBranches = Array.isArray(res.remote_branches) ? res.remote_branches : [];
        const branches = Array.from(new Set([...localBranches, ...remoteBranches]));
        if (baseSelect) {
            const currentBase = baseSelect.value;
            baseSelect.innerHTML = '<option value="">— Sélectionner —</option>';
            branches.forEach((b) => {
                const opt = document.createElement('option');
                opt.value = b;
                opt.textContent = b;
                baseSelect.appendChild(opt);
            });
            baseSelect.value = currentBase || res.recommended_base || '';
        }
        if (headSelect) {
            const currentHead = headSelect.value;
            headSelect.innerHTML = '<option value="">— Sélectionner —</option>';
            branches.forEach((b) => {
                const opt = document.createElement('option');
                opt.value = b;
                opt.textContent = b;
                headSelect.appendChild(opt);
            });
            headSelect.value = currentHead || res.current_branch || '';
        }

        if (prsList) {
            const openPRs = Array.isArray(res.prs) ? res.prs : [];
            if (openPRs.length === 0) {
                prsList.innerHTML = '<div class="empty-state">Aucune Pull Request ouverte détectée. Sélectionnez deux branches ci-dessous.</div>';
            } else {
                prsList.innerHTML = '';
                openPRs.forEach((pr) => {
                    const btn = document.createElement('button');
                    btn.type = 'button';
                    btn.className = 'pr-review-pr-card';
                    if (prReviewSelectedNumber && prReviewSelectedNumber === pr.number) {
                        btn.classList.add('selected');
                    }

                    const main = document.createElement('div');
                    main.className = 'pr-review-pr-main';

                    const header = document.createElement('div');
                    header.className = 'pr-review-pr-header';

                    const num = document.createElement('span');
                    num.className = 'pr-review-pr-number';
                    num.textContent = `#${pr.number}`;

                    const title = document.createElement('span');
                    title.className = 'pr-review-pr-title';
                    title.textContent = pr.title || `Pull Request #${pr.number}`;

                    header.appendChild(num);
                    header.appendChild(title);

                    const meta = document.createElement('div');
                    meta.className = 'pr-review-pr-meta';

                    const headPill = document.createElement('span');
                    headPill.className = 'pr-review-branch-pill';
                    headPill.textContent = pr.head_ref || '?';

                    const arrow = document.createElement('span');
                    arrow.textContent = '→';

                    const basePill = document.createElement('span');
                    basePill.className = 'pr-review-branch-pill';
                    basePill.textContent = pr.base_ref || '?';

                    meta.appendChild(headPill);
                    meta.appendChild(arrow);
                    meta.appendChild(basePill);

                    if (pr.author) {
                        const author = document.createElement('span');
                        author.textContent = `· par @${pr.author}`;
                        meta.appendChild(author);
                    }

                    main.appendChild(header);
                    main.appendChild(meta);

                    const cta = document.createElement('span');
                    cta.className = 'pr-review-pr-cta';
                    cta.textContent = 'Analyser →';

                    btn.appendChild(main);
                    btn.appendChild(cta);

                    btn.addEventListener('click', () => {
                        prReviewSelectedNumber = pr.number || 0;
                        if (baseSelect) baseSelect.value = pr.base_ref || '';
                        if (headSelect) headSelect.value = pr.head_ref || '';
                        prsList.querySelectorAll('.pr-review-pr-card').forEach((el) => el.classList.remove('selected'));
                        btn.classList.add('selected');
                        generatePRReviewReport();
                    });
                    prsList.appendChild(btn);
                });
            }
        }
    } catch (err) {
        setPRReviewStatusBanner('error', `Erreur lors du chargement des cibles : ${err.message || err}`);
        if (prsList) {
            prsList.innerHTML = '<div class="empty-state">Impossible de charger les Pull Requests.</div>';
        }
    }
}

async function generatePRReviewReport() {
    if (!appApi || typeof appApi.GeneratePRReview !== 'function') return;
    const baseRef = document.getElementById('pr-review-base-select')?.value?.trim() || '';
    const headRef = document.getElementById('pr-review-head-select')?.value?.trim() || '';
    const runChecks = Boolean(document.getElementById('pr-review-run-checks')?.checked);
    const checkCmd = document.getElementById('pr-review-check-cmd')?.value?.trim() || '';
    const useWorktree = true;

    if (!baseRef || !headRef) {
        setPRReviewStatusBanner('error', 'Veuillez sélectionner une branche de base et une branche à analyser.');
        return;
    }

    const loading = document.getElementById('pr-review-loading');
    const progressMeta = document.getElementById('pr-review-progress-meta');
    const targetStep = document.getElementById('pr-review-target-step');
    const resultCard = document.getElementById('pr-review-result-card');

    if (loading) loading.style.display = 'flex';
    if (progressMeta) progressMeta.textContent = '';
    setPRReviewStatusBanner('', '');

    activeGenerationCount++;
    try {
        const res = await appApi.GeneratePRReview({
            BaseRef: baseRef,
            HeadRef: headRef,
            PRNumber: prReviewSelectedNumber,
            RunChecks: runChecks,
            CheckCmd: checkCmd,
            UseWorktree: useWorktree,
        });

        if (!res || res.success === false) {
            setPRReviewStatusBanner('error', (res && res.error) || 'Échec de la génération de la review.');
            return;
        }

        const targetEl = document.getElementById('pr-review-result-target');
        const verdictBadge = document.getElementById('pr-review-verdict-badge');
        const summaryEl = document.getElementById('pr-review-summary');
        const markdownInput = document.getElementById('pr-review-markdown-input');
        const checkGroup = document.getElementById('pr-review-check-summary-group');
        const checkEl = document.getElementById('pr-review-check-summary');
        const publishBtn = document.getElementById('btn-pr-review-publish');

        if (targetEl) {
            targetEl.textContent = res.pr_number > 0
                ? `PR #${res.pr_number} (${res.head_ref} → ${res.base_ref})`
                : `${res.head_ref} → ${res.base_ref}`;
        }

        const verdict = (res.verdict || 'comment').toLowerCase();
        prReviewLastVerdict = ['comment', 'approve', 'request_changes'].includes(verdict) ? verdict : 'comment';
        if (verdictBadge) {
            verdictBadge.textContent = verdict.toUpperCase();
            verdictBadge.className = 'badge';
            if (verdict === 'approve') {
                verdictBadge.classList.add('badge-success');
            } else if (verdict === 'request_changes') {
                verdictBadge.classList.add('badge-danger');
            } else {
                verdictBadge.classList.add('badge-info');
            }
        }

        if (summaryEl) {
            summaryEl.textContent = res.summary || 'Aucun résumé fourni.';
        }

        renderPRReviewList('pr-review-blocking', 'pr-review-blocking-group', res.blocking_issues);

        if (checkGroup && checkEl) {
            if (res.check_summary) {
                const status = res.check_summary.passed ? 'SUCCÈS' : 'ÉCHEC';
                checkEl.textContent = `[${status}] ${res.check_summary.command || ''} — ${res.check_summary.output || ''}`;
                checkGroup.style.display = 'block';
            } else {
                checkGroup.style.display = 'none';
            }
        }

        if (markdownInput) {
            markdownInput.value = res.markdown || '';
        }
        const renderedEl = document.getElementById('pr-review-rendered-html');
        if (renderedEl) {
            renderedEl.innerHTML = renderMarkdownBasic(res.markdown || '');
        }

        const canPublish = (res.pr_number || prReviewSelectedNumber) > 0;
        if (publishBtn) publishBtn.style.display = canPublish ? 'inline-flex' : 'none';

        if (targetStep) targetStep.style.display = 'none';
        if (resultCard) resultCard.style.display = 'block';
        setPRReviewStatusBanner('success', 'Analyse de la Pull Request terminée.');
    } catch (err) {
        if (isGenerationCanceledError(err)) {
            showToast('Analyse de la Pull Request annulée.', 'warning');
        } else {
            setPRReviewStatusBanner('error', `Erreur lors de l'analyse : ${err.message || err}`);
        }
    } finally {
        activeGenerationCount = Math.max(0, activeGenerationCount - 1);
        if (loading) loading.style.display = 'none';
    }
}

async function submitPublishPRReview() {
    if (!appApi || typeof appApi.PublishPRReview !== 'function') return;
    const verdict = prReviewLastVerdict || 'comment';
    const body = document.getElementById('pr-review-markdown-input')?.value?.trim() || '';
    if (prReviewSelectedNumber <= 0) {
        setPRReviewStatusBanner('error', 'Aucune Pull Request sélectionnée pour la publication.');
        return;
    }
    if (!body) {
        setPRReviewStatusBanner('error', 'Le contenu de la review ne peut pas être vide.');
        return;
    }
    try {
        const res = await appApi.PublishPRReview(prReviewSelectedNumber, verdict, body);
        if (!res || res.success === false) {
            setPRReviewStatusBanner('error', (res && res.error) || 'Échec de la publication sur GitHub.');
            return;
        }
        setPRReviewStatusBanner('success', res.message || `Review publiée sur la PR #${prReviewSelectedNumber}.`);
    } catch (err) {
        setPRReviewStatusBanner('error', `Erreur de publication : ${err.message || err}`);
    }
}

function resetPRReviewForm() {
    prReviewSelectedNumber = 0;
    const targetStep = document.getElementById('pr-review-target-step');
    const resultCard = document.getElementById('pr-review-result-card');
    const progressMeta = document.getElementById('pr-review-progress-meta');
    if (targetStep) targetStep.style.display = 'block';
    if (resultCard) resultCard.style.display = 'none';
    if (progressMeta) progressMeta.textContent = '';
    document.querySelectorAll('#pr-review-prs-list .pr-review-pr-card').forEach((el) => el.classList.remove('selected'));
    setPRReviewStatusBanner('', '');
}

function initPRReviewEventListeners() {
    document.getElementById('btn-pr-review-refresh')?.addEventListener('click', refreshPRReviewTargets);
    document.getElementById('btn-pr-review-generate')?.addEventListener('click', generatePRReviewReport);
    document.getElementById('btn-pr-review-publish')?.addEventListener('click', submitPublishPRReview);
    document.getElementById('btn-pr-review-reset')?.addEventListener('click', resetPRReviewForm);
    document.getElementById('pr-review-run-checks')?.addEventListener('change', (e) => {
        const cmdGroup = document.getElementById('pr-review-check-cmd-group');
        if (cmdGroup) {
            cmdGroup.style.display = e.target.checked ? 'block' : 'none';
        }
    });
    document.getElementById('btn-pr-review-copy')?.addEventListener('click', async () => {
        const body = document.getElementById('pr-review-markdown-input')?.value || '';
        if (!body) return;
        try {
            await navigator.clipboard.writeText(body);
            showToast('Markdown de la review copié !', 'success');
        } catch (_) {
            showToast('Impossible de copier dans le presse-papiers.', 'error');
        }
    });
}

// =========================================================================
// COMPTE RENDU DE SPRINT (SPRINT REPORT)
// =========================================================================

function formatISODateLocal(d) {
    const pad = (n) => String(n).padStart(2, '0');
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

function initSprintReportDefaults() {
    const sinceInput = document.getElementById('sr-since-input');
    const untilInput = document.getElementById('sr-until-input');
    const today = new Date();
    const weekAgo = new Date(today);
    weekAgo.setDate(today.getDate() - 7);
    if (sinceInput && !sinceInput.value) {
        sinceInput.value = formatISODateLocal(weekAgo);
    }
    if (untilInput && !untilInput.value) {
        untilInput.value = formatISODateLocal(today);
    }
    updateSprintReportTargetPath();
}

function getSprintReportNumber() {
    const raw = parseInt(document.getElementById('sr-number-input')?.value || '1', 10);
    return Number.isFinite(raw) && raw >= 1 ? raw : 1;
}

function updateSprintReportTargetPath() {
    const num = getSprintReportNumber();
    const label = document.getElementById('sr-target-path-label');
    if (label) {
        label.textContent = `sprint/sprint-${String(num).padStart(2, '0')}.md`;
    }
}

async function handleGenerateSprintReport() {
    const genBtn = document.getElementById('sr-generate-btn');
    const cancelBtn = document.getElementById('sr-cancel-btn');
    const loading = document.getElementById('sr-loading');
    const progressMeta = document.getElementById('sr-progress-meta');
    const errorBanner = document.getElementById('sr-error-banner');
    const errorText = document.getElementById('sr-error-text');
    const resultArea = document.getElementById('sr-result-area');

    const num = getSprintReportNumber();
    const since = document.getElementById('sr-since-input')?.value || '';
    const untilRaw = document.getElementById('sr-until-input')?.value || '';
    const until = untilRaw ? `${untilRaw} 23:59:59` : '';

    if (errorBanner) errorBanner.style.display = 'none';
    if (resultArea) resultArea.style.display = 'none';
    if (progressMeta) progressMeta.textContent = '';
    if (loading) loading.style.display = 'flex';
    if (genBtn) genBtn.disabled = true;

    activeGenerationCount++;
    try {
        const res = await appApi.GetSprintReport(num, since, until);
        if (!res || !res.success) {
            const msg = (res && res.error) ? res.error : "Impossible de générer le compte rendu de sprint.";
            if (errorText) errorText.textContent = msg;
            if (errorBanner) errorBanner.style.display = 'flex';
            showToast(msg, "error");
            return;
        }

        const markdown = res.markdown || '';
        const rawArea = document.getElementById('sr-raw-markdown');
        const rendered = document.getElementById('sr-rendered-html');
        const metaBadge = document.getElementById('sr-meta-badge');
        const commitsBadge = document.getElementById('sr-commits-badge');

        if (rawArea) rawArea.value = markdown;
        if (rendered) {
            rendered.innerHTML = renderMarkdownBasic(markdown);
        }
        if (metaBadge) metaBadge.textContent = `Sprint ${res.sprint_number || num}`;
        if (commitsBadge) {
            const count = typeof res.commit_count === 'number' ? res.commit_count : 0;
            commitsBadge.textContent = `${count} commit(s) analysé(s)`;
        }
        updateSprintReportTargetPath();
        if (resultArea) resultArea.style.display = 'block';
        showToast(`Compte rendu du sprint ${num} généré !`, "success");
    } catch (err) {
        if (isGenerationCanceledError(err)) {
            showToast("Génération du compte rendu annulée.", "warning");
        } else {
            const msg = err?.message || String(err);
            if (errorText) errorText.textContent = msg;
            if (errorBanner) errorBanner.style.display = 'flex';
            showToast(`Erreur : ${msg}`, "error");
        }
    } finally {
        activeGenerationCount = Math.max(0, activeGenerationCount - 1);
        if (loading) loading.style.display = 'none';
        if (genBtn) genBtn.disabled = false;
    }
}

async function handleCancelSprintReport() {
    try {
        if (typeof appApi.CancelGeneration === 'function') {
            await appApi.CancelGeneration();
            showToast("Annulation de la génération demandée.", "info");
        }
    } catch (err) {
        showToast(`Impossible d'annuler : ${err?.message || err}`, "error");
    }
}

async function handleSaveSprintReport() {
    const num = getSprintReportNumber();
    const content = document.getElementById('sr-raw-markdown')?.value || '';
    if (!content.trim()) {
        showToast("Aucun contenu à enregistrer.", "warning");
        return;
    }
    try {
        await appApi.SaveSprintReportMarkdown(num, content);
        const rel = `sprint/sprint-${String(num).padStart(2, '0')}.md`;
        showToast(`Compte rendu sauvegardé dans ${rel} !`, "success");
    } catch (err) {
        showToast(`Erreur de sauvegarde : ${err?.message || err}`, "error");
    }
}
