//go:build integration

package integration

import (
	"net/http"
	"testing"
)

// TestTenantIsolation_ListOnlyOwnFiles verifies that tenant B cannot see tenant A's files.
func TestTenantIsolation_ListOnlyOwnFiles(t *testing.T) {
	suite := newTestSuite(t)

	// Upload for tenant-A.
	uploadFile(t, suite, "tenant-A", "a-file.txt", "tenant a content")
	uploadFile(t, suite, "tenant-A", "a-file2.txt", "tenant a content 2")

	// Upload for tenant-B.
	uploadFile(t, suite, "tenant-B", "b-file.txt", "tenant b content")

	// List for tenant-B: should see only 1 file.
	resp := suite.do(t, http.MethodGet, "/api/v1/files", "tenant-B", "storage:read", nil, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var result map[string]any
	mustDecodeJSON(t, resp.Body, &result)

	files, ok := result["files"].([]any)
	if !ok {
		t.Fatal("expected files array")
	}
	if len(files) != 1 {
		t.Errorf("tenant-B should see 1 file, got %d", len(files))
	}
}

// TestTenantIsolation_DeleteOtherTenantReturns404 verifies that tenant B cannot delete tenant A's file.
func TestTenantIsolation_DeleteOtherTenantReturns404(t *testing.T) {
	suite := newTestSuite(t)

	uploaded := uploadFile(t, suite, "tenant-A", "sensitive.txt", "sensitive")
	fileID := uploaded["id"].(string)

	resp := suite.do(t, http.MethodDelete, "/api/v1/files/"+fileID, "tenant-B", "storage:read storage:write storage:delete", nil, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404, got %d", resp.StatusCode)
	}
}
