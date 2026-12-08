// Package config loads the typed application configuration exactly once at
// startup. Nothing else in the codebase should call os.Getenv directly: take
// what you need from *Config through the dependency container instead.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	// Port, TLS, CORS and the env-file loading stay in the template's main.go;
	// this struct holds only what the modules need.
	Environment string // development | staging | production

	// HTTP
	RequestTimeout  time.Duration
	RateLimitPerMin int // per IP on /api/v1 module routes; 0 disables

	// Database pools, keyed by the <KEY> in DB_<n>_NAME_<KEY> (see pkg/config).
	// APP      -> connects as app_user     (subject to RLS; every request)
	// PLATFORM -> connects as app_platform (BYPASSRLS; login, API-key lookup, provisioning)
	DBAppKey      string
	DBPlatformKey string
	DBMaxOpen     int
	DBMaxIdle     int
	DBMaxLifetime time.Duration

	// SecretKey is the template's SECRET_KEY; modules use it to encrypt
	// secrets at rest (e.g. webhook signing secrets).
	SecretKey string

	// Auth
	JWTSecret       []byte
	JWTIssuer       string
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration

	// How long a resolved membership (permissions + location scope) is cached
	// in-process. Role changes take effect after at most this long on other
	// instances; the instance that made the change invalidates immediately.
	MembershipCacheTTL time.Duration

	// Dev-only helpers (e.g. the credential encrypt/decrypt routes). Must be
	// false in production: the decrypt route reveals secrets.
	EnableUtilityRoutes bool
}

func (c *Config) IsProduction() bool { return c.Environment == "production" }

// Load reads the typed settings from the process environment. The template's
// main.go init() has already loaded ./.env and ./envs/.env-<environment>;
// loading them again here is a no-op for variables that are already set.
func Load() (*Config, error) {
	_ = godotenv.Load(".env")
	env := strings.ToLower(getenv("ENVIRONMENT", "development"))
	envFile := fmt.Sprintf("./envs/.env-%s", env)
	if _, err := os.Stat(envFile); err == nil {
		if err := godotenv.Load(envFile); err != nil {
			return nil, fmt.Errorf("load %s: %w", envFile, err)
		}
	}

	cfg := &Config{
		Environment:         env,
		RequestTimeout:      getDuration("REQUEST_TIMEOUT", 30*time.Second),
		RateLimitPerMin:     getInt("RATE_LIMIT_PER_MIN", 600),
		DBAppKey:            strings.ToUpper(getenv("DB_APP_KEY", "APP")),
		DBPlatformKey:       strings.ToUpper(getenv("DB_PLATFORM_KEY", "PLATFORM")),
		DBMaxOpen:           getInt("DB_MAX_OPEN_CONNS", 25),
		DBMaxIdle:           getInt("DB_MAX_IDLE_CONNS", 10),
		DBMaxLifetime:       getDuration("DB_CONN_MAX_LIFETIME", 30*time.Minute),
		SecretKey:           getenv("SECRET_KEY", ""),
		JWTSecret:           []byte(getenv("JWT_SECRET", "")),
		JWTIssuer:           getenv("JWT_ISSUER", "pos-mms"),
		AccessTokenTTL:      getDuration("ACCESS_TOKEN_TTL", 15*time.Minute),
		RefreshTokenTTL:     getDuration("REFRESH_TOKEN_TTL", 7*24*time.Hour),
		MembershipCacheTTL:  getDuration("MEMBERSHIP_CACHE_TTL", 30*time.Second),
		EnableUtilityRoutes: getBool("ENABLE_UTILITY_ROUTES", env == "development"),
	}
	return cfg, cfg.validate()
}

func (c *Config) validate() error {
	if len(c.JWTSecret) < 32 {
		return fmt.Errorf("JWT_SECRET must be set and at least 32 bytes long")
	}
	if c.IsProduction() && c.EnableUtilityRoutes {
		return fmt.Errorf("ENABLE_UTILITY_ROUTES must be false in production")
	}
	return nil
}

func getenv(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func getInt(key string, def int) int {
	if v, err := strconv.Atoi(getenv(key, "")); err == nil {
		return v
	}
	return def
}

func getBool(key string, def bool) bool {
	if v, err := strconv.ParseBool(getenv(key, "")); err == nil {
		return v
	}
	return def
}

func getDuration(key string, def time.Duration) time.Duration {
	if v, err := time.ParseDuration(getenv(key, "")); err == nil {
		return v
	}
	return def
}
