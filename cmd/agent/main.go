package main

import (
	"context"
	"flag"
	"log"
	"os"
	"strings"
	"time"

	"github.com/mdomore/netcontrol/internal/agent"
)

func main() {
	controlPlaneURL := flag.String("control-plane-url", envOrDefault("NETCONTROL_CONTROL_PLANE_URL", "http://127.0.0.1:8080"), "Control Plane base URL")
	activationToken := flag.String("activation-token", envOrDefault("NETCONTROL_ACTIVATION_TOKEN", "act_demo_token"), "Activation token")
	hostname := flag.String("hostname", envOrDefault("NETCONTROL_AGENT_HOSTNAME", ""), "Agent hostname (auto-detected if empty)")
	nftMode := flag.String("nft-mode", envOrDefault("NETCONTROL_NFT_MODE", "mock"), "nftables mode: mock, check, apply")
	backupDir := flag.String("backup-dir", envOrDefault("NETCONTROL_BACKUP_PATH", "/tmp/netcontrol/backups"), "Backup directory")
	httpTimeout := flag.Duration("http-timeout", envDurationOrDefault("NETCONTROL_HTTP_TIMEOUT", 15*time.Second), "HTTP timeout")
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
		NftMode:         strings.ToLower(strings.TrimSpace(*nftMode)),
		BackupDir:       *backupDir,
		HTTPTimeout:     *httpTimeout,
	}

	if cfg.NftMode == "" {
		cfg.NftMode = "mock"
	}

	if err := agent.Run(context.Background(), cfg); err != nil {
		log.Fatalf("agent run failed: %v", err)
	}
	log.Printf("agent run completed successfully")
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
		return fallback
	}
	return v
}
