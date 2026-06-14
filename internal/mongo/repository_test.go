//go:build integration

package mongo

import (
	"context"
	"testing"
	"time"

	"github.com/tasso-gomes/storage-service/internal/domain"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestBaseRepository_InsertAndFindByID(t *testing.T) {
	client := setupTestMongo(t)
	ctx := context.Background()
	if err := BootstrapDatabase(ctx, client); err != nil {
		t.Fatalf("bootstrap failed: %v", err)
	}

	repo := NewBaseRepository[domain.File](client.Database(), "files")
	f := &domain.File{
		ID:        "file-001",
		TenantID:  "tenant-a",
		ObjectKey: "01/file-001.pdf",
		Bucket:    "bucket-a",
		Status:    domain.FileStatusPendingScan,
		CreatedAt: time.Now().UTC(),
	}

	if err := repo.Insert(ctx, f); err != nil {
		t.Fatalf("Insert() failed: %v", err)
	}

	found, err := repo.FindByID(ctx, f.ID)
	if err != nil {
		t.Fatalf("FindByID() failed: %v", err)
	}
	if found == nil {
		t.Fatal("FindByID() returned nil")
	}
	if found.ID != f.ID {
		t.Errorf("expected ID=%s, got %s", f.ID, found.ID)
	}
}

func TestBaseRepository_Find(t *testing.T) {
	client := setupTestMongo(t)
	ctx := context.Background()
	if err := BootstrapDatabase(ctx, client); err != nil {
		t.Fatalf("bootstrap failed: %v", err)
	}

	repo := NewBaseRepository[domain.File](client.Database(), "files")
	for _, id := range []string{"file-002", "file-003"} {
		f := &domain.File{
			ID:        id,
			TenantID:  "tenant-b",
			ObjectKey: "01/" + id + ".pdf",
			Bucket:    "bucket-b",
			Status:    domain.FileStatusPendingScan,
			CreatedAt: time.Now().UTC(),
		}
		if err := repo.Insert(ctx, f); err != nil {
			t.Fatalf("Insert() failed: %v", err)
		}
	}

	results, err := repo.Find(ctx, bson.M{"tenant_id": "tenant-b"})
	if err != nil {
		t.Fatalf("Find() failed: %v", err)
	}
	if len(results) != 2 {
		t.Errorf("expected 2 results, got %d", len(results))
	}
}

func TestBaseRepository_ListPaginated(t *testing.T) {
	client := setupTestMongo(t)
	ctx := context.Background()
	if err := BootstrapDatabase(ctx, client); err != nil {
		t.Fatalf("bootstrap failed: %v", err)
	}

	repo := NewBaseRepository[domain.File](client.Database(), "files")
	for i := 0; i < 5; i++ {
		f := &domain.File{
			ID:        "file-pag-" + string(rune('a'+i)),
			TenantID:  "tenant-pag",
			ObjectKey: "01/file-pag-" + string(rune('a'+i)) + ".pdf",
			Bucket:    "bucket-pag",
			Status:    domain.FileStatusPendingScan,
			CreatedAt: time.Now().UTC(),
		}
		if err := repo.Insert(ctx, f); err != nil {
			t.Fatalf("Insert() failed: %v", err)
		}
	}

	results, err := repo.ListPaginated(ctx, bson.M{"tenant_id": "tenant-pag"}, 0, 2)
	if err != nil {
		t.Fatalf("ListPaginated() failed: %v", err)
	}
	if len(results) != 2 {
		t.Errorf("expected 2 results, got %d", len(results))
	}
}

func TestBaseRepository_UpdateAndDelete(t *testing.T) {
	client := setupTestMongo(t)
	ctx := context.Background()
	if err := BootstrapDatabase(ctx, client); err != nil {
		t.Fatalf("bootstrap failed: %v", err)
	}

	repo := NewBaseRepository[domain.File](client.Database(), "files")
	f := &domain.File{
		ID:        "file-004",
		TenantID:  "tenant-c",
		ObjectKey: "01/file-004.pdf",
		Bucket:    "bucket-c",
		Status:    domain.FileStatusPendingScan,
		CreatedAt: time.Now().UTC(),
	}
	if err := repo.Insert(ctx, f); err != nil {
		t.Fatalf("Insert() failed: %v", err)
	}

	f.Status = domain.FileStatusClean
	if err := repo.Update(ctx, f.ID, f); err != nil {
		t.Fatalf("Update() failed: %v", err)
	}

	found, err := repo.FindByID(ctx, f.ID)
	if err != nil {
		t.Fatalf("FindByID() failed: %v", err)
	}
	if found.Status != domain.FileStatusClean {
		t.Errorf("expected status=%s, got %s", domain.FileStatusClean, found.Status)
	}

	if err := repo.Delete(ctx, f.ID); err != nil {
		t.Fatalf("Delete() failed: %v", err)
	}

	found, err = repo.FindByID(ctx, f.ID)
	if err != nil {
		t.Fatalf("FindByID() after delete failed: %v", err)
	}
	if found != nil {
		t.Error("expected FindByID() to return nil after delete")
	}
}

func TestBaseRepository_UpdateFields(t *testing.T) {
	client := setupTestMongo(t)
	ctx := context.Background()
	if err := BootstrapDatabase(ctx, client); err != nil {
		t.Fatalf("bootstrap failed: %v", err)
	}

	repo := NewBaseRepository[domain.File](client.Database(), "files")
	f := &domain.File{
		ID:        "file-005",
		TenantID:  "tenant-d",
		ObjectKey: "01/file-005.pdf",
		Bucket:    "bucket-d",
		Status:    domain.FileStatusPendingScan,
		CreatedAt: time.Now().UTC(),
	}
	if err := repo.Insert(ctx, f); err != nil {
		t.Fatalf("Insert() failed: %v", err)
	}

	if err := repo.UpdateFields(ctx, f.ID, bson.M{"status": domain.FileStatusClean, "scan_details": "ok"}); err != nil {
		t.Fatalf("UpdateFields() failed: %v", err)
	}

	found, err := repo.FindByID(ctx, f.ID)
	if err != nil {
		t.Fatalf("FindByID() failed: %v", err)
	}
	if found.Status != domain.FileStatusClean {
		t.Errorf("expected status=%s, got %s", domain.FileStatusClean, found.Status)
	}
	if found.ScanDetails != "ok" {
		t.Errorf("expected scan_details=ok, got %s", found.ScanDetails)
	}
}
