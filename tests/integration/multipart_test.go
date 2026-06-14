//go:build integration

package integration

import (
	"io"
	"net/http"
	"testing"
)

// initiateMultipart sends a POST to /api/v1/files/multipart and returns parsed body.
func initiateMultipart(t *testing.T, suite *testSuite, tenantID string) map[string]any {
	t.Helper()

	body := map[string]any{
		"original_name": "big-file.mp4",
		"content_type":  "video/mp4",
		"total_parts":   int(2),
		"part_size":     int(5 * 1024 * 1024), // 5 MB
	}

	resp := suite.do(t, http.MethodPost, "/api/v1/files/multipart", tenantID, "storage:read storage:write", jsonBody(body), "application/json")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("initiate: expected 201, got %d: %s", resp.StatusCode, raw)
	}

	var result map[string]any
	mustDecodeJSON(t, resp.Body, &result)
	return result
}

func TestMultipart_InitiateReturnsSessionAndURLs(t *testing.T) {
	suite := newTestSuite(t)

	result := initiateMultipart(t, suite, "tenant-mp")

	if result["sessionId"] == "" {
		t.Error("expected non-empty sessionId")
	}
	if result["uploadId"] == "" {
		t.Error("expected non-empty uploadId")
	}
	urls, ok := result["presignedUrls"].([]any)
	if !ok || len(urls) != 2 {
		t.Errorf("expected 2 presignedUrls, got %v", result["presignedUrls"])
	}
}

func TestMultipart_AbortReturns204(t *testing.T) {
	suite := newTestSuite(t)

	initiated := initiateMultipart(t, suite, "tenant-mp-abort")
	sessionID, ok := initiated["sessionId"].(string)
	if !ok || sessionID == "" {
		t.Fatal("expected sessionId from initiate")
	}

	resp := suite.do(t, http.MethodDelete, "/api/v1/files/multipart/"+sessionID, "tenant-mp-abort", "storage:read storage:write", nil, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("abort: expected 204, got %d: %s", resp.StatusCode, body)
	}
}
