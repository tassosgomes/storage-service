package storage

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// mockS3API records calls and returns preconfigured responses.
type mockS3API struct {
	putObjectFn             func(ctx context.Context, params *s3.PutObjectInput, optFns ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	getObjectFn             func(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	deleteObjectFn          func(ctx context.Context, params *s3.DeleteObjectInput, optFns ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
	headObjectFn            func(ctx context.Context, params *s3.HeadObjectInput, optFns ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
	createMultipartUploadFn func(ctx context.Context, params *s3.CreateMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.CreateMultipartUploadOutput, error)
	completeMultipartFn     func(ctx context.Context, params *s3.CompleteMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.CompleteMultipartUploadOutput, error)
	abortMultipartFn        func(ctx context.Context, params *s3.AbortMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.AbortMultipartUploadOutput, error)
}

func (m *mockS3API) PutObject(ctx context.Context, p *s3.PutObjectInput, o ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	return m.putObjectFn(ctx, p, o...)
}
func (m *mockS3API) GetObject(ctx context.Context, p *s3.GetObjectInput, o ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	if m.getObjectFn != nil {
		return m.getObjectFn(ctx, p, o...)
	}
	return &s3.GetObjectOutput{Body: io.NopCloser(strings.NewReader(""))}, nil
}
func (m *mockS3API) DeleteObject(ctx context.Context, p *s3.DeleteObjectInput, o ...func(*s3.Options)) (*s3.DeleteObjectOutput, error) {
	return m.deleteObjectFn(ctx, p, o...)
}
func (m *mockS3API) HeadObject(ctx context.Context, p *s3.HeadObjectInput, o ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	return m.headObjectFn(ctx, p, o...)
}
func (m *mockS3API) CreateMultipartUpload(ctx context.Context, p *s3.CreateMultipartUploadInput, o ...func(*s3.Options)) (*s3.CreateMultipartUploadOutput, error) {
	return m.createMultipartUploadFn(ctx, p, o...)
}
func (m *mockS3API) CompleteMultipartUpload(ctx context.Context, p *s3.CompleteMultipartUploadInput, o ...func(*s3.Options)) (*s3.CompleteMultipartUploadOutput, error) {
	return m.completeMultipartFn(ctx, p, o...)
}
func (m *mockS3API) AbortMultipartUpload(ctx context.Context, p *s3.AbortMultipartUploadInput, o ...func(*s3.Options)) (*s3.AbortMultipartUploadOutput, error) {
	return m.abortMultipartFn(ctx, p, o...)
}

// mockPresignAPI records calls and returns preconfigured responses.
type mockPresignAPI struct {
	presignGetFn        func(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.PresignOptions)) (*presignedHTTPRequest, error)
	presignUploadPartFn func(ctx context.Context, params *s3.UploadPartInput, optFns ...func(*s3.PresignOptions)) (*presignedHTTPRequest, error)
}

func (m *mockPresignAPI) PresignGetObject(ctx context.Context, p *s3.GetObjectInput, o ...func(*s3.PresignOptions)) (*presignedHTTPRequest, error) {
	return m.presignGetFn(ctx, p, o...)
}
func (m *mockPresignAPI) PresignUploadPart(ctx context.Context, p *s3.UploadPartInput, o ...func(*s3.PresignOptions)) (*presignedHTTPRequest, error) {
	return m.presignUploadPartFn(ctx, p, o...)
}

func ptr[T any](v T) *T { return &v }

func newTestClient(api s3API, presign s3PresignAPI) *Client {
	return newClientFromAPI(api, presign, "test-bucket", slog.Default())
}

// --- PutObject ---

func TestClientPutObject(t *testing.T) {
	var capturedInput *s3.PutObjectInput
	mock := &mockS3API{
		putObjectFn: func(_ context.Context, p *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
			capturedInput = p
			return &s3.PutObjectOutput{}, nil
		},
	}
	c := newTestClient(mock, nil)

	body := strings.NewReader("hello")
	err := c.PutObject(context.Background(), "ab/ABCDEFG.pdf", body, 5, "application/pdf", "hello.pdf")
	if err != nil {
		t.Fatalf("PutObject: unexpected error: %v", err)
	}

	if *capturedInput.Bucket != "test-bucket" {
		t.Errorf("Bucket = %q, want test-bucket", *capturedInput.Bucket)
	}
	if *capturedInput.Key != "ab/ABCDEFG.pdf" {
		t.Errorf("Key = %q", *capturedInput.Key)
	}
	if *capturedInput.ContentType != "application/pdf" {
		t.Errorf("ContentType = %q", *capturedInput.ContentType)
	}
	if capturedInput.ContentDisposition == nil || !strings.Contains(*capturedInput.ContentDisposition, "hello.pdf") {
		t.Errorf("ContentDisposition = %v, want to contain filename", capturedInput.ContentDisposition)
	}
}

func TestClientPutObjectError(t *testing.T) {
	mock := &mockS3API{
		putObjectFn: func(_ context.Context, _ *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
			return nil, errors.New("s3 unavailable")
		},
	}
	c := newTestClient(mock, nil)
	err := c.PutObject(context.Background(), "ab/X.pdf", strings.NewReader(""), 0, "application/pdf", "x.pdf")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- DeleteObject ---

func TestClientDeleteObject(t *testing.T) {
	var capturedKey string
	mock := &mockS3API{
		deleteObjectFn: func(_ context.Context, p *s3.DeleteObjectInput, _ ...func(*s3.Options)) (*s3.DeleteObjectOutput, error) {
			capturedKey = *p.Key
			return &s3.DeleteObjectOutput{}, nil
		},
	}
	c := newTestClient(mock, nil)

	if err := c.DeleteObject(context.Background(), "ab/ABC.pdf"); err != nil {
		t.Fatalf("DeleteObject: %v", err)
	}
	if capturedKey != "ab/ABC.pdf" {
		t.Errorf("Key = %q, want ab/ABC.pdf", capturedKey)
	}
}

// --- HeadObject ---

func TestClientHeadObject(t *testing.T) {
	mock := &mockS3API{
		headObjectFn: func(_ context.Context, _ *s3.HeadObjectInput, _ ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
			return &s3.HeadObjectOutput{
				ContentLength: ptr(int64(1024)),
				ContentType:   ptr("application/pdf"),
				ETag:          ptr(`"abc123"`),
			}, nil
		},
	}
	c := newTestClient(mock, nil)

	info, err := c.HeadObject(context.Background(), "ab/ABC.pdf")
	if err != nil {
		t.Fatalf("HeadObject: %v", err)
	}
	if info.Size != 1024 {
		t.Errorf("Size = %d, want 1024", info.Size)
	}
	if info.ContentType != "application/pdf" {
		t.Errorf("ContentType = %q", info.ContentType)
	}
	if info.ETag != `"abc123"` {
		t.Errorf("ETag = %q", info.ETag)
	}
}

func TestClientHeadObjectNotFound(t *testing.T) {
	mock := &mockS3API{
		headObjectFn: func(_ context.Context, _ *s3.HeadObjectInput, _ ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
			return nil, &types.NoSuchKey{}
		},
	}
	c := newTestClient(mock, nil)

	_, err := c.HeadObject(context.Background(), "missing/KEY")
	if err == nil {
		t.Fatal("expected error for missing object, got nil")
	}
}

// --- Multipart ---

func TestClientCreateMultipartUpload(t *testing.T) {
	mock := &mockS3API{
		createMultipartUploadFn: func(_ context.Context, p *s3.CreateMultipartUploadInput, _ ...func(*s3.Options)) (*s3.CreateMultipartUploadOutput, error) {
			return &s3.CreateMultipartUploadOutput{UploadId: ptr("upload-xyz")}, nil
		},
	}
	c := newTestClient(mock, nil)

	uploadID, err := c.CreateMultipartUpload(context.Background(), "ab/ABC.mp4", "video/mp4")
	if err != nil {
		t.Fatalf("CreateMultipartUpload: %v", err)
	}
	if uploadID != "upload-xyz" {
		t.Errorf("UploadID = %q, want upload-xyz", uploadID)
	}
}

func TestClientCompleteMultipartUpload(t *testing.T) {
	var capturedParts []types.CompletedPart
	mock := &mockS3API{
		completeMultipartFn: func(_ context.Context, p *s3.CompleteMultipartUploadInput, _ ...func(*s3.Options)) (*s3.CompleteMultipartUploadOutput, error) {
			capturedParts = p.MultipartUpload.Parts
			return &s3.CompleteMultipartUploadOutput{}, nil
		},
	}
	c := newTestClient(mock, nil)

	parts := []CompletedPart{
		{PartNumber: 1, ETag: `"etag1"`},
		{PartNumber: 2, ETag: `"etag2"`},
	}
	if err := c.CompleteMultipartUpload(context.Background(), "ab/ABC.mp4", "upload-xyz", parts); err != nil {
		t.Fatalf("CompleteMultipartUpload: %v", err)
	}
	if len(capturedParts) != 2 {
		t.Fatalf("parts count = %d, want 2", len(capturedParts))
	}
	if *capturedParts[0].ETag != `"etag1"` || *capturedParts[1].ETag != `"etag2"` {
		t.Error("ETags not passed correctly")
	}
}

func TestClientAbortMultipartUpload(t *testing.T) {
	var capturedUploadID string
	mock := &mockS3API{
		abortMultipartFn: func(_ context.Context, p *s3.AbortMultipartUploadInput, _ ...func(*s3.Options)) (*s3.AbortMultipartUploadOutput, error) {
			capturedUploadID = *p.UploadId
			return &s3.AbortMultipartUploadOutput{}, nil
		},
	}
	c := newTestClient(mock, nil)

	if err := c.AbortMultipartUpload(context.Background(), "ab/ABC.mp4", "upload-xyz"); err != nil {
		t.Fatalf("AbortMultipartUpload: %v", err)
	}
	if capturedUploadID != "upload-xyz" {
		t.Errorf("UploadID = %q, want upload-xyz", capturedUploadID)
	}
}

// --- Presign ---

func TestClientPresignGetObject(t *testing.T) {
	presignMock := &mockPresignAPI{
		presignGetFn: func(_ context.Context, p *s3.GetObjectInput, opts ...func(*s3.PresignOptions)) (*presignedHTTPRequest, error) {
			if p.ResponseContentDisposition == nil || *p.ResponseContentDisposition != `attachment; filename="file.pdf"` {
				return nil, errors.New("wrong disposition")
			}
			o := &s3.PresignOptions{}
			for _, fn := range opts {
				fn(o)
			}
			if o.Expires != 15*time.Minute {
				return nil, errors.New("wrong expiry")
			}
			return &presignedHTTPRequest{URL: "https://s3.example.com/presigned"}, nil
		},
	}
	c := newTestClient(nil, presignMock)

	url, err := c.PresignGetObject(context.Background(), "ab/ABC.pdf", 15*time.Minute, `attachment; filename="file.pdf"`)
	if err != nil {
		t.Fatalf("PresignGetObject: %v", err)
	}
	if url != "https://s3.example.com/presigned" {
		t.Errorf("URL = %q", url)
	}
}

func TestClientPresignGetObjectEmptyDisposition(t *testing.T) {
	presignMock := &mockPresignAPI{
		presignGetFn: func(_ context.Context, p *s3.GetObjectInput, _ ...func(*s3.PresignOptions)) (*presignedHTTPRequest, error) {
			if p.ResponseContentDisposition != nil {
				return nil, errors.New("disposition should be nil when empty")
			}
			return &presignedHTTPRequest{URL: "https://s3.example.com/presigned-nodisposition"}, nil
		},
	}
	c := newTestClient(nil, presignMock)

	_, err := c.PresignGetObject(context.Background(), "ab/ABC.pdf", 15*time.Minute, "")
	if err != nil {
		t.Fatalf("PresignGetObject: %v", err)
	}
}

func TestClientPresignUploadPart(t *testing.T) {
	presignMock := &mockPresignAPI{
		presignUploadPartFn: func(_ context.Context, p *s3.UploadPartInput, opts ...func(*s3.PresignOptions)) (*presignedHTTPRequest, error) {
			if *p.PartNumber != int32(3) {
				return nil, errors.New("wrong part number")
			}
			if *p.UploadId != "upload-xyz" {
				return nil, errors.New("wrong upload id")
			}
			return &presignedHTTPRequest{URL: "https://s3.example.com/presigned-part"}, nil
		},
	}
	c := newTestClient(nil, presignMock)

	url, err := c.PresignUploadPart(context.Background(), "ab/ABC.mp4", "upload-xyz", 3, 15*time.Minute)
	if err != nil {
		t.Fatalf("PresignUploadPart: %v", err)
	}
	if url != "https://s3.example.com/presigned-part" {
		t.Errorf("URL = %q", url)
	}
}

func TestClientPresignGetObjectError(t *testing.T) {
	presignMock := &mockPresignAPI{
		presignGetFn: func(_ context.Context, _ *s3.GetObjectInput, _ ...func(*s3.PresignOptions)) (*presignedHTTPRequest, error) {
			return nil, errors.New("presign failed")
		},
	}
	c := newTestClient(nil, presignMock)
	_, err := c.PresignGetObject(context.Background(), "ab/ABC.pdf", 15*time.Minute, "")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestClientPresignUploadPartError(t *testing.T) {
	presignMock := &mockPresignAPI{
		presignUploadPartFn: func(_ context.Context, _ *s3.UploadPartInput, _ ...func(*s3.PresignOptions)) (*presignedHTTPRequest, error) {
			return nil, errors.New("presign failed")
		},
	}
	c := newTestClient(nil, presignMock)
	_, err := c.PresignUploadPart(context.Background(), "ab/ABC.mp4", "upload-xyz", 1, 15*time.Minute)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- io.Reader usage check ---

func TestClientPutObjectPassesBodyThrough(t *testing.T) {
	const content = "file content here"
	var readContent string
	mock := &mockS3API{
		putObjectFn: func(_ context.Context, p *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
			b, _ := io.ReadAll(p.Body)
			readContent = string(b)
			return &s3.PutObjectOutput{}, nil
		},
	}
	c := newTestClient(mock, nil)

	_ = c.PutObject(context.Background(), "ab/X.txt", strings.NewReader(content), int64(len(content)), "text/plain", "x.txt")
	if readContent != content {
		t.Errorf("body read = %q, want %q", readContent, content)
	}
}
