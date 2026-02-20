package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/mdomore/netcontrol/internal/shared"
)

type Config struct {
	ControlPlaneURL string
	ActivationToken string
	Hostname        string
	PollInterval    time.Duration
	NftMode         string
	BackupDir       string
	HTTPTimeout     time.Duration
}

type registrationState struct {
	AgentID     string
	AccessToken string
}

func Run(ctx context.Context, cfg Config) error {
	state, err := register(ctx, cfg)
	if err != nil {
		return fmt.Errorf("registration failed: %w", err)
	}

	policy, unchanged, err := pullPolicy(ctx, cfg, state.AccessToken, "")
	if err != nil {
		return fmt.Errorf("policy pull failed: %w", err)
	}
	if unchanged {
		return nil
	}

	validationErr := validatePolicy(policy)
	checksum := ""
	applyErrors := make([]shared.StatusError, 0)

	startApply := time.Now()
	if validationErr != nil {
		applyErrors = append(applyErrors, shared.StatusError{
			Code:      "POLICY_VALIDATION_FAILED",
			Message:   validationErr.Error(),
			Severity:  "error",
			Timestamp: time.Now().UTC().Format(time.RFC3339),
		})
	} else {
		var applyErr error
		checksum, applyErrors, applyErr = applyPolicy(cfg, policy)
		if applyErr != nil {
			applyErrors = append(applyErrors, shared.StatusError{
				Code:      "NFTABLES_APPLY_FAILED",
				Message:   applyErr.Error(),
				Severity:  "error",
				Timestamp: time.Now().UTC().Format(time.RFC3339),
			})
		}
	}
	execMS := int(time.Since(startApply).Milliseconds())

	report := shared.StatusReport{
		AgentID:   state.AgentID,
		PolicyID:  policy.PolicyID,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Status:    "success",
		AppliedAt: time.Now().UTC().Format(time.RFC3339),
		Checksum:  checksum,
		Metrics: shared.StatusMetrics{
			RulesApplied:    len(policy.Rules),
			RulesFailed:     0,
			ExecutionTimeMS: execMS,
		},
		Errors: applyErrors,
	}

	if len(applyErrors) > 0 {
		report.Status = "failure"
		report.Metrics.RulesFailed = len(policy.Rules)
		report.Metrics.RulesApplied = 0
	}

	if err := sendStatus(ctx, cfg, state.AccessToken, report); err != nil {
		return fmt.Errorf("status report failed: %w", err)
	}

	return nil
}

func register(ctx context.Context, cfg Config) (registrationState, error) {
	req := shared.RegistrationRequest{
		Hostname: cfg.Hostname,
		OS: shared.OSInfo{
			Distribution: runtimeCommand("uname", "-s"),
			Version:      runtimeCommand("uname", "-r"),
			Kernel:       runtimeCommand("uname", "-v"),
		},
		Network: shared.NetworkInfo{
			Interfaces: []shared.NetworkInterface{},
		},
		Nftables: shared.NftablesInfo{
			Version:   nftVersion(),
			Available: nftExists(),
		},
		ActivationToken: cfg.ActivationToken,
	}

	body, err := json.Marshal(req)
	if err != nil {
		return registrationState{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(cfg.ControlPlaneURL, "/")+"/v1/auth/register", bytes.NewReader(body))
	if err != nil {
		return registrationState{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: cfg.HTTPTimeout}
	resp, err := client.Do(httpReq)
	if err != nil {
		return registrationState{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		payload, _ := io.ReadAll(resp.Body)
		return registrationState{}, fmt.Errorf("unexpected registration status %d: %s", resp.StatusCode, string(payload))
	}

	var regResp shared.RegistrationResponse
	if err := json.NewDecoder(resp.Body).Decode(&regResp); err != nil {
		return registrationState{}, err
	}

	return registrationState{
		AgentID:     regResp.AgentID,
		AccessToken: regResp.AccessToken,
	}, nil
}

func pullPolicy(ctx context.Context, cfg Config, accessToken, lastPolicyID string) (shared.Policy, bool, error) {
	url := strings.TrimRight(cfg.ControlPlaneURL, "/") + "/v1/config/pull"
	if lastPolicyID != "" {
		url += "?last_policy_id=" + lastPolicyID
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return shared.Policy{}, false, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+accessToken)

	client := &http.Client{Timeout: cfg.HTTPTimeout}
	resp, err := client.Do(httpReq)
	if err != nil {
		return shared.Policy{}, false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		return shared.Policy{}, true, nil
	}
	if resp.StatusCode != http.StatusOK {
		payload, _ := io.ReadAll(resp.Body)
		return shared.Policy{}, false, fmt.Errorf("unexpected pull status %d: %s", resp.StatusCode, string(payload))
	}

	var policy shared.Policy
	if err := json.NewDecoder(resp.Body).Decode(&policy); err != nil {
		return shared.Policy{}, false, err
	}

	return policy, false, nil
}

func validatePolicy(policy shared.Policy) error {
	if policy.PolicyID == "" {
		return errors.New("policy_id is required")
	}
	if policy.Version == "" {
		return errors.New("version is required")
	}
	if policy.OrganizationID == "" {
		return errors.New("organization_id is required")
	}
	if policy.DefaultPolicy.Input == "" || policy.DefaultPolicy.Output == "" || policy.DefaultPolicy.Forward == "" {
		return errors.New("default_policy input/forward/output are required")
	}
	return nil
}

func applyPolicy(cfg Config, policy shared.Policy) (string, []shared.StatusError, error) {
	nftConfig := renderNftablesPolicy(policy)
	sum := sha256.Sum256([]byte(nftConfig))
	checksum := hex.EncodeToString(sum[:])

	tempFile, err := os.CreateTemp("", "netcontrol-policy-*.nft")
	if err != nil {
		return "", nil, err
	}
	defer os.Remove(tempFile.Name())
	if _, err := tempFile.WriteString(nftConfig); err != nil {
		tempFile.Close()
		return "", nil, err
	}
	if err := tempFile.Close(); err != nil {
		return "", nil, err
	}

	warnings := make([]shared.StatusError, 0)
	if !nftExists() {
		warnings = append(warnings, shared.StatusError{
			Code:      "NFTABLES_NOT_FOUND",
			Message:   "nft binary not found; policy apply skipped in POC mode",
			Severity:  "warning",
			Timestamp: time.Now().UTC().Format(time.RFC3339),
		})
		return checksum, warnings, nil
	}

	switch cfg.NftMode {
	case "mock":
		warnings = append(warnings, shared.StatusError{
			Code:      "NFTABLES_MOCK_MODE",
			Message:   "nftables execution skipped (mock mode)",
			Severity:  "warning",
			Timestamp: time.Now().UTC().Format(time.RFC3339),
		})
		return checksum, warnings, nil
	case "check":
		if err := runNftCommand("-c", "-f", tempFile.Name()); err != nil {
			return checksum, warnings, err
		}
		return checksum, warnings, nil
	case "apply":
		if err := runNftCommand("-c", "-f", tempFile.Name()); err != nil {
			return checksum, warnings, err
		}
		if err := backupRuleset(cfg.BackupDir); err != nil {
			warnings = append(warnings, shared.StatusError{
				Code:      "BACKUP_FAILED",
				Message:   "failed to back up current ruleset: " + err.Error(),
				Severity:  "warning",
				Timestamp: time.Now().UTC().Format(time.RFC3339),
			})
		}
		if err := runNftCommand("-f", tempFile.Name()); err != nil {
			return checksum, warnings, err
		}
		return checksum, warnings, nil
	default:
		return "", warnings, fmt.Errorf("invalid nft mode %q (supported: mock, check, apply)", cfg.NftMode)
	}
}

func sendStatus(ctx context.Context, cfg Config, accessToken string, report shared.StatusReport) error {
	body, err := json.Marshal(report)
	if err != nil {
		return err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(cfg.ControlPlaneURL, "/")+"/v1/status/report", bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Authorization", "Bearer "+accessToken)
	httpReq.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: cfg.HTTPTimeout}
	resp, err := client.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		payload, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("unexpected status report response %d: %s", resp.StatusCode, string(payload))
	}
	return nil
}

func renderNftablesPolicy(policy shared.Policy) string {
	rulesByChain := map[string][]shared.Rule{
		"input":   {},
		"forward": {},
		"output":  {},
	}
	for _, rule := range policy.Rules {
		chain := strings.ToLower(strings.TrimSpace(rule.Chain))
		if _, ok := rulesByChain[chain]; !ok {
			continue
		}
		rulesByChain[chain] = append(rulesByChain[chain], rule)
	}

	lines := []string{
		"table inet netcontrol {",
		renderChain("input", policy.DefaultPolicy.Input, rulesByChain["input"]),
		renderChain("forward", policy.DefaultPolicy.Forward, rulesByChain["forward"]),
		renderChain("output", policy.DefaultPolicy.Output, rulesByChain["output"]),
		"}",
	}
	return strings.Join(lines, "\n")
}

func renderChain(chainName, policyAction string, rules []shared.Rule) string {
	var hook string
	switch chainName {
	case "input":
		hook = "input"
	case "forward":
		hook = "forward"
	default:
		hook = "output"
	}

	lines := []string{
		fmt.Sprintf("  chain %s {", chainName),
		fmt.Sprintf("    type filter hook %s priority 0; policy %s;", hook, policyAction),
	}

	for _, rule := range rules {
		service := "tcp dport 443"
		if strings.EqualFold(rule.Service.Value, "svc_ssh") {
			service = "tcp dport 22"
		}
		action := strings.ToLower(strings.TrimSpace(rule.Action))
		if action == "" {
			action = "drop"
		}
		lines = append(lines, fmt.Sprintf("    %s %s comment \"%s\";", service, action, rule.ID))
	}

	lines = append(lines, "  }")
	return strings.Join(lines, "\n")
}

func backupRuleset(dir string) error {
	if strings.TrimSpace(dir) == "" {
		return errors.New("backup directory is empty")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	filename := filepath.Join(dir, "backup_"+time.Now().UTC().Format("20060102_150405")+".nft")
	cmd := exec.Command("nft", "list", "ruleset")
	out, err := cmd.Output()
	if err != nil {
		return err
	}
	return os.WriteFile(filename, out, 0o600)
}

func runNftCommand(args ...string) error {
	cmd := exec.Command("nft", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("nft %v failed: %w: %s", args, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func nftExists() bool {
	_, err := exec.LookPath("nft")
	return err == nil
}

func nftVersion() string {
	if !nftExists() {
		return ""
	}
	cmd := exec.Command("nft", "--version")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func runtimeCommand(cmdName string, args ...string) string {
	cmd := exec.Command(cmdName, args...)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
