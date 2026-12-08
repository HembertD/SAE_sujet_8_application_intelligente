PYTHON ?= $(shell \
	if [ -x "$(CURDIR)/.venv/bin/python" ]; then echo "$(CURDIR)/.venv/bin/python"; \
	elif [ -x "$(CURDIR)/.venv/Scripts/python.exe" ]; then echo "$(CURDIR)/.venv/Scripts/python.exe"; \
	elif [ -n "$(VIRTUAL_ENV)" ] && [ -x "$(VIRTUAL_ENV)/bin/python" ]; then echo "$(VIRTUAL_ENV)/bin/python"; \
	elif [ -n "$(VIRTUAL_ENV)" ] && [ -x "$(VIRTUAL_ENV)/Scripts/python.exe" ]; then echo "$(VIRTUAL_ENV)/Scripts/python.exe"; \
	elif command -v python3 >/dev/null 2>&1; then command -v python3; \
	else command -v python; fi)

.PHONY: test test-unit test-e2e test-go coverage coverage-py coverage-go clean-cov

test: test-unit test-e2e test-go

test-unit:
	$(PYTHON) -m pytest -m "not slow and not e2e" -v

test-e2e:
	$(PYTHON) -m pytest -m e2e -v

test-go:
	cd src/cli && go test -v ./...
	cd test/cli && PYTHON_BIN="$(PYTHON)" MOCK_AI=true go test -v ./...

coverage:
	rm -f .coverage .coverage.*
	rm -rf /tmp/gitelligence-gocov && mkdir -p /tmp/gitelligence-gocov/unit /tmp/gitelligence-gocov/e2e
	COVERAGE_FILE="$(CURDIR)/.coverage" COVERAGE_PROCESS_START="$(CURDIR)/.coveragerc" GOCOVERDIR=/tmp/gitelligence-gocov/e2e $(PYTHON) -m pytest -m "not slow" --cov=src/git_commit_release_notes_generator --cov-config=.coveragerc --cov-report=term-missing -q
	cd test/cli && PYTHON_BIN="$(PYTHON)" MOCK_AI=true go test -cover -coverpkg=sae-git-cli/... ./... -args -test.gocoverdir=/tmp/gitelligence-gocov/unit
	cd src/cli && go tool covdata percent -i=/tmp/gitelligence-gocov/unit,/tmp/gitelligence-gocov/e2e
	cd src/cli && go tool covdata textfmt -i=/tmp/gitelligence-gocov/unit,/tmp/gitelligence-gocov/e2e -o=/tmp/gitelligence-gocov/merged.out && go tool cover -func=/tmp/gitelligence-gocov/merged.out | tail -n 1

coverage-py:
	rm -f .coverage .coverage.*
	COVERAGE_FILE="$(CURDIR)/.coverage" COVERAGE_PROCESS_START="$(CURDIR)/.coveragerc" $(PYTHON) -m pytest -m "not slow" --cov=src/git_commit_release_notes_generator --cov-config=.coveragerc --cov-report=term-missing -q

coverage-go:
	rm -rf /tmp/gitelligence-gocov && mkdir -p /tmp/gitelligence-gocov/unit /tmp/gitelligence-gocov/e2e
	cd test/cli && PYTHON_BIN="$(PYTHON)" MOCK_AI=true go test -cover -coverpkg=sae-git-cli/... ./... -args -test.gocoverdir=/tmp/gitelligence-gocov/unit
	GOCOVERDIR=/tmp/gitelligence-gocov/e2e $(PYTHON) -m pytest -m e2e -q
	cd src/cli && go tool covdata percent -i=/tmp/gitelligence-gocov/unit,/tmp/gitelligence-gocov/e2e
	cd src/cli && go tool covdata textfmt -i=/tmp/gitelligence-gocov/unit,/tmp/gitelligence-gocov/e2e -o=/tmp/gitelligence-gocov/merged.out && go tool cover -func=/tmp/gitelligence-gocov/merged.out | tail -n 1

clean-cov:
	rm -rf .coverage .coverage.* htmlcov /tmp/gitelligence-gocov
