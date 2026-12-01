package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config holds all runtime configuration for the API.
//
// SECURITY (OWASP A07:2021 — Identification and Authentication Failures,
// A02:2021 — Cryptographic Failures): there are NO hardcoded secrets or
// default credentials anywhere in this package. DB_DSN and API_KEY must be
// supplied through the environment; the process refuses to start without
// them instead of silently falling back to a well-known password.
type Config struct {
	Port string
	// DBDSN is the PostgreSQL connection string, e.g.
	// postgres://user:password@localhost:5432/userdb?sslmode=disable
	DBDSN string
	// APIKey is the shared secret clients must send in the X-API-Key header.
	APIKey string
	// RateLimitRPM is the per-IP request budget per minute (env RATE_LIMIT_RPM).
	RateLimitRPM int
}

// DefaultRateLimitRPM is used when RATE_LIMIT_RPM is unset.
const DefaultRateLimitRPM = 100

// LoadConfig reads configuration from the environment and fails fast —
// returning an error instead of a half-working config — when a required
// secret is missing. Callers must abort startup on error.
func LoadConfig() (Config, error) {
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}

	dbDsn := os.Getenv("DB_DSN")
	if dbDsn == "" {
		return Config{}, fmt.Errorf("DB_DSN is not set: refusing to start with a default database credential; set DB_DSN in the environment (see .env.example)")
	}

	apiKey := os.Getenv("API_KEY")
	if apiKey == "" {
		return Config{}, fmt.Errorf("API_KEY is not set: refusing to start without an API key; set API_KEY in the environment (see .env.example)")
	}

	rpm := DefaultRateLimitRPM
	if raw := os.Getenv("RATE_LIMIT_RPM"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return Config{}, fmt.Errorf("RATE_LIMIT_RPM must be a positive integer, got %q", raw)
		}
		rpm = n
	}

	return Config{
		Port:         port,
		DBDSN:        dbDsn,
		APIKey:       apiKey,
		RateLimitRPM: rpm,
	}, nil
}
