PYTHON ?= $(shell \
	if [ -x "$(CURDIR)/.venv/bin/python" ]; then echo "$(CURDIR)/.venv/bin/python"; \
	elif [ -x "$(CURDIR)/.venv/Scripts/python.exe" ]; then echo "$(CURDIR)/.venv/Scripts/python.exe"; \
	elif [ -n "$(VIRTUAL_ENV)" ] && [ -x "$(VIRTUAL_ENV)/bin/python" ]; then echo "$(VIRTUAL_ENV)/bin/python"; \
	elif [ -n "$(VIRTUAL_ENV)" ] && [ -x "$(VIRTUAL_ENV)/Scripts/python.exe" ]; then echo "$(VIRTUAL_ENV)/Scripts/python.exe"; \
	elif command -v python3 >/dev/null 2>&1; then command -v python3; \
	else command -v python; fi)

GOCOV_DIR ?= $(CURDIR)/.tmp/gitelligence-gocov
JSCOV_DIR ?= $(CURDIR)/.tmp/gitelligence-jscov
# Isole totalement toutes les cibles de test/couverture du .env local du dépôt
# (les .env temporaires créés par les tests dans tmp_path / t.TempDir restent lus).
TEST_ENV := GITELLIGENCE_IGNORE_REPO_ENV=1

.PHONY: test test-unit test-e2e test-go build-gui-frontend coverage coverage-py coverage-go coverage-js clean-cov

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

coverage: build-gui-frontend
	rm -f .coverage .coverage.*
	rm -rf "$(GOCOV_DIR)" "$(JSCOV_DIR)" && mkdir -p "$(GOCOV_DIR)/unit" "$(GOCOV_DIR)/gui" "$(GOCOV_DIR)/e2e" "$(JSCOV_DIR)"
	$(TEST_ENV) COVERAGE_FILE="$(CURDIR)/.coverage" COVERAGE_PROCESS_START="$(CURDIR)/.coveragerc" GOCOVERDIR="$(GOCOV_DIR)/e2e" JSCOV_DIR="$(JSCOV_DIR)" $(PYTHON) -m pytest -m "not slow" --cov=src/git_commit_release_notes_generator --cov-config=.coveragerc --cov-report=term-missing -q
	cd test/cli && $(TEST_ENV) PYTHON_BIN="$(PYTHON)" MOCK_AI=true go test -cover -coverpkg=gitelligence-cli/...,gitelligence-bridge/... ./... -args -test.gocoverdir="$(GOCOV_DIR)/unit"
	cd src/gui && $(TEST_ENV) PYTHON_BIN="$(PYTHON)" MOCK_AI=true go test -tags headless -cover -coverpkg=gitelligence-gui/...,gitelligence-bridge/... ./... -args -test.gocoverdir="$(GOCOV_DIR)/gui"
	cd src/cli && go tool covdata percent -i="$(GOCOV_DIR)/unit,$(GOCOV_DIR)/gui,$(GOCOV_DIR)/e2e"
	cd src/cli && go tool covdata textfmt -i="$(GOCOV_DIR)/unit,$(GOCOV_DIR)/gui,$(GOCOV_DIR)/e2e" -o="$(GOCOV_DIR)/merged.out" && go tool cover -func="$(GOCOV_DIR)/merged.out" | tail -n 1
	cd src/gui/frontend && node scripts/report_js_coverage.mjs "$(JSCOV_DIR)"

coverage-py:
	rm -f .coverage .coverage.*
	$(TEST_ENV) COVERAGE_FILE="$(CURDIR)/.coverage" COVERAGE_PROCESS_START="$(CURDIR)/.coveragerc" $(PYTHON) -m pytest -m "not slow" --cov=src/git_commit_release_notes_generator --cov-config=.coveragerc --cov-report=term-missing -q

coverage-go: build-gui-frontend
	rm -rf "$(GOCOV_DIR)" && mkdir -p "$(GOCOV_DIR)/unit" "$(GOCOV_DIR)/gui" "$(GOCOV_DIR)/e2e"
	cd test/cli && $(TEST_ENV) PYTHON_BIN="$(PYTHON)" MOCK_AI=true go test -cover -coverpkg=gitelligence-cli/...,gitelligence-bridge/... ./... -args -test.gocoverdir="$(GOCOV_DIR)/unit"
	cd src/gui && $(TEST_ENV) PYTHON_BIN="$(PYTHON)" MOCK_AI=true go test -tags headless -cover -coverpkg=gitelligence-gui/...,gitelligence-bridge/... ./... -args -test.gocoverdir="$(GOCOV_DIR)/gui"
	$(TEST_ENV) GOCOVERDIR="$(GOCOV_DIR)/e2e" $(PYTHON) -m pytest -m e2e -q
	cd src/cli && go tool covdata percent -i="$(GOCOV_DIR)/unit,$(GOCOV_DIR)/gui,$(GOCOV_DIR)/e2e"
	cd src/cli && go tool covdata textfmt -i="$(GOCOV_DIR)/unit,$(GOCOV_DIR)/gui,$(GOCOV_DIR)/e2e" -o="$(GOCOV_DIR)/merged.out" && go tool cover -func="$(GOCOV_DIR)/merged.out" | tail -n 1

coverage-js: build-gui-frontend
	rm -rf "$(JSCOV_DIR)" && mkdir -p "$(JSCOV_DIR)"
	$(TEST_ENV) JSCOV_DIR="$(JSCOV_DIR)" $(PYTHON) -m pytest test/e2e/test_e2e_gui_playwright.py -m e2e -q
	cd src/gui/frontend && node scripts/report_js_coverage.mjs "$(JSCOV_DIR)"

clean-cov:
	rm -rf .coverage .coverage.* htmlcov "$(GOCOV_DIR)" "$(JSCOV_DIR)"
