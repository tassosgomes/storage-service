package config

import (
	"testing"
)

func TestLoad_Defaults(t *testing.T) {
	setRequiredEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	if cfg.Environment != "dev" {
		t.Errorf("expected Environment=dev, got %q", cfg.Environment)
	}
	if cfg.Server.Port != 8080 {
		t.Errorf("expected Server.Port=8080, got %d", cfg.Server.Port)
	}
	if cfg.MongoDB.Database != "storage_service" {
		t.Errorf("expected MongoDB.Database=storage_service, got %q", cfg.MongoDB.Database)
	}
	if cfg.S3.Region != "us-east-1" {
		t.Errorf("expected S3.Region=us-east-1, got %q", cfg.S3.Region)
	}
	if len(cfg.Auth.ExpectedScopes) != 3 {
		t.Errorf("expected 3 scopes, got %d", len(cfg.Auth.ExpectedScopes))
	}
}

func TestLoad_CustomValues(t *testing.T) {
	setRequiredEnv(t)

	t.Setenv("ENVIRONMENT", "hml")
	t.Setenv("SERVER_PORT", "9090")
	t.Setenv("MONGODB_DATABASE", "test_db")
	t.Setenv("S3_REGION", "sa-east-1")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	if cfg.Environment != "hml" {
		t.Errorf("expected Environment=hml, got %q", cfg.Environment)
	}
	if cfg.Server.Port != 9090 {
		t.Errorf("expected Server.Port=9090, got %d", cfg.Server.Port)
	}
	if cfg.MongoDB.Database != "test_db" {
		t.Errorf("expected MongoDB.Database=test_db, got %q", cfg.MongoDB.Database)
	}
	if cfg.S3.Region != "sa-east-1" {
		t.Errorf("expected S3.Region=sa-east-1, got %q", cfg.S3.Region)
	}
}

func TestLoad_MissingRequired(t *testing.T) {
	unsetRequiredEnv(t)

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for missing required env vars, got nil")
	}
}

func TestConfig_IsDevelopment(t *testing.T) {
	tests := []struct {
		name string
		env  string
		want bool
	}{
		{"dev", "dev", true},
		{"development", "development", true},
		{"hml", "hml", false},
		{"prod", "prod", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{Environment: tt.env}
			if got := cfg.IsDevelopment(); got != tt.want {
				t.Errorf("IsDevelopment() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestConfig_IsProduction(t *testing.T) {
	tests := []struct {
		name string
		env  string
		want bool
	}{
		{"prod", "prod", true},
		{"production", "production", true},
		{"dev", "dev", false},
		{"hml", "hml", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{Environment: tt.env}
			if got := cfg.IsProduction(); got != tt.want {
				t.Errorf("IsProduction() = %v, want %v", got, tt.want)
			}
		})
	}
}

func setRequiredEnv(t *testing.T) {
	t.Helper()
	t.Setenv("AUTH_JWKS_URL", "https://logto.local/oidc/jwks")
	t.Setenv("MONGODB_URI", "mongodb://localhost:27017")
	t.Setenv("S3_ENDPOINT", "https://s3.local")
	t.Setenv("S3_ACCESS_KEY_ID", "test-key")
	t.Setenv("S3_SECRET_ACCESS_KEY", "test-secret")
	t.Setenv("S3_BUCKET", "test-bucket")
}

func unsetRequiredEnv(t *testing.T) {
	t.Helper()
	t.Setenv("AUTH_JWKS_URL", "")
	t.Setenv("MONGODB_URI", "")
	t.Setenv("S3_ENDPOINT", "")
	t.Setenv("S3_ACCESS_KEY_ID", "")
	t.Setenv("S3_SECRET_ACCESS_KEY", "")
	t.Setenv("S3_BUCKET", "")
	t.Setenv("ENVIRONMENT", "")
	t.Setenv("SERVER_PORT", "")
	t.Setenv("MONGODB_DATABASE", "")
	t.Setenv("S3_REGION", "")
}
