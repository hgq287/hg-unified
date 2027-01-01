package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hgq287/hg-unified/backend/internal/config"
)

func setBaseEnv(t *testing.T) {
	t.Helper()
	t.Setenv("APP_ENV", "development")
	t.Setenv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/hg_unified?sslmode=disable")
	t.Setenv("JWT_PRIVATE_KEY_FILE", "./keys/private.pem")
	t.Setenv("JWT_PUBLIC_KEY_FILE", "./keys/public.pem")
	t.Setenv("CORS_ALLOWED_ORIGINS", "http://localhost:5173")
	t.Setenv("TRUSTED_PROXIES", "")
	t.Setenv("AUTO_MIGRATE", "true")
	t.Setenv("RATE_LIMIT_PER_MINUTE", "120")
	t.Setenv("ACCESS_TOKEN_TTL", "15m")
	t.Setenv("REFRESH_TOKEN_TTL", "168h")
}

func TestConfigValidation(t *testing.T) {
	t.Run("rejects unknown APP_ENV", func(t *testing.T) {
		setBaseEnv(t)
		t.Setenv("APP_ENV", "prod-ish")
		if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "APP_ENV") {
			t.Fatalf("expected APP_ENV error, got %v", err)
		}
	})

	t.Run("rejects invalid typed values", func(t *testing.T) {
		setBaseEnv(t)
		t.Setenv("AUTO_MIGRATE", "maybe")
		t.Setenv("RATE_LIMIT_PER_MINUTE", "fast")
		t.Setenv("ACCESS_TOKEN_TTL", "forever")
		_, err := config.Load()
		if err == nil {
			t.Fatal("expected parse error")
		}
		for _, field := range []string{"AUTO_MIGRATE", "RATE_LIMIT_PER_MINUTE", "ACCESS_TOKEN_TTL"} {
			if !strings.Contains(err.Error(), field) {
				t.Fatalf("expected error to mention %s, got %v", field, err)
			}
		}
	})

	t.Run("rejects wildcard and empty CORS in production", func(t *testing.T) {
		setBaseEnv(t)
		t.Setenv("APP_ENV", "production")
		t.Setenv("CORS_ALLOWED_ORIGINS", "*")
		if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "CORS_ALLOWED_ORIGINS") {
			t.Fatalf("expected CORS wildcard error, got %v", err)
		}

		t.Setenv("CORS_ALLOWED_ORIGINS", "")
		if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "CORS_ALLOWED_ORIGINS") {
			t.Fatalf("expected CORS empty error, got %v", err)
		}

		t.Setenv("CORS_ALLOWED_ORIGINS", "http://example.com")
		if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "https://") {
			t.Fatalf("expected CORS https error, got %v", err)
		}

		t.Setenv("CORS_ALLOWED_ORIGINS", "https://app.example.com")
		cfg, err := config.Load()
		if err != nil {
			t.Fatalf("expected valid production config, got %v", err)
		}
		if cfg.EnableDocs {
			t.Fatal("expected ENABLE_DOCS to default to false in production")
		}
	})

	t.Run("validates TRUSTED_PROXIES entries", func(t *testing.T) {
		setBaseEnv(t)
		t.Setenv("TRUSTED_PROXIES", "10.0.0.0/8,127.0.0.1")
		if _, err := config.Load(); err != nil {
			t.Fatalf("expected valid TRUSTED_PROXIES, got %v", err)
		}

		t.Setenv("TRUSTED_PROXIES", "not-an-ip")
		if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "TRUSTED_PROXIES") {
			t.Fatalf("expected TRUSTED_PROXIES error, got %v", err)
		}
	})
}

func TestLoadDotEnv(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	content := "# comment\nTEST_DOTENV_A=from_file\nexport TEST_DOTENV_B=\"quoted value\"\n"
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write env file: %v", err)
	}

	t.Setenv("APP_ENV", "development")
	t.Setenv("TEST_DOTENV_A", "from_real_env")
	_ = os.Unsetenv("TEST_DOTENV_B")
	t.Cleanup(func() { _ = os.Unsetenv("TEST_DOTENV_B") })

	if err := config.LoadDotEnv(envPath); err != nil {
		t.Fatalf("LoadDotEnv failed: %v", err)
	}
	if got := os.Getenv("TEST_DOTENV_A"); got != "from_real_env" {
		t.Fatalf("real env should win, got %q", got)
	}
	if got := os.Getenv("TEST_DOTENV_B"); got != "quoted value" {
		t.Fatalf("expected quoted value from file, got %q", got)
	}

	// Skipped in production
	t.Setenv("APP_ENV", "production")
	_ = os.Unsetenv("TEST_DOTENV_B")
	if err := config.LoadDotEnv(envPath); err != nil {
		t.Fatalf("LoadDotEnv in production failed: %v", err)
	}
	if got := os.Getenv("TEST_DOTENV_B"); got != "" {
		t.Fatalf("expected LoadDotEnv to skip in production, got %q", got)
	}
}

func TestAutoMigrateDefaultByEnvironment(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/hg_unified")
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://app.example.com")
	t.Setenv("JWT_PRIVATE_KEY_PEM", "dummy-private")
	t.Setenv("JWT_PUBLIC_KEY_PEM", "dummy-public")
	t.Setenv("AUTO_MIGRATE", "")

	t.Setenv("APP_ENV", "production")
	prodCfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error in production: %v", err)
	}
	if prodCfg.AutoMigrate {
		t.Fatalf("expected AutoMigrate to default to false in production")
	}

	t.Setenv("AUTO_MIGRATE", "true")
	prodOptIn, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error with explicit AUTO_MIGRATE=true: %v", err)
	}
	if !prodOptIn.AutoMigrate {
		t.Fatalf("expected explicit AUTO_MIGRATE=true to be honored in production")
	}

	t.Setenv("APP_ENV", "development")
	t.Setenv("AUTO_MIGRATE", "")
	devCfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error in development: %v", err)
	}
	if !devCfg.AutoMigrate {
		t.Fatalf("expected AutoMigrate to default to true in development")
	}
}
