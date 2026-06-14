package observability

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

const tracerName = "github.com/tasso-gomes/storage-service"

// MetricsMiddleware returns an HTTP middleware that records Prometheus metrics
// and OTel trace IDs in the request log context.
func MetricsMiddleware(m *Metrics) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()

			// Start OTel span for W3C Trace Context propagation.
			tracer := otel.Tracer(tracerName)
			spanName := r.Method + " " + r.URL.Path
			ctx, span := tracer.Start(ctx, spanName,
				trace.WithSpanKind(trace.SpanKindServer),
			)
			defer span.End()

			r = r.WithContext(ctx)

			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			start := time.Now()

			next.ServeHTTP(ww, r)

			status := ww.Status()
			if status == 0 {
				status = http.StatusOK
			}

			// Resolve the chi route pattern after the handler ran.
			routePattern := chi.RouteContext(r.Context()).RoutePattern()
			if routePattern == "" {
				routePattern = r.URL.Path
			}

			span.SetAttributes(
				attribute.Int("http.status_code", status),
				attribute.String("http.route", routePattern),
			)

			m.RequestTotal.WithLabelValues(r.Method, routePattern, strconv.Itoa(status)).Inc()

			_ = time.Since(start) // available for future histogram if needed
		})
	}
}
