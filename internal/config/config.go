// Package config handles loading and validation of application configuration
// from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds all application configuration.
type Config struct {
	Environment   string `env:"ENVIRONMENT"`
	Server        ServerConfig
	Auth          AuthConfig
	MongoDB       MongoDBConfig
	S3            S3Config
	ClamAV        ClamAVConfig
	Observability ObservabilityConfig
}

// ObservabilityConfig holds OpenTelemetry and metrics configuration.
type ObservabilityConfig struct {
	OTLPEndpoint    string  `env:"OTEL_EXPORTER_OTLP_ENDPOINT"`
	TraceSampleRate float64 `env:"OTEL_TRACE_SAMPLE_RATE"`
}

// ServerConfig holds HTTP server settings.
type ServerConfig struct {
	Port         int           `env:"SERVER_PORT"`
	ReadTimeout  time.Duration `env:"SERVER_READ_TIMEOUT"`
	WriteTimeout time.Duration `env:"SERVER_WRITE_TIMEOUT"`
	IdleTimeout  time.Duration `env:"SERVER_IDLE_TIMEOUT"`
}

// AuthConfig holds LogTo / JWT authentication settings.
type AuthConfig struct {
	JWKSURL        string   `env:"AUTH_JWKS_URL"`
	ExpectedScopes []string `env:"AUTH_EXPECTED_SCOPES"`
}

// MongoDBConfig holds MongoDB connection settings.
type MongoDBConfig struct {
	URI      string `env:"MONGODB_URI"`
	Database string `env:"MONGODB_DATABASE"`
}

// S3Config holds S3-compatible storage settings.
type S3Config struct {
	Endpoint         string `env:"S3_ENDPOINT"`
	Region           string `env:"S3_REGION"`
	AccessKeyID      string `env:"S3_ACCESS_KEY_ID"`
	SecretAccessKey  string `env:"S3_SECRET_ACCESS_KEY"`
	Bucket           string `env:"S3_BUCKET"`
	UsePathStyle     bool   `env:"S3_USE_PATH_STYLE"`
	RetryMaxAttempts int    `env:"S3_RETRY_MAX_ATTEMPTS"`
}

// ClamAVConfig holds ClamAV connection settings.
type ClamAVConfig struct {
	Address string        `env:"CLAMAV_ADDRESS"`
	Timeout time.Duration `env:"CLAMAV_TIMEOUT"`
}

// Load reads configuration from environment variables and returns a validated Config.
// It returns an error if any required variable is missing.
func Load() (*Config, error) {
	cfg := &Config{
		Environment: getEnv("ENVIRONMENT", "dev"),
		Server: ServerConfig{
			Port:         getEnvInt("SERVER_PORT", 8080),
			ReadTimeout:  getEnvDuration("SERVER_READ_TIMEOUT", 30*time.Second),
			WriteTimeout: getEnvDuration("SERVER_WRITE_TIMEOUT", 30*time.Second),
			IdleTimeout:  getEnvDuration("SERVER_IDLE_TIMEOUT", 120*time.Second),
		},
		Auth: AuthConfig{
			JWKSURL:        getEnv("AUTH_JWKS_URL", ""),
			ExpectedScopes: getEnvSlice("AUTH_EXPECTED_SCOPES", []string{"storage:read", "storage:write", "storage:delete"}),
		},
		MongoDB: MongoDBConfig{
			URI:      getEnv("MONGODB_URI", ""),
			Database: getEnv("MONGODB_DATABASE", "storage_service"),
		},
		S3: S3Config{
			Endpoint:         getEnv("S3_ENDPOINT", ""),
			Region:           getEnv("S3_REGION", "us-east-1"),
			AccessKeyID:      getEnv("S3_ACCESS_KEY_ID", ""),
			SecretAccessKey:  getEnv("S3_SECRET_ACCESS_KEY", ""),
			Bucket:           getEnv("S3_BUCKET", ""),
			UsePathStyle:     getEnvBool("S3_USE_PATH_STYLE", false),
			RetryMaxAttempts: getEnvInt("S3_RETRY_MAX_ATTEMPTS", 5),
		},
		ClamAV: ClamAVConfig{
			Address: getEnv("CLAMAV_ADDRESS", "localhost:3310"),
			Timeout: getEnvDuration("CLAMAV_TIMEOUT", 30*time.Second),
		},
		Observability: ObservabilityConfig{
			OTLPEndpoint:    getEnv("OTEL_EXPORTER_OTLP_ENDPOINT", ""),
			TraceSampleRate: getEnvFloat("OTEL_TRACE_SAMPLE_RATE", 1.0),
		},
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

// Validate checks that all required configuration fields are present.
// It returns an error describing all missing fields.
func (c *Config) Validate() error {
	var missing []string

	if c.Auth.JWKSURL == "" {
		missing = append(missing, "AUTH_JWKS_URL")
	}
	if c.MongoDB.URI == "" {
		missing = append(missing, "MONGODB_URI")
	}
	if c.S3.Endpoint == "" {
		missing = append(missing, "S3_ENDPOINT")
	}
	if c.S3.AccessKeyID == "" {
		missing = append(missing, "S3_ACCESS_KEY_ID")
	}
	if c.S3.SecretAccessKey == "" {
		missing = append(missing, "S3_SECRET_ACCESS_KEY")
	}
	if c.S3.Bucket == "" {
		missing = append(missing, "S3_BUCKET")
	}

	if len(missing) > 0 {
		return fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}
	return nil
}

// IsDevelopment returns true if the environment is development.
func (c *Config) IsDevelopment() bool {
	return c.Environment == "dev" || c.Environment == "development"
}

// IsProduction returns true if the environment is production.
func (c *Config) IsProduction() bool {
	return c.Environment == "prod" || c.Environment == "production"
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	v, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	v, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}

func getEnvBool(key string, fallback bool) bool {
	v, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

func getEnvSlice(key string, fallback []string) []string {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback
	}
	return strings.Split(v, ",")
}

func getEnvFloat(key string, fallback float64) float64 {
	v, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return fallback
	}
	return f
}
