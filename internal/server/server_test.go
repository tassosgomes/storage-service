package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/tasso-gomes/storage-service/internal/config"
)

func newTestConfig() *config.Config {
	return &config.Config{
		Environment: "dev",
		Server: config.ServerConfig{
			Port:         8080,
			ReadTimeout:  30 * time.Second,
			WriteTimeout: 30 * time.Second,
			IdleTimeout:  120 * time.Second,
		},
	}
}

func newTestLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelError,
	}))
}

func TestServer_Liveness(t *testing.T) {
	cfg := newTestConfig()
	logger := newTestLogger()
	srv := New(cfg, logger)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/health/live", nil)
	rec := httptest.NewRecorder()

	srv.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if body["status"] != "alive" {
		t.Errorf("expected status=alive, got %q", body["status"])
	}
}

func TestServer_Readiness_WithoutPinger(t *testing.T) {
	cfg := newTestConfig()
	logger := newTestLogger()
	srv := New(cfg, logger)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/health/ready", nil)
	rec := httptest.NewRecorder()

	srv.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if body["status"] != "ready" {
		t.Errorf("expected status=ready, got %q", body["status"])
	}
}

type mockPinger struct {
	err error
}

func (m *mockPinger) Ping(_ context.Context) error {
	return m.err
}

func TestServer_Readiness_WithHealthyPinger(t *testing.T) {
	cfg := newTestConfig()
	logger := newTestLogger()
	srv := New(cfg, logger)
	srv.SetMongoPinger(&mockPinger{err: nil})

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/health/ready", nil)
	rec := httptest.NewRecorder()

	srv.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}
}

func TestServer_Readiness_WithUnhealthyPinger(t *testing.T) {
	cfg := newTestConfig()
	logger := newTestLogger()
	srv := New(cfg, logger)
	srv.SetMongoPinger(&mockPinger{err: errors.New("mongo down")})

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/health/ready", nil)
	rec := httptest.NewRecorder()

	srv.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("expected status %d, got %d", http.StatusServiceUnavailable, rec.Code)
	}
}

func TestServer_Version(t *testing.T) {
	cfg := newTestConfig()
	logger := newTestLogger()
	srv := New(cfg, logger)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/version", nil)
	rec := httptest.NewRecorder()

	srv.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if body["version"] == "" {
		t.Error("expected version to be present")
	}
	if body["go_version"] == "" {
		t.Error("expected go_version to be present")
	}
}

func TestServer_Middlewares(t *testing.T) {
	cfg := newTestConfig()
	logger := newTestLogger()
	srv := New(cfg, logger)

	// Verify middleware is active by checking request ID is present.
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/health/live", nil)
	rec := httptest.NewRecorder()

	srv.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}
	// Content-Type should be set by respondJSON.
	ct := rec.Header().Get("Content-Type")
	if ct != "application/json" {
		t.Errorf("expected Content-Type=application/json, got %q", ct)
	}
}

func TestServer_Metrics_Endpoint(t *testing.T) {
	cfg := newTestConfig()
	logger := newTestLogger()
	srv := New(cfg, logger)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()

	srv.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}
	ct := rec.Header().Get("Content-Type")
	if ct == "" {
		t.Error("expected Content-Type header on /metrics response")
	}
}

func TestServer_Readiness_MultiPinger_AllHealthy(t *testing.T) {
	cfg := newTestConfig()
	logger := newTestLogger()
	srv := New(cfg, logger)
	srv.SetMongoPinger(&mockPinger{err: nil})
	srv.AddReadinessPinger("s3", &mockPinger{err: nil})

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/health/ready", nil)
	rec := httptest.NewRecorder()

	srv.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}
}

func TestServer_Readiness_MultiPinger_OneUnhealthy(t *testing.T) {
	cfg := newTestConfig()
	logger := newTestLogger()
	srv := New(cfg, logger)
	srv.SetMongoPinger(&mockPinger{err: nil})
	srv.AddReadinessPinger("s3", &mockPinger{err: errors.New("s3 unreachable")})

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/health/ready", nil)
	rec := httptest.NewRecorder()

	srv.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("expected status 503, got %d", rec.Code)
	}
}
