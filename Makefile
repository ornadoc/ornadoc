# Ornadoc - common tasks. `make` or `make help` lists them.
# The steps mirror .github/workflows/ci.yml, so `make ci` passes locally before CI runs.

BIN     := bin/orna
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.DEFAULT_GOAL := help
.PHONY: help build install run test test-raw cover-html race cover bench fmt fmt-check vet lint examples pdf golden ci clean

help: ## List the targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-10s %s\n", $$1, $$2}'

build: ## Build bin/orna
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/orna

install: ## Install orna into $GOBIN (or ~/go/bin)
	go install -trimpath -ldflags "$(LDFLAGS)" ./cmd/orna

run: build ## Run orna with ARGS, e.g. make run ARGS="build examples/demo.orna"
	./$(BIN) $(ARGS)

test: ## Run the tests: per-package counts, failures, coverage and least covered functions
	@scripts/test.sh

test-raw: ## Run the tests with plain go test output
	go test ./...

cover-html: ## Open the coverage report from the last test run in a browser
	go tool cover -html=coverage.out

race: ## Run the tests with the race detector, as CI does
	go test -race ./...

cover: ## Tests with coverage; writes coverage.out and prints the total
	go test -race -coverpkg=./... -coverprofile=coverage.out ./...
	@go tool cover -func=coverage.out | tail -1

bench: ## Run the benchmarks
	go test -run '^$$' -bench . -benchmem ./...

# gofmt comes from the Go version in go.mod, as in CI: the one on PATH can be older and format differently.
fmt: ## Format the code with gofmt
	"$$(go env GOROOT)/bin/gofmt" -w .

fmt-check: ## Fail if any file needs gofmt
	@out=$$("$$(go env GOROOT)/bin/gofmt" -l .); if [ -n "$$out" ]; then echo "These files need gofmt -w:"; echo "$$out"; exit 1; fi

vet: ## Run go vet
	go vet ./...

lint: fmt-check vet ## gofmt check and go vet

examples: ## Check the example documents
	go run ./cmd/orna check examples

pdf: ## Export examples/demo.orna to a PDF with Chrome (needs Chrome)
	go run ./cmd/orna build examples/demo.orna -o $(or $(TMPDIR),/tmp)/demo.pdf
	@test -s $(or $(TMPDIR),/tmp)/demo.pdf && echo "wrote $(or $(TMPDIR),/tmp)/demo.pdf"

golden: ## Rewrite the end-to-end golden files after an intended output change
	go test ./cmd/orna -run E2E -update

ci: lint cover examples ## Everything CI's test job runs (without the PDF export)

clean: ## Remove bin/ and coverage.out
	rm -rf bin coverage.out
