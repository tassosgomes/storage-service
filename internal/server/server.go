// Package server provides the HTTP server setup, routing, middlewares
// and health check endpoints for the Storage Service.
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel/trace"

	"github.com/tasso-gomes/storage-service/internal/config"
	"github.com/tasso-gomes/storage-service/internal/observability"
	"github.com/tasso-gomes/storage-service/pkg/version"
)

// Pinger is an interface for health-checking external dependencies.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Server wraps the HTTP server and dependencies.
type Server struct {
	cfg      *config.Config
	logger   *slog.Logger
	router   chi.Router
	http     *http.Server
	metrics  *observability.Metrics
	registry *prometheus.Registry
	pingers  map[string]Pinger
}

// New creates a new Server instance with configured routes and middlewares.
func New(cfg *config.Config, logger *slog.Logger) *Server {
	r := chi.NewRouter()

	// Use a dedicated per-server registry so multiple instances (e.g. in tests)
	// don't conflict on the process-global prometheus.DefaultRegisterer.
	reg := prometheus.NewRegistry()
	m := observability.NewMetrics(reg)

	s := &Server{
		cfg:      cfg,
		logger:   logger,
		router:   r,
		metrics:  m,
		registry: reg,
		pingers:  make(map[string]Pinger),
	}

	s.setupMiddlewares()
	s.setupRoutes()

	s.http = &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:      r,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
	}

	return s
}

// SetMongoPinger registers the MongoDB pinger for readiness checks.
func (s *Server) SetMongoPinger(p Pinger) {
	s.pingers["mongodb"] = p
}

// AddReadinessPinger registers an additional dependency pinger for the readiness check.
func (s *Server) AddReadinessPinger(name string, p Pinger) {
	s.pingers[name] = p
}

// Metrics returns the Prometheus metrics registry for use by service layers.
func (s *Server) Metrics() *observability.Metrics {
	return s.metrics
}

func (s *Server) setupMiddlewares() {
	s.router.Use(middleware.RequestID)
	s.router.Use(middleware.Recoverer)
	s.router.Use(middleware.Timeout(60 * time.Second))
	s.router.Use(observability.MetricsMiddleware(s.metrics))
	s.router.Use(requestLogger(s.logger))
}

func (s *Server) setupRoutes() {
	s.router.Handle("/metrics", promhttp.HandlerFor(s.registry, promhttp.HandlerOpts{}))
	s.router.Get("/health/live", s.handleLiveness)
	s.router.Get("/health/ready", s.handleReadiness)
	s.router.Get("/version", s.handleVersion)
}

// RegisterFileRoutes mounts the file API routes under /api/v1 with the
// provided authentication middleware and file and download handlers.
func (s *Server) RegisterFileRoutes(authMW func(http.Handler) http.Handler, fh fileHandler, dh downloadHandler) {
	s.router.Group(func(r chi.Router) {
		r.Use(authMW)
		r.Post("/api/v1/files", fh.HandleUpload)
		r.Get("/api/v1/files/{id}/download", dh.HandleDownload)
	})
}

// fileHandler abstracts the upload HTTP handler for router registration.
type fileHandler interface {
	HandleUpload(w http.ResponseWriter, r *http.Request)
}

// downloadHandler abstracts the download HTTP handler for router registration.
type downloadHandler interface {
	HandleDownload(w http.ResponseWriter, r *http.Request)
}

// RegisterMultipartRoutes mounts the multipart upload routes under /api/v1.
func (s *Server) RegisterMultipartRoutes(authMW func(http.Handler) http.Handler, h multipartHandler) {
	s.router.Group(func(r chi.Router) {
		r.Use(authMW)
		r.Post("/api/v1/files/multipart", h.HandleInitiate)
		r.Post("/api/v1/files/multipart/{id}/complete", h.HandleComplete)
		r.Delete("/api/v1/files/multipart/{id}", h.HandleAbort)
	})
}

// multipartHandler abstracts the multipart upload HTTP handler for router registration.
type multipartHandler interface {
	HandleInitiate(w http.ResponseWriter, r *http.Request)
	HandleComplete(w http.ResponseWriter, r *http.Request)
	HandleAbort(w http.ResponseWriter, r *http.Request)
}

// RegisterMetadataRoutes mounts the file metadata query routes under /api/v1.
func (s *Server) RegisterMetadataRoutes(authMW func(http.Handler) http.Handler, h metadataHandler) {
	s.router.Group(func(r chi.Router) {
		r.Use(authMW)
		r.Get("/api/v1/files", h.HandleList)
		r.Get("/api/v1/files/{id}", h.HandleGetByID)
	})
}

// metadataHandler abstracts the metadata HTTP handler for router registration.
type metadataHandler interface {
	HandleGetByID(w http.ResponseWriter, r *http.Request)
	HandleList(w http.ResponseWriter, r *http.Request)
}

// RegisterDeleteRoute mounts the file deletion route under /api/v1.
func (s *Server) RegisterDeleteRoute(authMW func(http.Handler) http.Handler, h deleteRouteHandler) {
	s.router.Group(func(r chi.Router) {
		r.Use(authMW)
		r.Delete("/api/v1/files/{id}", h.HandleDelete)
	})
}

// deleteRouteHandler abstracts the delete HTTP handler for router registration.
type deleteRouteHandler interface {
	HandleDelete(w http.ResponseWriter, r *http.Request)
}

// Handler returns the underlying HTTP handler (the chi router).
// Useful for integration tests that wrap the handler with httptest.Server.
func (s *Server) Handler() http.Handler {
	return s.router
}

// Start begins listening for HTTP requests.
func (s *Server) Start() error {
	s.logger.Info("starting http server", slog.String("addr", s.http.Addr))
	if err := s.http.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("server listen: %w", err)
	}
	return nil
}

// Shutdown gracefully shuts down the HTTP server.
func (s *Server) Shutdown(ctx context.Context) error {
	s.logger.Info("shutting down http server")
	if err := s.http.Shutdown(ctx); err != nil {
		return fmt.Errorf("server shutdown: %w", err)
	}
	s.logger.Info("http server stopped")
	return nil
}

func (s *Server) handleLiveness(w http.ResponseWriter, _ *http.Request) {
	respondJSON(w, http.StatusOK, map[string]string{"status": "alive"})
}

func (s *Server) handleReadiness(w http.ResponseWriter, r *http.Request) {
	checks := make(map[string]string)
	allOK := true

	for name, p := range s.pingers {
		if err := p.Ping(r.Context()); err != nil {
			s.logger.Warn("readiness check failed",
				slog.String("component", name), slog.String("error", err.Error()))
			checks[name] = "unreachable"
			allOK = false
		} else {
			checks[name] = "ok"
		}
	}

	if !allOK {
		type notReadyResp struct {
			Status string            `json:"status"`
			Checks map[string]string `json:"checks"`
		}
		respondJSON(w, http.StatusServiceUnavailable, notReadyResp{Status: "not ready", Checks: checks})
		return
	}
	respondJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (s *Server) handleVersion(w http.ResponseWriter, _ *http.Request) {
	respondJSON(w, http.StatusOK, version.Info())
}

func respondJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func requestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

			defer func() {
				spanCtx := traceFromContext(r.Context())
				logger.Info("http request",
					slog.String("method", r.Method),
					slog.String("path", r.URL.Path),
					slog.Int("status", ww.Status()),
					slog.Int("bytes", ww.BytesWritten()),
					slog.Int64("duration_ms", time.Since(start).Milliseconds()),
					slog.String("request_id", middleware.GetReqID(r.Context())),
					slog.String("trace_id", spanCtx.traceID),
					slog.String("span_id", spanCtx.spanID),
				)
			}()

			next.ServeHTTP(ww, r)
		})
	}
}

type spanInfo struct {
	traceID string
	spanID  string
}

func traceFromContext(ctx context.Context) spanInfo {
	span := trace.SpanFromContext(ctx)
	if !span.IsRecording() {
		return spanInfo{}
	}
	sc := span.SpanContext()
	return spanInfo{
		traceID: sc.TraceID().String(),
		spanID:  sc.SpanID().String(),
	}
}
