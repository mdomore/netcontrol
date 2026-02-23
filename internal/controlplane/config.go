package controlplane

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	ListenAddr                  string
	DBPath                      string
	JWTSecret                   string
	OrganizationID              string
	ActivationTokens            []string
	ActivationTokenGroups       map[string]string
	ManagementAPITokens         []string
	ManagementAPIReadOnlyTokens []string
	PollIntervalSec             int
	AccessTokenTTL              time.Duration
	RefreshTokenTTL             time.Duration
	SSHAllowCIDRs               []string
	SSHPort                     int
	APIAllowCIDRs               []string
	APIPort                     int
	Version                     string
}

func LoadConfig() Config {
	cfg := Config{
		ListenAddr:                  envOrDefault("NETCONTROL_LISTEN_ADDR", ":8080"),
		DBPath:                      envOrDefault("NETCONTROL_DB_PATH", "./netcontrol.db"),
		JWTSecret:                   envOrDefault("NETCONTROL_JWT_SECRET", "dev-secret-change-me"),
		OrganizationID:              envOrDefault("NETCONTROL_ORG_ID", "00000000-0000-0000-0000-000000000001"),
		ActivationTokenGroups:       parseTokenGroupMap(envOrDefault("NETCONTROL_ACTIVATION_TOKEN_GROUPS", "")),
		ManagementAPITokens:         parseCSV(envOrDefault("NETCONTROL_MANAGEMENT_API_TOKENS", "netcontrol-dev-token")),
		ManagementAPIReadOnlyTokens: parseCSV(envOrDefault("NETCONTROL_MANAGEMENT_API_READONLY_TOKENS", "")),
		PollIntervalSec:             envIntOrDefault("NETCONTROL_POLL_INTERVAL", 60),
		AccessTokenTTL:              envDurationOrDefault("NETCONTROL_JWT_ACCESS_EXPIRY", time.Hour),
		RefreshTokenTTL:             envDurationOrDefault("NETCONTROL_JWT_REFRESH_EXPIRY", 24*time.Hour),
		SSHAllowCIDRs:               parseCSV(envOrDefault("NETCONTROL_SSH_ALLOW_CIDRS", "10.0.0.0/8,172.16.0.0/12,192.168.0.0/16")),
		SSHPort:                     envIntOrDefault("NETCONTROL_SSH_PORT", 22),
		APIAllowCIDRs:               parseCSV(envOrDefault("NETCONTROL_API_ALLOW_CIDRS", "10.0.0.0/8,172.16.0.0/12,192.168.0.0/16")),
		APIPort:                     envIntOrDefault("NETCONTROL_CONTROL_PLANE_API_PORT", 8080),
		Version:                     envOrDefault("NETCONTROL_VERSION", "0.1.0-poc"),
		ActivationTokens:            parseActivationTokens(envOrDefault("NETCONTROL_ACTIVATION_TOKENS", "act_demo_token")),
	}

	if cfg.PollIntervalSec < 30 {
		cfg.PollIntervalSec = 30
	}
	if cfg.SSHPort <= 0 || cfg.SSHPort > 65535 {
		cfg.SSHPort = 22
	}
	if cfg.APIPort <= 0 || cfg.APIPort > 65535 {
		cfg.APIPort = 8080
	}

	return cfg
}

func parseActivationTokens(raw string) []string {
	return parseCSV(raw)
}

func parseCSV(raw string) []string {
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

func parseTokenGroupMap(raw string) map[string]string {
	out := make(map[string]string)
	pairs := parseCSV(raw)
	for _, pair := range pairs {
		parts := strings.SplitN(pair, "=", 2)
		if len(parts) != 2 {
			continue
		}
		token := strings.TrimSpace(parts[0])
		group := strings.TrimSpace(parts[1])
		if token == "" || group == "" {
			continue
		}
		out[token] = group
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
