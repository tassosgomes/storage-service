.PHONY: build test lint fmt run clean deps help

# Variables
BINARY_NAME=storage-service
BUILD_DIR=bin
GO=go

# Build the application
build:
	$(GO) build -ldflags "-X github.com/tasso-gomes/storage-service/pkg/version.Version=$$(git describe --tags --always --dirty 2>/dev/null || echo dev) \
		-X github.com/tasso-gomes/storage-service/pkg/version.GitCommit=$$(git rev-parse HEAD 2>/dev/null || echo none) \
		-X github.com/tasso-gomes/storage-service/pkg/version.BuildTime=$$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
		-o $(BUILD_DIR)/$(BINARY_NAME) ./cmd/server

# Run tests
test:
	$(GO) test -v -race -coverprofile=coverage.out ./...

# Run tests with coverage report
test-coverage: test
	$(GO) tool cover -html=coverage.out -o coverage.html

# Run linters
lint:
	golangci-lint run ./...

# Format code
fmt:
	$(GO) fmt ./...

# Run the application
run:
	$(GO) run ./cmd/server

# Clean build artifacts
clean:
	rm -rf $(BUILD_DIR)
	rm -f coverage.out coverage.html

# Install dependencies
deps:
	$(GO) mod download
	$(GO) mod tidy

# Build for Linux
build-linux:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -ldflags "-X github.com/tasso-gomes/storage-service/pkg/version.Version=$$(git describe --tags --always --dirty 2>/dev/null || echo dev) \
		-X github.com/tasso-gomes/storage-service/pkg/version.GitCommit=$$(git rev-parse HEAD 2>/dev/null || echo none) \
		-X github.com/tasso-gomes/storage-service/pkg/version.BuildTime=$$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
		-o $(BUILD_DIR)/$(BINARY_NAME)-linux-amd64 ./cmd/server

# Help
help:
	@echo "Available targets:"
	@echo "  build        - Build the application"
	@echo "  test         - Run tests with race detector"
	@echo "  test-coverage- Run tests with coverage report"
	@echo "  lint         - Run golangci-lint"
	@echo "  fmt          - Format code"
	@echo "  run          - Run the application"
	@echo "  clean        - Clean build artifacts"
	@echo "  deps         - Download and tidy dependencies"
	@echo "  build-linux  - Build for Linux amd64"
	@echo "  help         - Show this help"
