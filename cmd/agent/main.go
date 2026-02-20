package main

import (
	"context"
	"flag"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mdomore/netcontrol/internal/agent"
)

func main() {
	controlPlaneURL := flag.String("control-plane-url", envOrDefault("NETCONTROL_CONTROL_PLANE_URL", "http://127.0.0.1:8080"), "Control Plane base URL")
	activationToken := flag.String("activation-token", envOrDefault("NETCONTROL_ACTIVATION_TOKEN", "act_demo_token"), "Activation token")
	hostname := flag.String("hostname", envOrDefault("NETCONTROL_AGENT_HOSTNAME", ""), "Agent hostname (auto-detected if empty)")
	nftMode := flag.String("nft-mode", defaultNftMode(), "nftables mode: mock, check, apply")
	backupDir := flag.String("backup-dir", envOrDefault("NETCONTROL_BACKUP_PATH", "/tmp/netcontrol/backups"), "Backup directory")
	stateFile := flag.String("state-file", envOrDefault("NETCONTROL_STATE_FILE", defaultStateFilePath()), "Persistent agent state file")
	pollInterval := flag.Duration("poll-interval", envDurationOrDefault("NETCONTROL_POLL_INTERVAL", 0), "Policy polling interval override (e.g. 30s, 1m)")
	httpTimeout := flag.Duration("http-timeout", envDurationOrDefault("NETCONTROL_HTTP_TIMEOUT", 15*time.Second), "HTTP timeout")
	runOnce := flag.Bool("once", envBoolOrDefault("NETCONTROL_RUN_ONCE", false), "Run one polling cycle then exit")
	forceApply := flag.Bool("force-apply", envBoolOrDefault("NETCONTROL_FORCE_APPLY", false), "Force one policy apply even when policy_id is unchanged")
	flag.Parse()

	if strings.TrimSpace(*hostname) == "" {
		h, err := os.Hostname()
		if err != nil {
			log.Fatalf("failed to detect hostname: %v", err)
		}
		*hostname = h
	}

	cfg := agent.Config{
		ControlPlaneURL: strings.TrimRight(*controlPlaneURL, "/"),
		ActivationToken: *activationToken,
		Hostname:        *hostname,
		PollInterval:    *pollInterval,
		NftMode:         strings.ToLower(strings.TrimSpace(*nftMode)),
		BackupDir:       *backupDir,
		StateFile:       *stateFile,
		HTTPTimeout:     *httpTimeout,
		RunOnce:         *runOnce,
		ForceApply:      *forceApply,
	}

	if cfg.NftMode == "" {
		cfg.NftMode = "mock"
	}

	if err := agent.Run(context.Background(), cfg); err != nil {
		log.Fatalf("agent run failed: %v", err)
	}
	if cfg.RunOnce {
		log.Printf("agent run completed successfully")
	} else {
		log.Printf("agent stopped")
	}
}

func defaultNftMode() string {
	nc := strings.TrimSpace(os.Getenv("NETCONTROL_NFT_MODE"))
	legacy := strings.TrimSpace(os.Getenv("NFT_MODE"))

	if nc != "" && legacy != "" && !strings.EqualFold(nc, legacy) {
		log.Printf("warning: NETCONTROL_NFT_MODE=%q overrides NFT_MODE=%q", nc, legacy)
	}
	if nc != "" {
		return nc
	}
	if legacy != "" {
		return legacy
	}
	return "mock"
}

func defaultStateFilePath() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ".netcontrol/agent-state.json"
	}
	return filepath.Join(home, ".netcontrol", "agent-state.json")
}

func envOrDefault(key, fallback string) string {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		return fallback
	}
	return val
}

func envDurationOrDefault(key string, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := time.ParseDuration(raw)
	if err != nil {
		seconds, convErr := time.ParseDuration(raw + "s")
		if convErr != nil {
			return fallback
		}
		return seconds
	}
	return v
}

func envBoolOrDefault(key string, fallback bool) bool {
	raw := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if raw == "" {
		return fallback
	}
	switch raw {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}
