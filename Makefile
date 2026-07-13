# MarketFlow developer workflow. Run `make help` for the list.
GO      ?= go
PKG     := ./...
BINARY  := marketflow
BIN_DIR := bin

.PHONY: help
help: ## Show this help.
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

.PHONY: tidy
tidy: ## Sync go.mod/go.sum.
	$(GO) mod tidy

.PHONY: build
build: ## Build the service binary into ./bin.
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags="-s -w" -o $(BIN_DIR)/$(BINARY) ./cmd/$(BINARY)

.PHONY: run
run: ## Run the service locally.
	$(GO) run ./cmd/$(BINARY)

.PHONY: test
test: ## Run all tests with the race detector.
	$(GO) test -race -count=1 $(PKG)

.PHONY: cover
cover: ## Run tests and print a coverage summary.
	$(GO) test -covermode=atomic -coverprofile=coverage.out $(PKG)
	$(GO) tool cover -func=coverage.out | tail -1

.PHONY: cover-html
cover-html: cover ## Open an HTML coverage report.
	$(GO) tool cover -html=coverage.out -o coverage.html

.PHONY: bench
bench: ## Run benchmarks.
	$(GO) test -run=^$$ -bench=. -benchmem ./internal/domain/

.PHONY: vet
vet: ## Run go vet.
	$(GO) vet $(PKG)

.PHONY: lint
lint: ## Run golangci-lint if installed, else go vet.
	@if command -v golangci-lint >/dev/null 2>&1; then golangci-lint run; else echo "golangci-lint not found; running go vet"; $(GO) vet $(PKG); fi

.PHONY: fmt
fmt: ## Format the codebase.
	$(GO) fmt $(PKG)

.PHONY: docker
docker: ## Build the container image.
	docker build -t $(BINARY):latest .

.PHONY: clean
clean: ## Remove build artifacts.
	rm -rf $(BIN_DIR) coverage.out coverage.html
