//go:build integration

package integration

import (
	"io"
	"net/http"
	"testing"
)

func TestDelete_RemovesFileAndReturns204(t *testing.T) {
	suite := newTestSuite(t)

	uploaded := uploadFile(t, suite, "tenant-del", "to-delete.txt", "bye bye")
	fileID := uploaded["id"].(string)

	// Delete the file.
	resp := suite.do(t, http.MethodDelete, "/api/v1/files/"+fileID, "tenant-del", "storage:read storage:write storage:delete", nil, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 204, got %d: %s", resp.StatusCode, body)
	}

	// Verify file metadata is gone.
	getResp := suite.do(t, http.MethodGet, "/api/v1/files/"+fileID, "tenant-del", "storage:read", nil, "")
	defer getResp.Body.Close()

	if getResp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 after deletion, got %d", getResp.StatusCode)
	}
}

func TestDelete_NoScopeReturns403(t *testing.T) {
	suite := newTestSuite(t)

	uploaded := uploadFile(t, suite, "tenant-del", "protected.txt", "no delete")
	fileID := uploaded["id"].(string)

	// Attempt delete without storage:delete scope.
	resp := suite.do(t, http.MethodDelete, "/api/v1/files/"+fileID, "tenant-del", "storage:read storage:write", nil, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("expected 403 without delete scope, got %d", resp.StatusCode)
	}
}

func TestDelete_WrongTenantReturns404(t *testing.T) {
	suite := newTestSuite(t)

	uploaded := uploadFile(t, suite, "tenant-A", "mine.txt", "owner content")
	fileID := uploaded["id"].(string)

	resp := suite.do(t, http.MethodDelete, "/api/v1/files/"+fileID, "tenant-B", "storage:read storage:write storage:delete", nil, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 for cross-tenant delete, got %d", resp.StatusCode)
	}
}
