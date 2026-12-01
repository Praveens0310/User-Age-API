package config

import (
	"strings"
	"testing"
)

func setValidEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DB_DSN", "postgres://user:fake-password@localhost:5432/userdb?sslmode=disable")
	t.Setenv("API_KEY", "test-key")
	t.Setenv("PORT", "")
	t.Setenv("RATE_LIMIT_RPM", "")
}

func TestLoadConfigDefaults(t *testing.T) {
	setValidEnv(t)
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig() error: %v", err)
	}
	if cfg.Port != "3000" {
		t.Errorf("Port = %q, want 3000", cfg.Port)
	}
	if cfg.RateLimitRPM != DefaultRateLimitRPM {
		t.Errorf("RateLimitRPM = %d, want %d", cfg.RateLimitRPM, DefaultRateLimitRPM)
	}
}

func TestLoadConfigFailsWithoutDBDSN(t *testing.T) {
	setValidEnv(t)
	t.Setenv("DB_DSN", "")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("LoadConfig() succeeded without DB_DSN, want an error (no default credential)")
	} else if !strings.Contains(err.Error(), "DB_DSN") {
		t.Errorf("error %q does not mention DB_DSN", err.Error())
	}
}

func TestLoadConfigFailsWithoutAPIKey(t *testing.T) {
	setValidEnv(t)
	t.Setenv("API_KEY", "")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("LoadConfig() succeeded without API_KEY, want an error")
	} else if !strings.Contains(err.Error(), "API_KEY") {
		t.Errorf("error %q does not mention API_KEY", err.Error())
	}
}

func TestLoadConfigRateLimitParsing(t *testing.T) {
	setValidEnv(t)
	t.Setenv("RATE_LIMIT_RPM", "250")
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig() error: %v", err)
	}
	if cfg.RateLimitRPM != 250 {
		t.Errorf("RateLimitRPM = %d, want 250", cfg.RateLimitRPM)
	}

	t.Setenv("RATE_LIMIT_RPM", "not-a-number")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("LoadConfig() succeeded with invalid RATE_LIMIT_RPM, want an error")
	}

	t.Setenv("RATE_LIMIT_RPM", "0")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("LoadConfig() succeeded with RATE_LIMIT_RPM=0, want an error")
	}
}
