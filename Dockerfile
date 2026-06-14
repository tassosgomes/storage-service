# Build stage
FROM golang:1.25-alpine AS builder

RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /build

# Copy go mod files first for better layer caching
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build the binary
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -ldflags="-w -s \
        -X github.com/tasso-gomes/storage-service/pkg/version.Version=$(git describe --tags --always --dirty 2>/dev/null || echo dev) \
        -X github.com/tasso-gomes/storage-service/pkg/version.GitCommit=$(git rev-parse HEAD 2>/dev/null || echo none) \
        -X github.com/tasso-gomes/storage-service/pkg/version.BuildTime=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
    -o bin/storage-service \
    ./cmd/server

# Runtime stage
FROM alpine:3.21

# Install ca-certificates for HTTPS and tzdata for timezone support
RUN apk add --no-cache ca-certificates tzdata curl netcat-openbsd python3

# Create non-root user
RUN addgroup -g 1000 appgroup && \
    adduser -u 1000 -G appgroup -s /bin/sh -D appuser

WORKDIR /app

# Copy binary from builder
COPY --from=builder /build/bin/storage-service /app/storage-service

# Copy entrypoint script
COPY scripts/docker-entrypoint.sh /app/docker-entrypoint.sh
RUN chmod +x /app/docker-entrypoint.sh

# Set ownership
RUN chown -R appuser:appgroup /app

# Switch to non-root user
USER appuser:appgroup

# Expose application port
EXPOSE 8080

# Health check
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD curl -f http://localhost:8080/health/live || exit 1

ENTRYPOINT ["/app/docker-entrypoint.sh"]
CMD ["/app/storage-service"]
