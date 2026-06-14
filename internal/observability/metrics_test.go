package observability

import (
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestNewMetrics_RegistersAllCounters(t *testing.T) {
	reg := prometheus.NewRegistry()
	m := NewMetrics(reg)

	m.RequestTotal.WithLabelValues("GET", "/api/v1/files", "200").Inc()
	m.S3OperationTotal.WithLabelValues("put", "test-bucket", "ok").Inc()
	m.ScanTotal.WithLabelValues("clean").Inc()

	count, err := testutil.GatherAndCount(reg)
	if err != nil {
		t.Fatalf("GatherAndCount: %v", err)
	}
	if count == 0 {
		t.Error("expected metrics to be registered")
	}
}

func TestNewMetrics_RequestTotal(t *testing.T) {
	reg := prometheus.NewRegistry()
	m := NewMetrics(reg)

	m.RequestTotal.WithLabelValues("POST", "/api/v1/files", "201").Inc()
	m.RequestTotal.WithLabelValues("POST", "/api/v1/files", "201").Inc()

	out, err := testutil.GatherAndLint(reg)
	if err != nil {
		t.Fatalf("lint error: %v", err)
	}
	if len(out) > 0 {
		t.Errorf("lint problems: %v", out)
	}

	gathered, err := reg.Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}

	for _, mf := range gathered {
		if strings.HasSuffix(mf.GetName(), "request_total") {
			for _, m := range mf.GetMetric() {
				if m.GetCounter().GetValue() == 2 {
					return
				}
			}
		}
	}
	t.Error("expected counter value 2 for storage_request_total")
}

func TestNewMetrics_ScanHistogram(t *testing.T) {
	reg := prometheus.NewRegistry()
	m := NewMetrics(reg)

	m.ScanDurationSecs.WithLabelValues().Observe(0.5)
	m.ScanDurationSecs.WithLabelValues().Observe(1.2)

	gathered, err := reg.Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}

	for _, mf := range gathered {
		if strings.HasSuffix(mf.GetName(), "scan_duration_seconds") {
			h := mf.GetMetric()[0].GetHistogram()
			if h.GetSampleCount() != 2 {
				t.Errorf("expected 2 observations, got %d", h.GetSampleCount())
			}
			return
		}
	}
	t.Error("scan_duration_seconds not found in gathered metrics")
}
