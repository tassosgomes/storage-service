//go:build integration

// Package integration provides end-to-end tests for the Storage Service.
// Run with: go test -tags=integration ./tests/integration/... -timeout=10m
package integration

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/lestrrat-go/jwx/v2/jwa"
	"github.com/lestrrat-go/jwx/v2/jwk"
	"github.com/lestrrat-go/jwx/v2/jwt"
	miniomodule "github.com/testcontainers/testcontainers-go/modules/minio"
	mongomodule "github.com/testcontainers/testcontainers-go/modules/mongodb"

	"github.com/tasso-gomes/storage-service/internal/api"
	"github.com/tasso-gomes/storage-service/internal/auth"
	"github.com/tasso-gomes/storage-service/internal/config"
	"github.com/tasso-gomes/storage-service/internal/deletion"
	"github.com/tasso-gomes/storage-service/internal/download"
	"github.com/tasso-gomes/storage-service/internal/metadata"
	"github.com/tasso-gomes/storage-service/internal/mongo"
	mup "github.com/tasso-gomes/storage-service/internal/multipart"
	"github.com/tasso-gomes/storage-service/internal/server"
	"github.com/tasso-gomes/storage-service/internal/storage"
	"github.com/tasso-gomes/storage-service/internal/upload"
)

const (
	minioUser  = "minioadmin"
	minioPass  = "minioadmin"
	bucketName = "test-bucket"
)

// testSuite holds containers and wired-up services for integration tests.
type testSuite struct {
	ts      *httptest.Server
	signJWT func(tenantID, scopes string) string
}

// newTestSuite spins up MongoDB and MinIO containers, wires all services,
// and returns a running httptest.Server.
func newTestSuite(t *testing.T) *testSuite {
	t.Helper()
	ctx := context.Background()

	// --- MongoDB container ---
	mongoContainer, err := mongomodule.Run(ctx, "mongo:6")
	if err != nil {
		t.Fatalf("start mongodb container: %v", err)
	}
	t.Cleanup(func() { _ = mongoContainer.Terminate(context.Background()) })

	mongoURI, err := mongoContainer.ConnectionString(ctx)
	if err != nil {
		t.Fatalf("mongodb connection string: %v", err)
	}
	mongoClient, err := mongo.NewClient(ctx, mongoURI, "test_storage_service")
	if err != nil {
		t.Fatalf("mongo client: %v", err)
	}
	if err := mongo.BootstrapDatabase(ctx, mongoClient); err != nil {
		t.Fatalf("bootstrap db: %v", err)
	}
	t.Cleanup(func() { _ = mongoClient.Disconnect(context.Background()) })

	// --- MinIO container ---
	minioContainer, err := miniomodule.Run(ctx, "minio/minio:latest",
		miniomodule.WithUsername(minioUser),
		miniomodule.WithPassword(minioPass),
	)
	if err != nil {
		t.Fatalf("start minio container: %v", err)
	}
	t.Cleanup(func() { _ = minioContainer.Terminate(context.Background()) })

	minioEndpoint, err := minioContainer.ConnectionString(ctx)
	if err != nil {
		t.Fatalf("minio connection string: %v", err)
	}
	s3Endpoint := "http://" + minioEndpoint

	// Create the test bucket using the raw AWS SDK.
	if err := createBucket(ctx, s3Endpoint, bucketName); err != nil {
		t.Fatalf("create bucket: %v", err)
	}

	// --- Storage client ---
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	s3cfg := &config.S3Config{
		Endpoint:         s3Endpoint,
		Region:           "us-east-1",
		AccessKeyID:      minioUser,
		SecretAccessKey:  minioPass,
		Bucket:           bucketName,
		UsePathStyle:     true,
		RetryMaxAttempts: 3,
	}
	s3Client, err := storage.NewClient(ctx, s3cfg, logger)
	if err != nil {
		t.Fatalf("s3 client: %v", err)
	}

	// --- JWT test key pair ---
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	privJWK, _ := jwk.FromRaw(priv)
	_ = privJWK.Set(jwk.KeyIDKey, "test-key-id")
	_ = privJWK.Set(jwk.AlgorithmKey, jwa.RS256)
	pubJWK, _ := privJWK.PublicKey()
	keyset := jwk.NewSet()
	_ = keyset.AddKey(pubJWK)

	signJWT := func(tenantID, scopes string) string {
		tok, _ := jwt.NewBuilder().
			Subject("svc-test").
			Issuer("https://test.example.com").
			IssuedAt(time.Now()).
			Expiration(time.Now().Add(time.Hour)).
			Claim("tenant_id", tenantID).
			Claim("scope", scopes).
			Build()
		pk, _ := jwk.FromRaw(priv)
		_ = pk.Set(jwk.KeyIDKey, "test-key-id")
		signed, _ := jwt.Sign(tok, jwt.WithKey(jwa.RS256, pk))
		return string(signed)
	}

	authMW := auth.MiddlewareFromKeySet(keyset)

	// --- Repositories and services ---
	db := mongoClient.Database()
	fileRepo := mongo.NewFileRepository(db)
	scanJobRepo := mongo.NewScanJobRepository(db)

	uploadSvc := upload.NewService(s3Client, fileRepo, scanJobRepo, logger)
	downloadSvc := download.NewService(fileRepo, s3Client)
	multipartRepo := mongo.NewMultipartSessionRepository(db)
	multipartSvc := mup.NewService(s3Client, multipartRepo, fileRepo, scanJobRepo, logger)
	metadataSvc := metadata.NewService(fileRepo)
	deleteSvc := deletion.NewService(s3Client, fileRepo, scanJobRepo, logger)

	cfg := &config.Config{
		Server: config.ServerConfig{
			Port:         0,
			ReadTimeout:  30 * time.Second,
			WriteTimeout: 30 * time.Second,
			IdleTimeout:  60 * time.Second,
		},
	}
	srv := server.New(cfg, logger)
	srv.SetMongoPinger(mongoClient)

	srv.RegisterFileRoutes(authMW,
		api.NewFileHandler(uploadSvc, bucketName, logger),
		api.NewDownloadHandler(downloadSvc, logger))
	srv.RegisterMultipartRoutes(authMW,
		api.NewMultipartHandler(multipartSvc, bucketName, logger))
	srv.RegisterMetadataRoutes(authMW,
		api.NewMetadataHandler(metadataSvc, logger))
	srv.RegisterDeleteRoute(authMW,
		api.NewDeleteHandler(deleteSvc, logger))

	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	return &testSuite{ts: ts, signJWT: signJWT}
}

// createBucket creates an S3 bucket in MinIO using the raw AWS SDK.
func createBucket(ctx context.Context, endpoint, bucket string) error {
	cfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion("us-east-1"),
		awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(minioUser, minioPass, ""),
		),
	)
	if err != nil {
		return err
	}
	client := awss3.NewFromConfig(cfg, func(o *awss3.Options) {
		o.BaseEndpoint = aws.String(endpoint)
		o.UsePathStyle = true
	})
	_, err = client.CreateBucket(ctx, &awss3.CreateBucketInput{
		Bucket: aws.String(bucket),
	})
	return err
}

// do executes an authenticated HTTP request against the test server.
func (s *testSuite) do(t *testing.T, method, path, tenantID, scopes string, body io.Reader, contentType string) *http.Response {
	t.Helper()
	url := s.ts.URL + path
	req, err := http.NewRequestWithContext(context.Background(), method, url, body)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+s.signJWT(tenantID, scopes))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	return resp
}

// mustDecodeJSON decodes a JSON response body into dst.
func mustDecodeJSON(t *testing.T, r io.Reader, dst any) {
	t.Helper()
	if err := json.NewDecoder(r).Decode(dst); err != nil {
		t.Fatalf("decode JSON: %v", err)
	}
}

// jsonBody returns a JSON-encoded io.Reader.
func jsonBody(v any) io.Reader {
	b, err := json.Marshal(v)
	if err != nil {
		panic(fmt.Sprintf("jsonBody: %v", err))
	}
	return bytes.NewReader(b)
}
