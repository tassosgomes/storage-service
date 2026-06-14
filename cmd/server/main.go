// Package main is the entry point for the Storage Service HTTP server.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/tasso-gomes/storage-service/internal/api"
	"github.com/tasso-gomes/storage-service/internal/auth"
	"github.com/tasso-gomes/storage-service/internal/config"
	"github.com/tasso-gomes/storage-service/internal/deletion"
	"github.com/tasso-gomes/storage-service/internal/download"
	"github.com/tasso-gomes/storage-service/internal/metadata"
	"github.com/tasso-gomes/storage-service/internal/mongo"
	mup "github.com/tasso-gomes/storage-service/internal/multipart"
	"github.com/tasso-gomes/storage-service/internal/scan"
	"github.com/tasso-gomes/storage-service/internal/scanner"
	"github.com/tasso-gomes/storage-service/internal/server"
	"github.com/tasso-gomes/storage-service/internal/storage"
	"github.com/tasso-gomes/storage-service/internal/upload"
)

func main() {
	logger := newLogger()

	cfg, err := config.Load()
	if err != nil {
		logger.Error("failed to load configuration", slog.String("error", err.Error()))
		os.Exit(1)
	}

	logger.Info("configuration loaded",
		slog.String("environment", cfg.Environment),
		slog.Int("port", cfg.Server.Port),
	)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// MongoDB
	mongoClient, err := mongo.NewClient(ctx, cfg.MongoDB.URI, cfg.MongoDB.Database)
	if err != nil {
		logger.Error("failed to connect to mongodb", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer func() {
		if err := mongoClient.Disconnect(ctx); err != nil {
			logger.Error("failed to disconnect from mongodb", slog.String("error", err.Error()))
		}
	}()

	if err := mongo.BootstrapDatabase(ctx, mongoClient); err != nil {
		logger.Error("failed to bootstrap database", slog.String("error", err.Error()))
		os.Exit(1)
	}
	logger.Info("database bootstrapped")

	// S3 client
	s3Client, err := storage.NewClient(ctx, &cfg.S3, logger)
	if err != nil {
		logger.Error("failed to create s3 client", slog.String("error", err.Error()))
		os.Exit(1)
	}
	logger.Info("s3 client initialized", slog.String("endpoint", cfg.S3.Endpoint))

	// Repositories
	db := mongoClient.Database()
	fileRepo := mongo.NewFileRepository(db)
	scanJobRepo := mongo.NewScanJobRepository(db)

	// Upload service
	uploadSvc := upload.NewService(s3Client, fileRepo, scanJobRepo, logger)

	// Auth middleware
	jwksClient, err := auth.NewJWKSClient(ctx, cfg.Auth.JWKSURL, 15*time.Minute)
	if err != nil {
		logger.Error("failed to initialize jwks client", slog.String("error", err.Error()))
		os.Exit(1)
	}
	authMiddleware := auth.Middleware(jwksClient)

	// HTTP server and routes
	srv := server.New(cfg, logger)
	srv.SetMongoPinger(mongoClient)

	// Download service and handler
	downloadSvc := download.NewService(fileRepo, s3Client)
	downloadHandler := api.NewDownloadHandler(downloadSvc, logger)

	fileHandler := api.NewFileHandler(uploadSvc, cfg.S3.Bucket, logger)
	srv.RegisterFileRoutes(authMiddleware, fileHandler, downloadHandler)

	// Multipart upload service and routes
	multipartRepo := mongo.NewMultipartSessionRepository(db)
	multipartSvc := mup.NewService(s3Client, multipartRepo, fileRepo, scanJobRepo, logger)
	multipartHandler := api.NewMultipartHandler(multipartSvc, cfg.S3.Bucket, logger)
	srv.RegisterMultipartRoutes(authMiddleware, multipartHandler)

	// Metadata service and routes
	metadataSvc := metadata.NewService(fileRepo)
	metadataHandler := api.NewMetadataHandler(metadataSvc, logger)
	srv.RegisterMetadataRoutes(authMiddleware, metadataHandler)

	// Deletion service and route
	deleteSvc := deletion.NewService(s3Client, fileRepo, scanJobRepo, logger)
	deleteHandler := api.NewDeleteHandler(deleteSvc, logger)
	srv.RegisterDeleteRoute(authMiddleware, deleteHandler)

	// Antivirus scan service and background worker
	clamdScanner := scanner.NewClamdScanner(cfg.ClamAV.Address, cfg.ClamAV.Timeout)
	scanSvc := scan.NewService(fileRepo, scanJobRepo, s3Client, clamdScanner, logger)
	scanWorker := scan.NewWorker(scanJobRepo, scanSvc, logger)

	// Graceful shutdown
	done := make(chan os.Signal, 1)
	signal.Notify(done, os.Interrupt, syscall.SIGTERM)

	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()
	go scanWorker.Run(workerCtx)

	go func() {
		if err := srv.Start(); err != nil {
			logger.Error("server error", slog.String("error", err.Error()))
			os.Exit(1)
		}
	}()

	logger.Info("server running", slog.Int("pid", os.Getpid()))
	<-done
	logger.Info("shutdown signal received")
	workerCancel()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown error", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func newLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
}
