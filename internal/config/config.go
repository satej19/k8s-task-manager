// Package config loads process configuration from environment variables.
package config

import (
	"bufio"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	EnvDevelopment = "development"
	EnvTest        = "test"
	EnvProduction  = "production"
)

// Config is the runtime configuration for the API process.
type Config struct {
	AppEnv            string
	HTTPAddr          string
	LogLevel          string
	DatabaseURL       string
	DBMaxConns        int32
	DBMinConns        int32
	DBMaxConnLifetime time.Duration
	DBMaxConnIdleTime time.Duration
	DBConnectTimeout  time.Duration
	JWTSecret         string
	JWTTTL            time.Duration
}

// Load reads configuration from the environment (loading .env if present) and applies defaults.
func Load() (Config, error) {
	if err := loadDotEnv(".env"); err != nil {
		return Config{}, err
	}
	maxConns, err := getenvInt32("DB_MAX_CONNS", 10)
	if err != nil {
		return Config{}, err
	}
	minConns, err := getenvInt32("DB_MIN_CONNS", 1)
	if err != nil {
		return Config{}, err
	}
	lifetime, err := getenvDuration("DB_MAX_CONN_LIFETIME", "30m")
	if err != nil {
		return Config{}, err
	}
	idle, err := getenvDuration("DB_MAX_CONN_IDLE_TIME", "5m")
	if err != nil {
		return Config{}, err
	}
	connectTimeout, err := getenvDuration("DB_CONNECT_TIMEOUT", "5s")
	if err != nil {
		return Config{}, err
	}
	jwtTTL, err := getenvDuration("JWT_TTL", "24h")
	if err != nil {
		return Config{}, err
	}

	cfg := Config{
		AppEnv:            getenv("APP_ENV", EnvDevelopment),
		HTTPAddr:          getenv("HTTP_ADDR", ":8080"),
		LogLevel:          strings.ToLower(getenv("LOG_LEVEL", "info")),
		DatabaseURL:       getenv("DATABASE_URL", ""),
		DBMaxConns:        maxConns,
		DBMinConns:        minConns,
		DBMaxConnLifetime: lifetime,
		DBMaxConnIdleTime: idle,
		DBConnectTimeout:  connectTimeout,
		JWTSecret:         getenv("JWT_SECRET", ""),
		JWTTTL:            jwtTTL,
	}
	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// SlogLevel maps the configured log level onto slog.
func (c Config) SlogLevel() slog.Level {
	switch c.LogLevel {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// DatabaseTarget is the host and database name, without credentials.
func (c Config) DatabaseTarget() string {
	parsed, err := url.Parse(c.DatabaseURL)
	if err != nil || parsed.Host == "" {
		return "unparsed"
	}
	return parsed.Host + "/" + strings.TrimPrefix(parsed.Path, "/")
}

func (c Config) validate() error {
	switch c.AppEnv {
	case EnvDevelopment, EnvTest, EnvProduction:
	default:
		return fmt.Errorf("APP_ENV must be one of %s, %s, %s", EnvDevelopment, EnvTest, EnvProduction)
	}
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("LOG_LEVEL must be one of debug, info, warn, error")
	}
	if c.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	if c.DBMaxConns < 1 || c.DBMaxConns > 100 {
		return fmt.Errorf("DB_MAX_CONNS must be between 1 and 100")
	}
	if c.DBMinConns < 0 || c.DBMinConns > c.DBMaxConns {
		return fmt.Errorf("DB_MIN_CONNS must be between 0 and DB_MAX_CONNS")
	}
	if c.DBMaxConnLifetime <= 0 || c.DBMaxConnIdleTime <= 0 || c.DBConnectTimeout <= 0 {
		return fmt.Errorf("database durations must be greater than 0")
	}
	if c.JWTSecret == "" {
		return fmt.Errorf("JWT_SECRET is required")
	}
	if c.AppEnv == EnvProduction && len(c.JWTSecret) < 32 {
		return fmt.Errorf("JWT_SECRET must be at least 32 characters in production")
	}
	if c.JWTTTL <= 0 {
		return fmt.Errorf("JWT_TTL must be greater than 0")
	}
	return nil
}

func getenv(key, fallback string) string {
	value, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}

func getenvInt32(key string, fallback int32) (int32, error) {
	value, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 32)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return int32(parsed), nil
}

func getenvDuration(key, fallback string) (time.Duration, error) {
	parsed, err := time.ParseDuration(getenv(key, fallback))
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return parsed, nil
}

func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, val)
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	return nil
}
