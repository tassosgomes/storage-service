// Package observability provides Prometheus metrics, OTel tracing setup,
// and structured logging utilities for the Storage Service.
package observability

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Metrics holds all registered Prometheus metrics for the Storage Service.
type Metrics struct {
	RequestTotal     *prometheus.CounterVec
	S3OperationTotal *prometheus.CounterVec
	ScanTotal        *prometheus.CounterVec
	FileSizeBytes    *prometheus.HistogramVec
	ScanDurationSecs *prometheus.HistogramVec
}

// NewMetrics registers and returns all Prometheus metrics.
// All metrics are registered in the provided registerer (use prometheus.DefaultRegisterer in production).
func NewMetrics(reg prometheus.Registerer) *Metrics {
	factory := promauto.With(reg)

	return &Metrics{
		RequestTotal: factory.NewCounterVec(prometheus.CounterOpts{
			Name: "storage_request_total",
			Help: "Total number of HTTP requests processed by the Storage Service.",
		}, []string{"method", "path", "status"}),

		S3OperationTotal: factory.NewCounterVec(prometheus.CounterOpts{
			Name: "storage_s3_operation_total",
			Help: "Total number of S3 operations.",
		}, []string{"operation", "bucket", "status"}),

		ScanTotal: factory.NewCounterVec(prometheus.CounterOpts{
			Name: "storage_scan_total",
			Help: "Total number of antivirus scans by result status.",
		}, []string{"status"}),

		FileSizeBytes: factory.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "storage_file_size_bytes",
			Help:    "File size distribution by operation.",
			Buckets: prometheus.ExponentialBuckets(1024, 4, 10), // 1KB to ~1GB
		}, []string{"operation"}),

		ScanDurationSecs: factory.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "storage_scan_duration_seconds",
			Help:    "Duration of antivirus scan operations.",
			Buckets: prometheus.DefBuckets,
		}, []string{}),
	}
}
