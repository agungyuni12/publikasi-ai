package config

import (
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

// Config holds runtime configuration sourced from environment variables.
type Config struct {
	Addr            string
	DBDSN           string
	StorageDir      string
	PublicBaseURL   string
	CookieSecure    bool
	AllowedOrigins  []string
	SessionLifetime time.Duration

	AIImageAPIURL string
	AIImageAPIKey string
	AIImageModel  string

	AITextAPIURL string
	AITextAPIKey string
	AITextModel  string

	PreviewLinksDirs []string
}

func Load() Config {
	cfg := Config{
		Addr:             env("APP_ADDR", ":8080"),
		StorageDir:       env("STORAGE_DIR", "./storage"),
		PublicBaseURL:    strings.TrimRight(env("PUBLIC_BASE_URL", "http://localhost:8080"), "/"),
		CookieSecure:     envBool("SESSION_COOKIE_SECURE", false),
		AllowedOrigins:   splitCSV(env("CORS_ALLOWED_ORIGINS", "http://localhost:5173,http://localhost:4173,http://localhost:8080")),
		SessionLifetime:  envDuration("SESSION_LIFETIME", 24*time.Hour),
		AIImageAPIURL:    env("AI_IMAGE_API_URL", ""),
		AIImageAPIKey:    env("AI_IMAGE_API_KEY", ""),
		AIImageModel:     env("AI_IMAGE_MODEL", ""),
		AITextAPIURL:     env("AI_TEXT_API_URL", ""),
		AITextAPIKey:     env("AI_TEXT_API_KEY", ""),
		AITextModel:      env("AI_TEXT_MODEL", ""),
		PreviewLinksDirs: filepath.SplitList(env("PREVIEW_LINKS_DIR", env("INDD_LINKS_DIR", ""))),
	}

	cfg.DBDSN = buildDSN()
	return cfg
}

func buildDSN() string {
	if dsn := os.Getenv("DB_DSN"); dsn != "" {
		return dsn
	}

	c := mysql.NewConfig()
	c.User = env("DB_USER", "root")
	c.Passwd = os.Getenv("DB_PASSWORD")
	c.Net = "tcp"
	c.Addr = env("DB_HOST", "127.0.0.1") + ":" + env("DB_PORT", "3306")
	c.DBName = env("DB_NAME", "publikasi_ai")
	c.ParseTime = true
	c.Collation = "utf8mb4_unicode_ci"
	c.Params = map[string]string{"charset": "utf8mb4"}
	return c.FormatDSN()
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

func envDuration(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return fallback
	}
	return d
}

func splitCSV(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// OriginAllowed reports whether the given origin is permitted for CORS.
func (c Config) OriginAllowed(origin string) bool {
	if origin == "" {
		return false
	}
	for _, allowed := range c.AllowedOrigins {
		if allowed == origin {
			return true
		}
		if allowed == "*" {
			return true
		}
		if u, err := url.Parse(allowed); err == nil && u.Host != "" && u.Host == origin {
			return true
		}
	}
	return false
}
