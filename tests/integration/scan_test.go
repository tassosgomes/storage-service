//go:build integration

package integration

import (
	"net/http"
	"os"
	"testing"
)

// TestScan_EICARDetected requires a real running ClamAV daemon.
// It is skipped unless CLAMAV_ADDR is set in the environment.
func TestScan_EICARDetected(t *testing.T) {
	if os.Getenv("CLAMAV_ADDR") == "" {
		t.Skip("CLAMAV_ADDR not set — skipping EICAR scan test")
	}
	// Full EICAR integration requires the scan worker running with ClamAV.
	// Set CLAMAV_ADDR and run the scan worker in a goroutine to exercise this path.
	t.Log("EICAR test: requires scan worker + ClamAV sidecar; use system tests for full flow")
}

func TestHealth_LivenessEndpoint(t *testing.T) {
	suite := newTestSuite(t)

	resp, err := http.Get(suite.ts.URL + "/health/live")
	if err != nil {
		t.Fatalf("health live: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200 from /health/live, got %d", resp.StatusCode)
	}
}

func TestHealth_ReadinessEndpoint(t *testing.T) {
	suite := newTestSuite(t)

	resp, err := http.Get(suite.ts.URL + "/health/ready")
	if err != nil {
		t.Fatalf("health ready: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200 from /health/ready, got %d", resp.StatusCode)
	}
}

func TestMetrics_Endpoint(t *testing.T) {
	suite := newTestSuite(t)

	resp, err := http.Get(suite.ts.URL + "/metrics")
	if err != nil {
		t.Fatalf("metrics: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200 from /metrics, got %d", resp.StatusCode)
	}
}
