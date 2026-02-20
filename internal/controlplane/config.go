package controlplane

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	ListenAddr       string
	JWTSecret        string
	OrganizationID   string
	ActivationTokens []string
	PollIntervalSec  int
	AccessTokenTTL   time.Duration
	RefreshTokenTTL  time.Duration
	Version          string
}

func LoadConfig() Config {
	cfg := Config{
		ListenAddr:       envOrDefault("NETCONTROL_LISTEN_ADDR", ":8080"),
		JWTSecret:        envOrDefault("NETCONTROL_JWT_SECRET", "dev-secret-change-me"),
		OrganizationID:   envOrDefault("NETCONTROL_ORG_ID", "00000000-0000-0000-0000-000000000001"),
		PollIntervalSec:  envIntOrDefault("NETCONTROL_POLL_INTERVAL", 60),
		AccessTokenTTL:   envDurationOrDefault("NETCONTROL_JWT_ACCESS_EXPIRY", time.Hour),
		RefreshTokenTTL:  envDurationOrDefault("NETCONTROL_JWT_REFRESH_EXPIRY", 24*time.Hour),
		Version:          envOrDefault("NETCONTROL_VERSION", "0.1.0-poc"),
		ActivationTokens: parseActivationTokens(envOrDefault("NETCONTROL_ACTIVATION_TOKENS", "act_demo_token")),
	}

	if cfg.PollIntervalSec < 30 {
		cfg.PollIntervalSec = 30
	}

	return cfg
}

func parseActivationTokens(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		v := strings.TrimSpace(p)
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func envOrDefault(key, fallback string) string {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		return fallback
	}
	return val
}

func envIntOrDefault(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return v
}

func envDurationOrDefault(key string, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := time.ParseDuration(raw)
	if err != nil {
		return fallback
	}
	return v
}
