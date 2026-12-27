package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds all runtime settings for the API server and background worker.
type Config struct {
	AppEnv                   string
	HTTPPort                 string
	GRPCPort                 string
	DatabaseURL              string
	AutoMigrate              bool
	CORSAllowedOrigins       []string
	LogLevel                 string
	JWTIssuer                string
	JWTPrivateKeyPEM         string
	JWTPrivateKeyFile        string
	JWTPublicKeyPEM          string
	JWTPublicKeyFile         string
	AccessTokenTTL           time.Duration
	RefreshTokenTTL          time.Duration
	RateLimitPerMinute       int
	OpenAPIPath              string
	EnableDocs               bool
	RedisURL                 string
	OTELEnabled              bool
	OTELServiceName          string
	OTELExporterOTLPEndpoint string
	WorkerConcurrency        int
	WorkerPollInterval       time.Duration
}

// Load reads environment variables for the API server and fails fast when required settings are missing.
func Load() (Config, error) {
	cfg := loadRaw()
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// LoadWorker reads environment variables for the background worker (no JWT keys needed).
func LoadWorker() (Config, error) {
	cfg := loadRaw()
	if cfg.OTELServiceName == "hg-unified-api" {
		cfg.OTELServiceName = "hg-unified-worker"
	}
	if err := cfg.ValidateWorker(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func loadRaw() Config {
	appEnv := envOr("APP_ENV", "development")
	openAPIPath := envOr("OPENAPI_SPEC_PATH", envOr("OPENAPI_PATH", "../contracts/openapi.yaml"))
	return Config{
		AppEnv:                   appEnv,
		HTTPPort:                 envOr("PORT", "8080"),
		GRPCPort:                 envOr("GRPC_PORT", "50051"),
		DatabaseURL:              strings.TrimSpace(os.Getenv("DATABASE_URL")),
		AutoMigrate:              envBool("AUTO_MIGRATE", true),
		CORSAllowedOrigins:       splitCSV(envOr("CORS_ALLOWED_ORIGINS", "http://localhost:5173,http://localhost:3000")),
		LogLevel:                 envOr("LOG_LEVEL", "info"),
		JWTIssuer:                envOr("JWT_ISSUER", "hg-unified"),
		JWTPrivateKeyPEM:         strings.TrimSpace(os.Getenv("JWT_PRIVATE_KEY_PEM")),
		JWTPrivateKeyFile:        strings.TrimSpace(os.Getenv("JWT_PRIVATE_KEY_FILE")),
		JWTPublicKeyPEM:          strings.TrimSpace(os.Getenv("JWT_PUBLIC_KEY_PEM")),
		JWTPublicKeyFile:         strings.TrimSpace(os.Getenv("JWT_PUBLIC_KEY_FILE")),
		AccessTokenTTL:           envDuration("ACCESS_TOKEN_TTL", 15*time.Minute),
		RefreshTokenTTL:          envDuration("REFRESH_TOKEN_TTL", 7*24*time.Hour),
		RateLimitPerMinute:       envInt("RATE_LIMIT_PER_MINUTE", 120),
		OpenAPIPath:              openAPIPath,
		EnableDocs:               envBool("ENABLE_DOCS", !strings.EqualFold(appEnv, "production")),
		RedisURL:                 strings.TrimSpace(os.Getenv("REDIS_URL")),
		OTELEnabled:              envBool("OTEL_ENABLED", true),
		OTELServiceName:          envOr("OTEL_SERVICE_NAME", "hg-unified-api"),
		OTELExporterOTLPEndpoint: strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")),
		WorkerConcurrency:        envInt("WORKER_CONCURRENCY", 4),
		WorkerPollInterval:       envDuration("WORKER_POLL_INTERVAL", 2*time.Second),
	}
}

// Validate checks that required fields for the API server are present and valid.
func (c Config) Validate() error {
	var errs []string
	if c.DatabaseURL == "" {
		errs = append(errs, "DATABASE_URL is required")
	}
	if c.JWTPrivateKeyPEM == "" && c.JWTPrivateKeyFile == "" {
		errs = append(errs, "JWT_PRIVATE_KEY_PEM or JWT_PRIVATE_KEY_FILE is required (run ./scripts/gen-keys.sh for local dev)")
	}
	if c.JWTPublicKeyPEM == "" && c.JWTPublicKeyFile == "" {
		errs = append(errs, "JWT_PUBLIC_KEY_PEM or JWT_PUBLIC_KEY_FILE is required (run ./scripts/gen-keys.sh for local dev)")
	}
	if c.AccessTokenTTL <= 0 {
		errs = append(errs, "ACCESS_TOKEN_TTL must be positive")
	}
	if c.RefreshTokenTTL <= 0 {
		errs = append(errs, "REFRESH_TOKEN_TTL must be positive")
	}
	if len(errs) > 0 {
		return errors.New("invalid configuration: " + strings.Join(errs, "; "))
	}
	return nil
}

// ValidateWorker checks that required fields for the background worker are present and valid.
func (c Config) ValidateWorker() error {
	var errs []string
	if c.DatabaseURL == "" {
		errs = append(errs, "DATABASE_URL is required")
	}
	if c.WorkerConcurrency <= 0 {
		errs = append(errs, "WORKER_CONCURRENCY must be at least 1")
	}
	if c.WorkerPollInterval <= 0 {
		errs = append(errs, "WORKER_POLL_INTERVAL must be positive")
	}
	if len(errs) > 0 {
		return errors.New("invalid worker configuration: " + strings.Join(errs, "; "))
	}
	return nil
}

// HTTPAddr returns the listen address for the HTTP server.
func (c Config) HTTPAddr() string {
	return fmt.Sprintf(":%s", c.HTTPPort)
}

// GRPCAddr returns the listen address for the gRPC server.
func (c Config) GRPCAddr() string {
	return fmt.Sprintf(":%s", c.GRPCPort)
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

func envInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func envDuration(key string, fallback time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}

func splitCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
