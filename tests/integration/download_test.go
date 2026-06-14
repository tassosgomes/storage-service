//go:build integration

package integration

import (
	"io"
	"net/http"
	"testing"
)

func TestDownload_PendingScanReturns409(t *testing.T) {
	suite := newTestSuite(t)

	uploaded := uploadFile(t, suite, "tenant-dl", "doc.pdf", "document content")
	fileID := uploaded["id"].(string)

	// Download should be rejected because file is still pending_scan.
	resp := suite.do(t, http.MethodGet, "/api/v1/files/"+fileID+"/download", "tenant-dl", "storage:read", nil, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusConflict {
		body, _ := io.ReadAll(resp.Body)
		t.Errorf("expected 409 for pending_scan, got %d: %s", resp.StatusCode, body)
	}
}

func TestDownload_UnknownFileReturns404(t *testing.T) {
	suite := newTestSuite(t)

	resp := suite.do(t, http.MethodGet, "/api/v1/files/nonexistentid/download", "tenant-dl", "storage:read", nil, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404, got %d", resp.StatusCode)
	}
}

func TestDownload_WrongTenantReturns404(t *testing.T) {
	suite := newTestSuite(t)

	uploaded := uploadFile(t, suite, "tenant-A", "doc.pdf", "content")
	fileID := uploaded["id"].(string)

	resp := suite.do(t, http.MethodGet, "/api/v1/files/"+fileID+"/download", "tenant-B", "storage:read", nil, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 for cross-tenant download, got %d", resp.StatusCode)
	}
}
