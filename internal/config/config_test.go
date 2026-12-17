package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("APP_ENV", "")
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("LOG_LEVEL", "")
	t.Setenv("DATABASE_URL", "postgres://task_app:secret@localhost:5432/task_manager?sslmode=disable")
	t.Setenv("DB_MAX_CONNS", "")
	t.Setenv("DB_MIN_CONNS", "")
	t.Setenv("DB_MAX_CONN_LIFETIME", "")
	t.Setenv("DB_MAX_CONN_IDLE_TIME", "")
	t.Setenv("DB_CONNECT_TIMEOUT", "")
	t.Setenv("JWT_SECRET", "dev-secret-key-for-testing-only")
	t.Setenv("JWT_TTL", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.AppEnv != EnvDevelopment {
		t.Fatalf("AppEnv = %q, want %q", cfg.AppEnv, EnvDevelopment)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Fatalf("HTTPAddr = %q, want :8080", cfg.HTTPAddr)
	}
	if cfg.LogLevel != "info" {
		t.Fatalf("LogLevel = %q, want info", cfg.LogLevel)
	}
	if cfg.SlogLevel() != slog.LevelInfo {
		t.Fatalf("SlogLevel() = %v, want info", cfg.SlogLevel())
	}
	if cfg.DBMaxConns != 10 || cfg.DBMinConns != 1 {
		t.Fatalf("pool size = %d/%d, want 10/1", cfg.DBMaxConns, cfg.DBMinConns)
	}
	if cfg.DBMaxConnLifetime != 30*time.Minute || cfg.DBMaxConnIdleTime != 5*time.Minute || cfg.DBConnectTimeout != 5*time.Second {
		t.Fatalf("durations = %s %s %s", cfg.DBMaxConnLifetime, cfg.DBMaxConnIdleTime, cfg.DBConnectTimeout)
	}
	if cfg.JWTTTL != 24*time.Hour {
		t.Fatalf("JWTTTL = %s, want 24h", cfg.JWTTTL)
	}
	if cfg.DatabaseTarget() != "localhost:5432/task_manager" {
		t.Fatalf("DatabaseTarget() = %q", cfg.DatabaseTarget())
	}
	if strings.Contains(cfg.DatabaseTarget(), "secret") {
		t.Fatalf("DatabaseTarget() includes a password: %q", cfg.DatabaseTarget())
	}
}

func TestLoadOverrides(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("HTTP_ADDR", ":9090")
	t.Setenv("LOG_LEVEL", "DEBUG")
	t.Setenv("DATABASE_URL", "postgres://task_app:secret@db.internal:5432/task_manager")
	t.Setenv("DB_MAX_CONNS", "4")
	t.Setenv("DB_MIN_CONNS", "0")
	t.Setenv("JWT_SECRET", "0123456789abcdef0123456789abcdef")
	t.Setenv("JWT_TTL", "12h")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.AppEnv != EnvProduction || cfg.HTTPAddr != ":9090" || cfg.LogLevel != "debug" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if cfg.SlogLevel() != slog.LevelDebug {
		t.Fatalf("SlogLevel() = %v, want debug", cfg.SlogLevel())
	}
	if cfg.DBMaxConns != 4 || cfg.DBMinConns != 0 {
		t.Fatalf("pool size = %d/%d", cfg.DBMaxConns, cfg.DBMinConns)
	}
	if cfg.DatabaseTarget() != "db.internal:5432/task_manager" {
		t.Fatalf("DatabaseTarget() = %q", cfg.DatabaseTarget())
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name string
		env  string
		val  string
	}{
		{name: "app env", env: "APP_ENV", val: "staging"},
		{name: "log level", env: "LOG_LEVEL", val: "verbose"},
		{name: "database url", env: "DATABASE_URL", val: ""},
		{name: "max conns", env: "DB_MAX_CONNS", val: "0"},
		{name: "min conns", env: "DB_MIN_CONNS", val: "11"},
		{name: "lifetime", env: "DB_MAX_CONN_LIFETIME", val: "later"},
		{name: "jwt secret empty", env: "JWT_SECRET", val: ""},
		{name: "jwt ttl invalid", env: "JWT_TTL", val: "0s"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("APP_ENV", EnvDevelopment)
			t.Setenv("LOG_LEVEL", "info")
			t.Setenv("DATABASE_URL", "postgres://task_app:secret@localhost:5432/task_manager")
			t.Setenv("DB_MAX_CONNS", "10")
			t.Setenv("DB_MIN_CONNS", "1")
			t.Setenv("DB_MAX_CONN_LIFETIME", "30m")
			t.Setenv("JWT_SECRET", "dev-secret-key")
			t.Setenv("JWT_TTL", "24h")
			t.Setenv(tt.env, tt.val)
			if _, err := Load(); err == nil {
				t.Fatal("Load() error = nil, want validation error")
			}
		})
	}
}

func TestLoadDotEnvDoesNotOverrideExistingEnv(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	content := "# comment\nAPP_ENV=production\nDATABASE_URL=postgres://u:p@localhost:5432/db\nJWT_SECRET='0123456789abcdef0123456789abcdef'\n"
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	t.Setenv("APP_ENV", "development")
	if err := loadDotEnv(envPath); err != nil {
		t.Fatalf("loadDotEnv() error = %v", err)
	}
	if got := os.Getenv("APP_ENV"); got != "development" {
		t.Fatalf("APP_ENV = %q, want development (existing env must win)", got)
	}
}
