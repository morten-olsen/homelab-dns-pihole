.PHONY: build test clean docker-build docker-run lint lint-fix install-lint check

# Build the application
build:
	go build -o dns-pihole ./cmd/dns-pihole

# Run tests
test:
	go test -v ./...

# Run tests with coverage
test-coverage:
	go test -v -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

# Run tests with race detector
test-race:
	go test -race -v ./...

# Run e2e tests (requires Docker)
test-e2e:
	@echo "Running e2e tests..."
	@if ! command -v docker-compose >/dev/null 2>&1 && ! docker compose version >/dev/null 2>&1; then \
		echo "Error: docker-compose not found. Please install Docker Compose."; \
		exit 1; \
	fi
	go test -tags=e2e -v -timeout 10m -run "^TestE2E" ./...

# Run all tests including e2e
test-all: test test-e2e

# Run all checks (lint + tests)
check: lint test

# Clean build artifacts
clean:
	rm -f dns-pihole

# Build Docker image
docker-build:
	docker build -t dns-pihole:latest .

# Run Docker container (example)
docker-run:
	docker run -p 7100:7100 \
		-e PIHOLE_URL=http://pihole:80 \
		-e PIHOLE_TOKEN=your-token \
		-e HMAC_SECRET=your-secret \
		dns-pihole:latest

# Download dependencies
deps:
	go mod download
	go mod tidy

# Install golangci-lint (if not already installed)
install-lint:
	@if ! command -v golangci-lint >/dev/null 2>&1; then \
		echo "Installing golangci-lint..."; \
		curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/master/install.sh | sh -s -- -b $$(go env GOPATH)/bin v1.55.2; \
		echo "Installed to $$(go env GOPATH)/bin/golangci-lint"; \
		echo "Make sure $$(go env GOPATH)/bin is in your PATH"; \
	else \
		echo "golangci-lint is already installed"; \
	fi

# Find golangci-lint binary
GOLANGCI_LINT := $(shell command -v golangci-lint 2> /dev/null || echo "$(shell go env GOPATH)/bin/golangci-lint")

# Run linters
lint: install-lint
	@echo "Running linters..."
	@$(GOLANGCI_LINT) run

# Run linters and auto-fix issues where possible
lint-fix: install-lint
	@echo "Running linters with auto-fix..."
	@$(GOLANGCI_LINT) run --fix
