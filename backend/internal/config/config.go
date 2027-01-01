package config

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"
)

var allowedAppEnvs = map[string]bool{
	"development": true,
	"staging":     true,
	"test":        true,
	"production":  true,
}

// Config holds all runtime settings for the API server and background worker.
type Config struct {
	AppEnv                   string
	HTTPPort                 string
	GRPCPort                 string
	DatabaseURL              string
	AutoMigrate              bool
	CORSAllowedOrigins       []string
	TrustedProxies           []string
	LogLevel                 string
	JWTIssuer                string
	JWTPrivateKeyPEM         string
	JWTPrivateKeyFile        string
	JWTPublicKeyPEM          string
	JWTPublicKeyFile         string
	AccessTokenTTL           time.Duration
	RefreshTokenTTL          time.Duration
	RateLimitPerMinute       int
	AuthRateLimitPerMinute   int
	AppWebURL                string
	AppAPIURL                string
	RequireEmailVerification bool
	SMTPHost                 string
	SMTPPort                 int
	SMTPUsername             string
	SMTPPassword             string
	SMTPFrom                 string
	GoogleClientID           string
	GoogleClientSecret       string
	GitHubClientID           string
	GitHubClientSecret       string
	S3Endpoint               string
	S3PublicEndpoint         string
	S3Region                 string
	S3Bucket                 string
	S3AccessKey              string
	S3SecretKey              string
	S3UsePathStyle           bool
	OpenAPIPath              string
	EnableDocs               bool
	RedisURL                 string
	OTELEnabled              bool
	OTELServiceName          string
	OTELExporterOTLPEndpoint string
	WorkerConcurrency        int
	WorkerPollInterval       time.Duration
}

// Load reads environment variables for the API server and fails fast when settings are invalid.
func Load() (Config, error) {
	if err := LoadDotEnv(".env", "backend/.env"); err != nil {
		return Config{}, fmt.Errorf("load .env file: %w", err)
	}
	cfg, parseErrs := loadRaw()
	if err := cfg.validateWith(parseErrs, false); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// LoadWorker reads environment variables for the background worker (no JWT keys needed).
func LoadWorker() (Config, error) {
	if err := LoadDotEnv(".env", "backend/.env"); err != nil {
		return Config{}, fmt.Errorf("load .env file: %w", err)
	}
	cfg, parseErrs := loadRaw()
	if cfg.OTELServiceName == "hg-unified-api" {
		cfg.OTELServiceName = "hg-unified-worker"
	}
	if err := cfg.validateWith(parseErrs, true); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func loadRaw() (Config, []string) {
	var parseErrs []string
	appEnv := strings.ToLower(envOr("APP_ENV", "development"))
	openAPIPath := envOr("OPENAPI_SPEC_PATH", envOr("OPENAPI_PATH", "../contracts/openapi.yaml"))
	defaultOrigins := "http://localhost:5173,http://localhost:3000"
	if appEnv == "production" {
		defaultOrigins = ""
	}
	corsRaw, hasCORS := os.LookupEnv("CORS_ALLOWED_ORIGINS")
	if !hasCORS {
		corsRaw = defaultOrigins
	}

	defaultAutoMigrate := strings.ToLower(strings.TrimSpace(appEnv)) != "production"
	autoMigrate, err := parseEnvBool("AUTO_MIGRATE", defaultAutoMigrate)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}
	accessTTL, err := parseEnvDuration("ACCESS_TOKEN_TTL", 15*time.Minute)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}
	refreshTTL, err := parseEnvDuration("REFRESH_TOKEN_TTL", 7*24*time.Hour)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}
	rateLimit, err := parseEnvInt("RATE_LIMIT_PER_MINUTE", 120)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}
	authRateLimit, err := parseEnvInt("AUTH_RATE_LIMIT_PER_MINUTE", 15)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}
	requireVerify, err := parseEnvBool("REQUIRE_EMAIL_VERIFICATION", false)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}
	smtpPort, err := parseEnvInt("SMTP_PORT", 1025)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}
	s3PathStyle, err := parseEnvBool("S3_USE_PATH_STYLE", true)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}
	enableDocs, err := parseEnvBool("ENABLE_DOCS", appEnv != "production")
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}
	otelEnabled, err := parseEnvBool("OTEL_ENABLED", true)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}
	workerConcurrency, err := parseEnvInt("WORKER_CONCURRENCY", 4)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}
	workerPollInterval, err := parseEnvDuration("WORKER_POLL_INTERVAL", 2*time.Second)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}

	return Config{
		AppEnv:                   appEnv,
		HTTPPort:                 envOr("PORT", "8080"),
		GRPCPort:                 envOr("GRPC_PORT", "50051"),
		DatabaseURL:              strings.TrimSpace(os.Getenv("DATABASE_URL")),
		AutoMigrate:              autoMigrate,
		CORSAllowedOrigins:       splitCSV(corsRaw),
		TrustedProxies:           splitCSV(os.Getenv("TRUSTED_PROXIES")),
		LogLevel:                 envOr("LOG_LEVEL", "info"),
		JWTIssuer:                envOr("JWT_ISSUER", "hg-unified"),
		JWTPrivateKeyPEM:         strings.TrimSpace(os.Getenv("JWT_PRIVATE_KEY_PEM")),
		JWTPrivateKeyFile:        strings.TrimSpace(os.Getenv("JWT_PRIVATE_KEY_FILE")),
		JWTPublicKeyPEM:          strings.TrimSpace(os.Getenv("JWT_PUBLIC_KEY_PEM")),
		JWTPublicKeyFile:         strings.TrimSpace(os.Getenv("JWT_PUBLIC_KEY_FILE")),
		AccessTokenTTL:           accessTTL,
		RefreshTokenTTL:          refreshTTL,
		RateLimitPerMinute:       rateLimit,
		AuthRateLimitPerMinute:   authRateLimit,
		AppWebURL:                strings.TrimRight(envOr("APP_WEB_URL", "http://localhost:5173"), "/"),
		AppAPIURL:                strings.TrimRight(envOr("APP_API_URL", "http://localhost:"+envOr("PORT", "8080")), "/"),
		RequireEmailVerification: requireVerify,
		SMTPHost:                 strings.TrimSpace(os.Getenv("SMTP_HOST")),
		SMTPPort:                 smtpPort,
		SMTPUsername:             strings.TrimSpace(os.Getenv("SMTP_USERNAME")),
		SMTPPassword:             os.Getenv("SMTP_PASSWORD"),
		SMTPFrom:                 envOr("SMTP_FROM", "no-reply@hg-unified.local"),
		GoogleClientID:           strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_ID")),
		GoogleClientSecret:       strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_SECRET")),
		GitHubClientID:           strings.TrimSpace(os.Getenv("GITHUB_CLIENT_ID")),
		GitHubClientSecret:       strings.TrimSpace(os.Getenv("GITHUB_CLIENT_SECRET")),
		S3Endpoint:               strings.TrimSpace(os.Getenv("S3_ENDPOINT")),
		S3PublicEndpoint:         strings.TrimSpace(os.Getenv("S3_PUBLIC_ENDPOINT")),
		S3Region:                 envOr("S3_REGION", "us-east-1"),
		S3Bucket:                 envOr("S3_BUCKET", "hg-unified"),
		S3AccessKey:              strings.TrimSpace(os.Getenv("S3_ACCESS_KEY")),
		S3SecretKey:              strings.TrimSpace(os.Getenv("S3_SECRET_KEY")),
		S3UsePathStyle:           s3PathStyle,
		OpenAPIPath:              openAPIPath,
		EnableDocs:               enableDocs,
		RedisURL:                 strings.TrimSpace(os.Getenv("REDIS_URL")),
		OTELEnabled:              otelEnabled,
		OTELServiceName:          envOr("OTEL_SERVICE_NAME", "hg-unified-api"),
		OTELExporterOTLPEndpoint: strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")),
		WorkerConcurrency:        workerConcurrency,
		WorkerPollInterval:       workerPollInterval,
	}, parseErrs
}

// Validate checks that required fields for the API server are present and valid.
func (c Config) Validate() error {
	return c.validateWith(nil, false)
}

// ValidateWorker checks that required fields for the background worker are present and valid.
func (c Config) ValidateWorker() error {
	return c.validateWith(nil, true)
}

func (c Config) validateWith(parseErrs []string, workerOnly bool) error {
	errs := append([]string{}, parseErrs...)
	env := strings.ToLower(strings.TrimSpace(c.AppEnv))
	if !allowedAppEnvs[env] {
		errs = append(errs, fmt.Sprintf("APP_ENV must be one of development, staging, test, or production (got %q)", c.AppEnv))
	}
	if c.DatabaseURL == "" {
		errs = append(errs, "DATABASE_URL is required")
	}

	if workerOnly {
		if c.WorkerConcurrency <= 0 {
			errs = append(errs, "WORKER_CONCURRENCY must be at least 1")
		}
		if c.WorkerPollInterval <= 0 {
			errs = append(errs, "WORKER_POLL_INTERVAL must be positive")
		}
		if len(errs) > 0 {
			return errors.New("invalid worker configuration: " + strings.Join(errs, ", "))
		}
		return nil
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
	if c.RateLimitPerMinute < 0 {
		errs = append(errs, "RATE_LIMIT_PER_MINUTE cannot be negative")
	}
	for _, entry := range c.TrustedProxies {
		if _, err := ParseProxyPrefix(entry); err != nil {
			errs = append(errs, fmt.Sprintf("TRUSTED_PROXIES entry %q is not a valid IP or CIDR", entry))
		}
	}
	if env == "production" {
		if len(c.CORSAllowedOrigins) == 0 {
			errs = append(errs, "CORS_ALLOWED_ORIGINS must list at least one https origin in production")
		}
		for _, origin := range c.CORSAllowedOrigins {
			if strings.Contains(origin, "*") {
				errs = append(errs, fmt.Sprintf("CORS_ALLOWED_ORIGINS cannot contain wildcards in production (got %q)", origin))
			} else if !strings.HasPrefix(origin, "https://") {
				errs = append(errs, fmt.Sprintf("CORS_ALLOWED_ORIGINS must use https:// in production (got %q)", origin))
			}
		}
	}
	if len(errs) > 0 {
		return errors.New("invalid configuration: " + strings.Join(errs, ", "))
	}
	return nil
}

// ParseProxyPrefix parses either a CIDR prefix (10.0.0.0/8) or a single IP (127.0.0.1).
func ParseProxyPrefix(raw string) (netip.Prefix, error) {
	trimmed := strings.TrimSpace(raw)
	if strings.Contains(trimmed, "/") {
		return netip.ParsePrefix(trimmed)
	}
	addr, err := netip.ParseAddr(trimmed)
	if err != nil {
		return netip.Prefix{}, err
	}
	return netip.PrefixFrom(addr, addr.BitLen()), nil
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

func parseEnvBool(key string, fallback bool) (bool, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s must be a boolean (got %q)", key, v)
	}
	return b, nil
}

func parseEnvInt(key string, fallback int) (int, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer (got %q)", key, v)
	}
	return n, nil
}

func parseEnvDuration(key string, fallback time.Duration) (time.Duration, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s must be a valid duration (got %q)", key, v)
	}
	return d, nil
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
