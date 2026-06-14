//go:build integration

package integration

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"testing"
)

// uploadFile uploads a file to the server and returns the parsed JSON body.
func uploadFile(t *testing.T, suite *testSuite, tenantID, filename, content string) map[string]any {
	t.Helper()

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := fmt.Fprint(fw, content); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	mw.Close()

	resp := suite.do(t, http.MethodPost, "/api/v1/files", tenantID, "storage:read storage:write", &buf, mw.FormDataContentType())
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 201, got %d: %s", resp.StatusCode, body)
	}

	var result map[string]any
	mustDecodeJSON(t, resp.Body, &result)
	return result
}

func TestUpload_Simple(t *testing.T) {
	suite := newTestSuite(t)

	result := uploadFile(t, suite, "tenant-001", "hello.txt", "hello integration world")

	if result["id"] == "" {
		t.Error("expected non-empty id in upload response")
	}
	if result["tenantId"] != "tenant-001" {
		t.Errorf("tenantId = %v, want tenant-001", result["tenantId"])
	}
	if result["originalName"] != "hello.txt" {
		t.Errorf("originalName = %v, want hello.txt", result["originalName"])
	}
	if result["status"] != "pending_scan" {
		t.Errorf("status = %v, want pending_scan", result["status"])
	}
}

func TestUpload_MetadataGetByID(t *testing.T) {
	suite := newTestSuite(t)

	uploaded := uploadFile(t, suite, "tenant-001", "meta.pdf", "PDF content")
	fileID, ok := uploaded["id"].(string)
	if !ok || fileID == "" {
		t.Fatal("expected string id in upload response")
	}

	// GET /api/v1/files/{id}
	resp := suite.do(t, http.MethodGet, "/api/v1/files/"+fileID, "tenant-001", "storage:read", nil, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
	}

	var meta map[string]any
	mustDecodeJSON(t, resp.Body, &meta)
	if meta["id"] != fileID {
		t.Errorf("id = %v, want %v", meta["id"], fileID)
	}
}

func TestUpload_MetadataList(t *testing.T) {
	suite := newTestSuite(t)

	uploadFile(t, suite, "tenant-list", "file1.txt", "content1")
	uploadFile(t, suite, "tenant-list", "file2.txt", "content2")

	resp := suite.do(t, http.MethodGet, "/api/v1/files", "tenant-list", "storage:read", nil, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
	}

	var result map[string]any
	mustDecodeJSON(t, resp.Body, &result)

	files, ok := result["files"].([]any)
	if !ok {
		t.Fatal("expected files array in response")
	}
	if len(files) < 2 {
		t.Errorf("expected at least 2 files, got %d", len(files))
	}
}

func TestUpload_WrongTenant_GetReturns404(t *testing.T) {
	suite := newTestSuite(t)

	uploaded := uploadFile(t, suite, "tenant-A", "secret.txt", "secret data")
	fileID := uploaded["id"].(string)

	// Try to access with a different tenant
	resp := suite.do(t, http.MethodGet, "/api/v1/files/"+fileID, "tenant-B", "storage:read", nil, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 for cross-tenant access, got %d", resp.StatusCode)
	}
}
