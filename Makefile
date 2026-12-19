PYTHON ?= $(shell \
	if [ -x "$(CURDIR)/.venv/bin/python" ]; then echo "$(CURDIR)/.venv/bin/python"; \
	elif [ -x "$(CURDIR)/.venv/Scripts/python.exe" ]; then echo "$(CURDIR)/.venv/Scripts/python.exe"; \
	elif [ -n "$(VIRTUAL_ENV)" ] && [ -x "$(VIRTUAL_ENV)/bin/python" ]; then echo "$(VIRTUAL_ENV)/bin/python"; \
	elif [ -n "$(VIRTUAL_ENV)" ] && [ -x "$(VIRTUAL_ENV)/Scripts/python.exe" ]; then echo "$(VIRTUAL_ENV)/Scripts/python.exe"; \
	elif command -v python3 >/dev/null 2>&1; then command -v python3; \
	else command -v python; fi)

PYCOV_DIR ?= $(CURDIR)/.tmp/gitelligence-pycov
GOCOV_DIR ?= $(CURDIR)/.tmp/gitelligence-gocov
JSCOV_DIR ?= $(CURDIR)/.tmp/gitelligence-jscov
GOWORK_FILE = $(abspath $(GOCOV_DIR)/go.work)
GOCOV_INPUTS ?= $(GOCOV_DIR)/unit,$(GOCOV_DIR)/gui,$(GOCOV_DIR)/e2e
PYTEST_WORKERS ?= 4
E2E_WORKERS ?= 4
PLAYWRIGHT_WORKERS ?= 4
# Isole totalement toutes les cibles de test/couverture du .env local du dépôt
# (les .env temporaires créés par les tests dans tmp_path / t.TempDir restent lus).
TEST_ENV := GITELLIGENCE_IGNORE_REPO_ENV=1
COV_ENV := $(TEST_ENV) GITELLIGENCE_DISABLE_DESKTOP_NOTIFICATIONS=true

.PHONY: test test-unit test-e2e test-go build-gui-frontend coverage coverage-quick coverage-py coverage-go coverage-e2e coverage-js coverage-report clean-cov _cov-py _cov-go-cli _cov-go-gui _cov-go-bridge _cov-e2e _cov-js

test: test-unit test-e2e test-go

test-unit:
	$(TEST_ENV) $(PYTHON) -m pytest -m "not slow and not e2e" -v

test-e2e:
	$(TEST_ENV) $(PYTHON) -m pytest -m e2e -v

build-gui-frontend:
	if [ ! -d src/gui/frontend/node_modules ]; then (cd src/gui/frontend && npm ci); fi
	cd src/gui/frontend && npm run build

test-go: build-gui-frontend
	cd src/cli && $(TEST_ENV) go test -v ./...
	cd test/cli && $(TEST_ENV) PYTHON_BIN="$(PYTHON)" MOCK_AI=true go test -v ./...
	cd src/gui && $(TEST_ENV) go vet -tags headless ./...
	cd src/gui && $(TEST_ENV) PYTHON_BIN="$(PYTHON)" MOCK_AI=true go test -tags headless -v ./...

_cov-py:
	@mkdir -p "$(PYCOV_DIR)"
	$(COV_ENV) COVERAGE_FILE="$(PYCOV_DIR)/.coverage.py" COVERAGE_PROCESS_START="$(CURDIR)/.coveragerc" $(PYTHON) -m pytest -n $(PYTEST_WORKERS) -m "not slow and not e2e" --cov=src/git_commit_release_notes_generator --cov-config=.coveragerc --cov-report= -q

_cov-go-cli:
	@mkdir -p "$(GOCOV_DIR)/unit"
	cd test/cli && $(COV_ENV) PYTHON_BIN="$(PYTHON)" MOCK_AI=true go test -cover -coverpkg=gitelligence-cli/...,gitelligence-bridge/... ./... -args -test.gocoverdir="$(GOCOV_DIR)/unit"

_cov-go-gui:
	@mkdir -p "$(GOCOV_DIR)/gui"
	cd src/gui && $(COV_ENV) PYTHON_BIN="$(PYTHON)" MOCK_AI=true go test -tags headless -cover -coverpkg=gitelligence-gui/...,gitelligence-bridge/... ./... -args -test.gocoverdir="$(GOCOV_DIR)/gui"

_cov-go-bridge:
	cd src/bridge && $(COV_ENV) go test ./...

_cov-e2e:
	@mkdir -p "$(PYCOV_DIR)" "$(GOCOV_DIR)/e2e"
	$(COV_ENV) COVERAGE_FILE="$(PYCOV_DIR)/.coverage.e2e" COVERAGE_PROCESS_START="$(CURDIR)/.coveragerc" GOCOVERDIR="$(GOCOV_DIR)/e2e" $(PYTHON) -m pytest -n $(E2E_WORKERS) -m e2e --ignore=test/e2e/test_e2e_gui_playwright.py --cov=src/git_commit_release_notes_generator --cov-config=.coveragerc --cov-report= -q

_cov-js:
	@mkdir -p "$(PYCOV_DIR)" "$(GOCOV_DIR)/e2e" "$(JSCOV_DIR)"
	$(COV_ENV) COVERAGE_FILE="$(PYCOV_DIR)/.coverage.js" COVERAGE_PROCESS_START="$(CURDIR)/.coveragerc" GOCOVERDIR="$(GOCOV_DIR)/e2e" JSCOV_DIR="$(JSCOV_DIR)" $(PYTHON) -m pytest -n $(PLAYWRIGHT_WORKERS) test/e2e/test_e2e_gui_playwright.py -m e2e --cov=src/git_commit_release_notes_generator --cov-config=.coveragerc --cov-report= -q

coverage: build-gui-frontend
	@rm -f .coverage .coverage.*
	@rm -rf "$(PYCOV_DIR)" "$(GOCOV_DIR)" "$(JSCOV_DIR)"
	@mkdir -p "$(PYCOV_DIR)" "$(GOCOV_DIR)/unit" "$(GOCOV_DIR)/gui" "$(GOCOV_DIR)/e2e" "$(JSCOV_DIR)"
	@$(MAKE) --no-print-directory -j6 --output-sync=target _cov-py _cov-go-cli _cov-go-gui _cov-go-bridge _cov-e2e _cov-js
	@$(MAKE) --no-print-directory coverage-report

coverage-py:
	@rm -f .coverage .coverage.* "$(PYCOV_DIR)"/.coverage.py*
	@$(MAKE) --no-print-directory _cov-py
	@rm -f .coverage && $(PYTHON) -m coverage combine --keep -q "$(PYCOV_DIR)"/.coverage.py*
	@$(PYTHON) -m coverage report

coverage-go: build-gui-frontend
	@rm -rf "$(GOCOV_DIR)" && mkdir -p "$(GOCOV_DIR)/unit" "$(GOCOV_DIR)/gui" "$(GOCOV_DIR)/e2e"
	@$(MAKE) --no-print-directory -j3 --output-sync=target _cov-go-cli _cov-go-gui _cov-go-bridge

coverage-e2e:
	@rm -f "$(PYCOV_DIR)"/.coverage.e2e*
	@$(MAKE) --no-print-directory _cov-e2e

coverage-js: build-gui-frontend
	@rm -rf "$(JSCOV_DIR)" "$(PYCOV_DIR)"/.coverage.js*
	@$(MAKE) --no-print-directory _cov-js
	@cd src/gui/frontend && node scripts/report_js_coverage.mjs "$(JSCOV_DIR)"

coverage-report:
	@if [ -d "$(PYCOV_DIR)" ] && ls "$(PYCOV_DIR)"/.coverage* >/dev/null 2>&1; then \
		rm -f .coverage && $(PYTHON) -m coverage combine --keep -q "$(PYCOV_DIR)"/.coverage*; \
	fi
	@echo ""
	@echo "===================== Python Coverage (Unit + E2E) ====================="
	@$(PYTHON) -m coverage report
	@echo ""
	@echo "==================== Go Coverage (CLI + GUI + Bridge) ===================="
	@cd src/cli && go tool covdata percent -i="$(GOCOV_INPUTS)" | sed 's/\tgitelligence-cli\/flags\t\t/\tgitelligence-cli\/flags\t\t(no statements)\n\t/'
	@cd src/cli && go tool covdata textfmt -i="$(GOCOV_INPUTS)" -o="$(GOCOV_DIR)/merged.out"
	@printf 'go 1.26.0\n\nuse (\n\t%s/src/cli\n\t%s/src/gui\n\t%s/src/bridge\n)\n' "$(CURDIR)" "$(CURDIR)" "$(CURDIR)" > "$(GOWORK_FILE)"
	@cd src/cli && GOWORK="$(GOWORK_FILE)" go tool cover -func="$(GOCOV_DIR)/merged.out" > "$(GOCOV_DIR)/functions.out"
	@grep '^total:' "$(GOCOV_DIR)/functions.out"
	@JS_SUMMARY=""; \
	if [ -d "$(JSCOV_DIR)" ] && ls "$(JSCOV_DIR)"/*.json >/dev/null 2>&1; then \
		echo ""; \
		JS_OUT=$$(cd src/gui/frontend && node scripts/report_js_coverage.mjs "$(JSCOV_DIR)"); \
		printf "%s\n" "$$JS_OUT"; \
		JS_STMTS=$$(printf "%s\n" "$$JS_OUT" | awk '/^Statements/{print $$3}'); \
		JS_BRANCH=$$(printf "%s\n" "$$JS_OUT" | awk '/^Branches/{print $$3}'); \
		JS_SUMMARY="$$JS_STMTS (branches : $$JS_BRANCH)"; \
	fi; \
	PY_TOTAL=$$($(PYTHON) -m coverage report --format=total); \
	GO_TOTAL=$$(awk '/^total:/{print $$NF}' "$(GOCOV_DIR)/functions.out"); \
	echo ""; \
	echo "==================== Synthèse Couverture ===================="; \
	printf "  %-28s %s%%\n" "Python (unitaires + E2E) :" "$$PY_TOTAL"; \
	printf "  %-28s %s\n" "Go (CLI + GUI + Bridge)  :" "$$GO_TOTAL"; \
	if [ -n "$$JS_SUMMARY" ]; then \
		printf "  %-28s %s\n" "JS Frontend (main.js)    :" "$$JS_SUMMARY"; \
	fi; \
	echo "============================================================="

coverage-quick: build-gui-frontend
	@rm -f .coverage .coverage.*
	@rm -rf "$(PYCOV_DIR)" "$(GOCOV_DIR)"
	@mkdir -p "$(PYCOV_DIR)" "$(GOCOV_DIR)/unit" "$(GOCOV_DIR)/gui"
	@$(MAKE) --no-print-directory -j4 --output-sync=target _cov-py _cov-go-cli _cov-go-gui _cov-go-bridge
	@$(MAKE) --no-print-directory coverage-report GOCOV_INPUTS="$(GOCOV_DIR)/unit,$(GOCOV_DIR)/gui"

clean-cov:
	rm -rf .coverage .coverage.* htmlcov "$(PYCOV_DIR)" "$(GOCOV_DIR)" "$(JSCOV_DIR)"
