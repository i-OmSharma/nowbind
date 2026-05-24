package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port        string
	DatabaseURL string
	DBMode      string // "local" | "neon"
	JWTSecret   string
	FrontendURL string
	Environment string // "development" | "production"
	// DB pool tuning — all optional. When not set, the pool picks sensible defaults
	// based on whether we're running against a local Postgres or Neon cloud.
	// DBMinConns is a pointer so that setting it to 0 in the env is treated as
	// "I want zero idle connections" rather than "I didn't set anything".
	DBMaxOpenConns    int
	DBMinConns        *int
	DBConnMaxLifetime time.Duration

	// Google OAuth
	GoogleClientID     string
	GoogleClientSecret string

	// GitHub OAuth
	GitHubClientID     string
	GitHubClientSecret string

	// Email
	EmailProvider     string // "gmail" | "ses"
	EmailSender       string
	GmailClientID     string
	GmailClientSecret string
	GmailRefreshToken string

	// AWS SES
	AWSAccessKeyID     string
	AWSSecretAccessKey string
	AWSRegion          string

	// Cookie domain for cross-subdomain sharing (e.g. ".nowbind.com")
	CookieDomain string

	// Web Push (VAPID)
	VAPIDPublicKey  string
	VAPIDPrivateKey string

	// Cloudflare R2 (S3-compatible)
	R2AccountID   string
	R2AccessKeyID string
	R2SecretKey   string
	R2BucketName  string
	R2PublicURL   string

	// Dev login – must be explicitly set to "true" to enable the dev-login endpoint
	DevLogin bool
}

func Load() (*Config, error) {
	// 0 here means "not configured — let the pool decide based on DB mode".
	maxOpenConns, err := getEnvInt("DB_MAX_OPEN_CONNS", 0)
	if err != nil {
		return nil, err
	}
	// Using a pointer so we can tell the difference between "env var not set"
	// and "env var explicitly set to 0" — both are valid but mean different things.
	dbMinConns, err := getEnvIntPtr("DB_MIN_CONNS")
	if err != nil {
		return nil, err
	}
	connMaxLifetime, err := getEnvDuration("DB_CONN_MAX_LIFETIME", 0)
	if err != nil {
		return nil, err
	}

	cfg := &Config{
		Port:              getEnv("PORT", "8080"),
		DatabaseURL:       getEnv("DATABASE_URL", "postgres://nowbind:nowbind_dev@localhost:5432/nowbind?sslmode=disable"),
		DBMode:            getEnv("DB_MODE", ""),
		JWTSecret:         getEnv("JWT_SECRET", ""),
		FrontendURL:       getEnv("FRONTEND_URL", "http://localhost:3000"),
		Environment:       getEnv("ENVIRONMENT", "development"),
		DBMaxOpenConns:    maxOpenConns,
		DBMinConns:        dbMinConns,
		DBConnMaxLifetime: connMaxLifetime,

		CookieDomain: getEnv("COOKIE_DOMAIN", ""),

		GoogleClientID:     getEnv("GOOGLE_CLIENT_ID", ""),
		GoogleClientSecret: getEnv("GOOGLE_CLIENT_SECRET", ""),

		GitHubClientID:     getEnv("GITHUB_CLIENT_ID", ""),
		GitHubClientSecret: getEnv("GITHUB_CLIENT_SECRET", ""),

		EmailProvider:     getEnv("EMAIL_PROVIDER", "gmail"),
		EmailSender:       getEnv("EMAIL_SENDER", ""),
		GmailClientID:     getEnv("GMAIL_CLIENT_ID", ""),
		GmailClientSecret: getEnv("GMAIL_CLIENT_SECRET", ""),
		GmailRefreshToken: getEnv("GMAIL_REFRESH_TOKEN", ""),

		AWSAccessKeyID:     getEnv("AWS_ACCESS_KEY_ID", ""),
		AWSSecretAccessKey: getEnv("AWS_SECRET_ACCESS_KEY", ""),
		AWSRegion:          getEnv("AWS_REGION", "ap-south-1"),

		VAPIDPublicKey:  getEnv("VAPID_PUBLIC_KEY", ""),
		VAPIDPrivateKey: getEnv("VAPID_PRIVATE_KEY", ""),

		R2AccountID:   getEnv("R2_ACCOUNT_ID", ""),
		R2AccessKeyID: getEnv("R2_ACCESS_KEY_ID", ""),
		R2SecretKey:   getEnv("R2_SECRET_KEY", ""),
		R2BucketName:  getEnv("R2_BUCKET_NAME", ""),
		R2PublicURL:   getEnv("R2_PUBLIC_URL", ""),

		DevLogin: getEnv("DEV_LOGIN", "") == "true",
	}

	// Auto-detect DB mode from hostname if not set
	if cfg.DBMode == "" {
		if strings.Contains(cfg.DatabaseURL, "neon.tech") {
			cfg.DBMode = "neon"
		} else {
			cfg.DBMode = "local"
		}
	}

	// Default Gmail OAuth to Google OAuth credentials if not set separately
	if cfg.GmailClientID == "" {
		cfg.GmailClientID = cfg.GoogleClientID
	}
	if cfg.GmailClientSecret == "" {
		cfg.GmailClientSecret = cfg.GoogleClientSecret
	}

	if strings.TrimSpace(cfg.JWTSecret) == "" {
		return nil, fmt.Errorf("JWT_SECRET must be set")
	}
	if len(cfg.JWTSecret) < 32 {
		return nil, fmt.Errorf("JWT_SECRET must be at least 32 characters")
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) (int, error) {
	if v := os.Getenv(key); v != "" {
		i, err := strconv.Atoi(v)
		if err != nil {
			return 0, fmt.Errorf("%s must be an integer: %w", key, err)
		}
		return i, nil
	}
	return fallback, nil
}

// getEnvIntPtr is like getEnvInt but returns nil when the variable isn't set at all.
// This lets callers distinguish "user didn't provide a value" from "user set it to 0",
// which matters when 0 is a perfectly valid configuration choice.
func getEnvIntPtr(key string) (*int, error) {
	v := os.Getenv(key)
	if v == "" {
		return nil, nil
	}
	i, err := strconv.Atoi(v)
	if err != nil {
		return nil, fmt.Errorf("%s must be an integer: %w", key, err)
	}
	return &i, nil
}

func getEnvDuration(key string, fallback time.Duration) (time.Duration, error) {
	if v := os.Getenv(key); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return 0, fmt.Errorf("%s must be a duration (e.g. 30m, 1h): %w", key, err)
		}
		return d, nil
	}
	return fallback, nil
}
