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
	"log"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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
	StateFile       string
	HTTPTimeout     time.Duration
	RunOnce         bool
	ForceApply      bool
	LockoutCheck    bool
	ManagementCIDRs []string
	SSHPort         int
	RequireAPIPort  bool
	APIPort         int
}

type registrationState struct {
	AgentID           string
	AccessToken       string
	RefreshToken      string
	PollInterval      time.Duration
	LastPolicyID      string
	ForceApplyPending bool
}

func Run(ctx context.Context, cfg Config) error {
	state, loaded, err := loadState(cfg.StateFile)
	if err != nil {
		log.Printf("warning: failed to load state file: %v", err)
	}
	if loaded {
		log.Printf("loaded persisted agent state agent_id=%s", state.AgentID)
	} else {
		state, err = register(ctx, cfg)
		if err != nil {
			return fmt.Errorf("registration failed: %w", err)
		}
		if err := saveState(cfg.StateFile, state); err != nil {
			log.Printf("warning: failed to persist registration state: %v", err)
		}
	}

	if cfg.PollInterval > 0 {
		state.PollInterval = cfg.PollInterval
	}
	state.ForceApplyPending = cfg.ForceApply
	if state.PollInterval <= 0 {
		state.PollInterval = 60 * time.Second
	}
	if err := saveState(cfg.StateFile, state); err != nil {
		log.Printf("warning: failed to persist poll interval override: %v", err)
	}

	if cfg.RunOnce {
		if err := runPollCycle(ctx, cfg, &state); err != nil {
			if errors.Is(err, errSessionInvalid) {
				if recoverErr := recoverSession(ctx, cfg, &state, err); recoverErr != nil {
					return recoverErr
				}
				return runPollCycle(ctx, cfg, &state)
			}
			return err
		}
		return nil
	}

	log.Printf("agent polling loop started interval=%s", state.PollInterval)
	if err := runPollCycle(ctx, cfg, &state); err != nil {
		if errors.Is(err, errSessionInvalid) {
			if recoverErr := recoverSession(ctx, cfg, &state, err); recoverErr != nil {
				log.Printf("poll cycle failed: %v", recoverErr)
			}
		} else {
			log.Printf("poll cycle failed: %v", err)
		}
	}

	ticker := time.NewTicker(state.PollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := runPollCycle(ctx, cfg, &state); err != nil {
				if errors.Is(err, errSessionInvalid) {
					if recoverErr := recoverSession(ctx, cfg, &state, err); recoverErr != nil {
						log.Printf("poll cycle failed: %v", recoverErr)
					}
				} else {
					log.Printf("poll cycle failed: %v", err)
				}
			}
		}
	}
}

var errUnauthorized = errors.New("unauthorized")
var errAgentNotFound = errors.New("agent not found")
var errSessionInvalid = errors.New("session invalid")
var errLockoutRisk = errors.New("lockout risk detected")

func runPollCycle(ctx context.Context, cfg Config, state *registrationState) error {
	policy, unchanged, err := pullPolicy(ctx, cfg, state.AccessToken, state.LastPolicyID)
	if errors.Is(err, errAgentNotFound) {
		return fmt.Errorf("%w: control plane does not recognize current agent session", errSessionInvalid)
	}
	if errors.Is(err, errUnauthorized) {
		if refreshErr := refreshAccessToken(ctx, cfg, state); refreshErr != nil {
			return fmt.Errorf("%w: policy pull unauthorized and refresh failed: %v", errSessionInvalid, refreshErr)
		}
		policy, unchanged, err = pullPolicy(ctx, cfg, state.AccessToken, state.LastPolicyID)
		if errors.Is(err, errAgentNotFound) {
			return fmt.Errorf("%w: control plane does not recognize refreshed session", errSessionInvalid)
		}
	}
	if err != nil {
		return fmt.Errorf("policy pull failed: %w", err)
	}
	if unchanged {
		if !state.ForceApplyPending {
			if state.LastPolicyID != "" {
				log.Printf("policy unchanged policy_id=%s (no apply needed)", state.LastPolicyID)
			} else {
				log.Printf("policy unchanged (no apply needed)")
			}
			return nil
		}

		log.Printf("policy unchanged but force-apply requested; fetching full policy for re-apply")
		policy, unchanged, err = pullPolicy(ctx, cfg, state.AccessToken, "")
		if errors.Is(err, errUnauthorized) {
			if refreshErr := refreshAccessToken(ctx, cfg, state); refreshErr != nil {
				return fmt.Errorf("%w: force-apply pull unauthorized and refresh failed: %v", errSessionInvalid, refreshErr)
			}
			policy, unchanged, err = pullPolicy(ctx, cfg, state.AccessToken, "")
			if errors.Is(err, errAgentNotFound) {
				return fmt.Errorf("%w: control plane does not recognize refreshed session during force-apply", errSessionInvalid)
			}
		}
		if err != nil {
			return fmt.Errorf("force-apply pull failed: %w", err)
		}
		if unchanged {
			return fmt.Errorf("force-apply failed: control plane returned not modified unexpectedly")
		}
		state.ForceApplyPending = false
	}

	report := processPolicy(state.AgentID, cfg, policy)
	if err := sendStatus(ctx, cfg, state.AccessToken, report); errors.Is(err, errUnauthorized) {
		if refreshErr := refreshAccessToken(ctx, cfg, state); refreshErr != nil {
			return fmt.Errorf("%w: status report unauthorized and refresh failed: %v", errSessionInvalid, refreshErr)
		}
		if retryErr := sendStatus(ctx, cfg, state.AccessToken, report); retryErr != nil {
			return fmt.Errorf("status report retry failed: %w", retryErr)
		}
	} else if err != nil {
		return fmt.Errorf("status report failed: %w", err)
	}

	if report.Status == "success" {
		state.LastPolicyID = policy.PolicyID
		if err := saveState(cfg.StateFile, *state); err != nil {
			log.Printf("warning: failed to persist state after policy cycle: %v", err)
		}
	} else {
		return fmt.Errorf("policy processing failed: %s", summarizeErrors(report.Errors))
	}
	log.Printf("policy processed policy_id=%s status=%s", report.PolicyID, report.Status)
	return nil
}

func recoverSession(ctx context.Context, cfg Config, state *registrationState, reason error) error {
	if strings.TrimSpace(cfg.ActivationToken) == "" {
		return fmt.Errorf("%v; activation token not provided for re-registration", reason)
	}

	log.Printf("session invalid, attempting re-registration")
	newState, err := register(ctx, cfg)
	if err != nil {
		return fmt.Errorf("%v; re-registration failed: %w", reason, err)
	}
	newState.LastPolicyID = ""
	if cfg.PollInterval > 0 {
		newState.PollInterval = cfg.PollInterval
	}

	*state = newState
	if err := saveState(cfg.StateFile, *state); err != nil {
		log.Printf("warning: failed to persist recovered session: %v", err)
	}
	return nil
}

func processPolicy(agentID string, cfg Config, policy shared.Policy) shared.StatusReport {
	log.Printf("applying policy policy_id=%s mode=%s rules=%d", policy.PolicyID, strings.ToLower(strings.TrimSpace(cfg.NftMode)), len(policy.Rules))

	validationErr := validatePolicy(policy, cfg)
	checksum := ""
	applyErrors := make([]shared.StatusError, 0)

	startApply := time.Now()
	if validationErr != nil {
		code := "POLICY_VALIDATION_FAILED"
		if errors.Is(validationErr, errLockoutRisk) {
			code = "LOCKOUT_RISK_DETECTED"
		}
		applyErrors = append(applyErrors, shared.StatusError{
			Code:      code,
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
		AgentID:   agentID,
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

	if hasErrorSeverity(applyErrors) {
		report.Status = "failure"
		report.Metrics.RulesFailed = len(policy.Rules)
		report.Metrics.RulesApplied = 0
		log.Printf("policy apply failed policy_id=%s errors=%s", policy.PolicyID, summarizeErrors(applyErrors))
	} else {
		log.Printf("policy applied policy_id=%s checksum=%s rules=%d elapsed_ms=%d", policy.PolicyID, checksum, report.Metrics.RulesApplied, report.Metrics.ExecutionTimeMS)
	}
	return report
}

func hasErrorSeverity(items []shared.StatusError) bool {
	for _, item := range items {
		switch strings.ToLower(strings.TrimSpace(item.Severity)) {
		case "error", "critical":
			return true
		}
	}
	return false
}

func summarizeErrors(items []shared.StatusError) string {
	if len(items) == 0 {
		return "unknown error"
	}

	parts := make([]string, 0, len(items))
	for _, item := range items {
		code := strings.TrimSpace(item.Code)
		msg := strings.TrimSpace(item.Message)
		if code != "" && msg != "" {
			parts = append(parts, code+": "+msg)
			continue
		}
		if msg != "" {
			parts = append(parts, msg)
			continue
		}
		if code != "" {
			parts = append(parts, code)
		}
	}
	if len(parts) == 0 {
		return "unknown error"
	}
	return strings.Join(parts, " | ")
}

func register(ctx context.Context, cfg Config) (registrationState, error) {
	if strings.TrimSpace(cfg.ActivationToken) == "" {
		return registrationState{}, errors.New("activation token is required for registration")
	}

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

	pollInterval := 60 * time.Second
	if regResp.PollIntervalSeconds > 0 {
		pollInterval = time.Duration(regResp.PollIntervalSeconds) * time.Second
	}

	return registrationState{
		AgentID:      regResp.AgentID,
		AccessToken:  regResp.AccessToken,
		RefreshToken: regResp.RefreshToken,
		PollInterval: pollInterval,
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
	if resp.StatusCode == http.StatusUnauthorized {
		return shared.Policy{}, false, errUnauthorized
	}
	if resp.StatusCode == http.StatusNotFound {
		return shared.Policy{}, false, errAgentNotFound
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

func refreshAccessToken(ctx context.Context, cfg Config, state *registrationState) error {
	if state.RefreshToken == "" {
		return errors.New("missing refresh token")
	}

	reqBody, err := json.Marshal(shared.RefreshRequest{
		RefreshToken: state.RefreshToken,
	})
	if err != nil {
		return err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(cfg.ControlPlaneURL, "/")+"/v1/auth/refresh", bytes.NewReader(reqBody))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: cfg.HTTPTimeout}
	resp, err := client.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		payload, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("refresh rejected: %s", string(payload))
	}
	if resp.StatusCode == http.StatusNotFound {
		return errAgentNotFound
	}
	if resp.StatusCode != http.StatusOK {
		payload, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("unexpected refresh status %d: %s", resp.StatusCode, string(payload))
	}

	var refreshResp shared.RefreshResponse
	if err := json.NewDecoder(resp.Body).Decode(&refreshResp); err != nil {
		return err
	}
	if refreshResp.AccessToken == "" {
		return errors.New("refresh response missing access_token")
	}

	state.AccessToken = refreshResp.AccessToken
	if err := saveState(cfg.StateFile, *state); err != nil {
		log.Printf("warning: failed to persist refreshed token: %v", err)
	}
	log.Printf("access token refreshed agent_id=%s", state.AgentID)
	return nil
}

type persistedState struct {
	AgentID             string `json:"agent_id"`
	AccessToken         string `json:"access_token"`
	RefreshToken        string `json:"refresh_token"`
	PollIntervalSeconds int    `json:"poll_interval_seconds"`
	LastPolicyID        string `json:"last_policy_id"`
	UpdatedAt           string `json:"updated_at"`
}

func loadState(path string) (registrationState, bool, error) {
	if strings.TrimSpace(path) == "" {
		return registrationState{}, false, nil
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return registrationState{}, false, nil
		}
		return registrationState{}, false, err
	}

	var st persistedState
	if err := json.Unmarshal(raw, &st); err != nil {
		return registrationState{}, false, err
	}
	if st.AgentID == "" || st.AccessToken == "" || st.RefreshToken == "" {
		return registrationState{}, false, errors.New("state file missing required fields")
	}

	pollInterval := 60 * time.Second
	if st.PollIntervalSeconds > 0 {
		pollInterval = time.Duration(st.PollIntervalSeconds) * time.Second
	}

	return registrationState{
		AgentID:      st.AgentID,
		AccessToken:  st.AccessToken,
		RefreshToken: st.RefreshToken,
		PollInterval: pollInterval,
		LastPolicyID: st.LastPolicyID,
	}, true, nil
}

func saveState(path string, state registrationState) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	if state.AgentID == "" || state.AccessToken == "" || state.RefreshToken == "" {
		return errors.New("cannot persist incomplete registration state")
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}

	payload := persistedState{
		AgentID:             state.AgentID,
		AccessToken:         state.AccessToken,
		RefreshToken:        state.RefreshToken,
		PollIntervalSeconds: int(state.PollInterval.Seconds()),
		LastPolicyID:        state.LastPolicyID,
		UpdatedAt:           time.Now().UTC().Format(time.RFC3339),
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	tempPath := path + ".tmp"
	if err := os.WriteFile(tempPath, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tempPath, path)
}

func validatePolicy(policy shared.Policy, cfg Config) error {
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
	if cfg.LockoutCheck {
		if err := validateLockoutProtection(policy, cfg); err != nil {
			return fmt.Errorf("%w: %v", errLockoutRisk, err)
		}
	}
	return nil
}

func validateLockoutProtection(policy shared.Policy, cfg Config) error {
	requiredPorts := []int{cfg.SSHPort}
	if cfg.RequireAPIPort {
		requiredPorts = append(requiredPorts, cfg.APIPort)
	}

	mgmtPrefixes, err := parseManagementCIDRs(cfg.ManagementCIDRs)
	if err != nil {
		return err
	}

	serviceByID := make(map[string]shared.ServiceObject, len(policy.Objects.Service))
	for _, svc := range policy.Objects.Service {
		serviceByID[strings.TrimSpace(svc.ID)] = svc
	}
	networkByID := make(map[string]shared.NetworkObject, len(policy.Objects.Network))
	for _, obj := range policy.Objects.Network {
		networkByID[strings.TrimSpace(obj.ID)] = obj
	}

	for _, port := range requiredPorts {
		if port <= 0 {
			continue
		}
		if hasInputAcceptForPort(policy.Rules, mgmtPrefixes, serviceByID, networkByID, port) {
			continue
		}
		return fmt.Errorf("no input accept rule protects management access for tcp/%d from configured management CIDRs", port)
	}

	return nil
}

func parseManagementCIDRs(items []string) ([]netip.Prefix, error) {
	out := make([]netip.Prefix, 0, len(items))
	for _, raw := range items {
		clean := strings.TrimSpace(raw)
		if clean == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(clean)
		if err != nil {
			return nil, fmt.Errorf("invalid management CIDR %q: %w", clean, err)
		}
		out = append(out, prefix.Masked())
	}
	if len(out) == 0 {
		return nil, errors.New("management CIDRs are required when lockout check is enabled")
	}
	return out, nil
}

func hasInputAcceptForPort(
	rules []shared.Rule,
	mgmtPrefixes []netip.Prefix,
	serviceByID map[string]shared.ServiceObject,
	networkByID map[string]shared.NetworkObject,
	port int,
) bool {
	for _, rule := range rules {
		if strings.ToLower(strings.TrimSpace(rule.Chain)) != "input" {
			continue
		}
		if strings.ToLower(strings.TrimSpace(rule.Action)) != "accept" {
			continue
		}
		if !sourceAllowsManagement(rule.Source, networkByID, mgmtPrefixes) {
			continue
		}
		if !destinationAllowsSelf(rule.Destination) {
			continue
		}
		if !serviceAllowsPort(rule.Service, serviceByID, port) {
			continue
		}
		return true
	}
	return false
}

func sourceAllowsManagement(source shared.ObjectRef, networkByID map[string]shared.NetworkObject, mgmtPrefixes []netip.Prefix) bool {
	sourceType := strings.ToLower(strings.TrimSpace(source.Type))
	switch sourceType {
	case "", "any":
		return true
	case "network":
		return networkExpressionOverlapsManagement(source.Value, mgmtPrefixes)
	case "object":
		obj, ok := networkByID[strings.TrimSpace(source.Value)]
		if !ok {
			return false
		}
		for _, value := range obj.Values {
			if networkExpressionOverlapsManagement(value, mgmtPrefixes) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func destinationAllowsSelf(dest shared.ObjectRef) bool {
	switch strings.ToLower(strings.TrimSpace(dest.Type)) {
	case "", "any":
		return true
	default:
		return false
	}
}

func serviceAllowsPort(serviceRef shared.ObjectRef, serviceByID map[string]shared.ServiceObject, requiredPort int) bool {
	serviceType := strings.ToLower(strings.TrimSpace(serviceRef.Type))
	switch serviceType {
	case "", "any":
		return true
	case "object":
		svc, ok := serviceByID[strings.TrimSpace(serviceRef.Value)]
		if !ok {
			return false
		}
		protocol := strings.ToLower(strings.TrimSpace(svc.Protocol))
		if protocol != "" && protocol != "tcp" && protocol != "all" {
			return false
		}
		if len(svc.Ports) == 0 {
			return protocol == "all"
		}
		for _, token := range svc.Ports {
			if portTokenMatchesRequired(token, requiredPort) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func portTokenMatchesRequired(token string, requiredPort int) bool {
	clean := strings.TrimSpace(token)
	if clean == "" {
		return false
	}
	if strings.Contains(clean, "-") {
		parts := strings.SplitN(clean, "-", 2)
		if len(parts) != 2 {
			return false
		}
		start, errStart := strconv.Atoi(strings.TrimSpace(parts[0]))
		end, errEnd := strconv.Atoi(strings.TrimSpace(parts[1]))
		if errStart != nil || errEnd != nil {
			return false
		}
		if start > end {
			start, end = end, start
		}
		return requiredPort >= start && requiredPort <= end
	}
	value, err := strconv.Atoi(clean)
	if err != nil {
		return false
	}
	return value == requiredPort
}

func networkExpressionOverlapsManagement(expr string, mgmtPrefixes []netip.Prefix) bool {
	clean := strings.TrimSpace(expr)
	if clean == "" {
		return false
	}

	if strings.Contains(clean, "/") {
		prefix, err := netip.ParsePrefix(clean)
		if err != nil {
			return false
		}
		prefix = prefix.Masked()
		for _, mgmt := range mgmtPrefixes {
			if prefixesOverlap(prefix, mgmt) {
				return true
			}
		}
		return false
	}

	if strings.Contains(clean, "-") {
		parts := strings.SplitN(clean, "-", 2)
		if len(parts) != 2 {
			return false
		}
		start, errStart := netip.ParseAddr(strings.TrimSpace(parts[0]))
		end, errEnd := netip.ParseAddr(strings.TrimSpace(parts[1]))
		if errStart != nil || errEnd != nil || start.Is4() != end.Is4() {
			return false
		}
		if start.Compare(end) > 0 {
			start, end = end, start
		}
		for _, mgmt := range mgmtPrefixes {
			mStart := mgmt.Masked().Addr()
			if !mStart.IsValid() || mStart.Is4() != start.Is4() {
				continue
			}
			if addrInRange(mStart, start, end) || mgmt.Contains(start) || mgmt.Contains(end) {
				return true
			}
		}
		return false
	}

	addr, err := netip.ParseAddr(clean)
	if err != nil {
		return false
	}
	for _, mgmt := range mgmtPrefixes {
		if mgmt.Contains(addr) {
			return true
		}
	}
	return false
}

func prefixesOverlap(a, b netip.Prefix) bool {
	return a.Contains(b.Addr()) || b.Contains(a.Addr())
}

func addrInRange(addr, start, end netip.Addr) bool {
	if addr.Compare(start) < 0 {
		return false
	}
	return addr.Compare(end) <= 0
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
		log.Printf("nft apply skipped in mock mode policy_id=%s", policy.PolicyID)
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
		log.Printf("nft syntax check passed policy_id=%s file=%s", policy.PolicyID, tempFile.Name())
		return checksum, warnings, nil
	case "apply":
		if err := runNftCommand("-c", "-f", tempFile.Name()); err != nil {
			return checksum, warnings, err
		}
		backupPath, backupErr := backupRuleset(cfg.BackupDir)
		if backupErr != nil {
			warnings = append(warnings, shared.StatusError{
				Code:      "BACKUP_FAILED",
				Message:   "failed to back up current ruleset: " + backupErr.Error(),
				Severity:  "warning",
				Timestamp: time.Now().UTC().Format(time.RFC3339),
			})
		}
		if err := deleteNetcontrolTableIfExists(); err != nil {
			warnings = append(warnings, shared.StatusError{
				Code:      "TABLE_RESET_FAILED",
				Message:   "failed to reset netcontrol table before apply: " + err.Error(),
				Severity:  "warning",
				Timestamp: time.Now().UTC().Format(time.RFC3339),
			})
		} else {
			log.Printf("reset nft table inet/netcontrol before apply policy_id=%s", policy.PolicyID)
		}
		if err := runNftCommand("-f", tempFile.Name()); err != nil {
			if backupPath != "" {
				if rollbackErr := runNftCommand("-f", backupPath); rollbackErr != nil {
					warnings = append(warnings, shared.StatusError{
						Code:      "ROLLBACK_FAILED",
						Message:   "failed to restore backup after apply failure: " + rollbackErr.Error(),
						Severity:  "critical",
						Timestamp: time.Now().UTC().Format(time.RFC3339),
					})
				}
			}
			return checksum, warnings, err
		}
		log.Printf("nft apply succeeded policy_id=%s checksum=%s", policy.PolicyID, checksum)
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

	if resp.StatusCode == http.StatusUnauthorized {
		return errUnauthorized
	}
	if resp.StatusCode != http.StatusOK {
		payload, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("unexpected status report response %d: %s", resp.StatusCode, string(payload))
	}
	log.Printf("status report sent policy_id=%s status=%s", report.PolicyID, report.Status)
	return nil
}

func renderNftablesPolicy(policy shared.Policy) string {
	serviceByID := make(map[string]shared.ServiceObject, len(policy.Objects.Service))
	for _, svc := range policy.Objects.Service {
		serviceByID[svc.ID] = svc
	}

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
		renderChain("input", policy.DefaultPolicy.Input, rulesByChain["input"], serviceByID),
		renderChain("forward", policy.DefaultPolicy.Forward, rulesByChain["forward"], serviceByID),
		renderChain("output", policy.DefaultPolicy.Output, rulesByChain["output"], serviceByID),
		"}",
	}
	return strings.Join(lines, "\n")
}

func renderChain(chainName, policyAction string, rules []shared.Rule, serviceByID map[string]shared.ServiceObject) string {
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

	if chainName == "input" {
		// Prevent dropping active sessions and keep localhost functional.
		lines = append(lines, "    ct state established,related accept")
		lines = append(lines, "    iif lo accept")
	}

	for _, rule := range rules {
		sourceExpr := sourceExprFromRule(rule)
		destinationExpr := destinationExprFromRule(rule)
		serviceExpr := serviceExprFromRule(rule, serviceByID)
		action := strings.ToLower(strings.TrimSpace(rule.Action))
		if action == "" {
			action = "drop"
		}

		parts := make([]string, 0, 6)
		if sourceExpr != "" {
			parts = append(parts, sourceExpr)
		}
		if destinationExpr != "" {
			parts = append(parts, destinationExpr)
		}
		if serviceExpr != "" {
			parts = append(parts, serviceExpr)
		}
		parts = append(parts, action)
		parts = append(parts, fmt.Sprintf("comment %q", rule.ID))
		lines = append(lines, "    "+strings.Join(parts, " ")+";")
	}

	lines = append(lines, "  }")
	return strings.Join(lines, "\n")
}

func sourceExprFromRule(rule shared.Rule) string {
	switch strings.ToLower(strings.TrimSpace(rule.Source.Type)) {
	case "network":
		if strings.TrimSpace(rule.Source.Value) != "" {
			return "ip saddr " + strings.TrimSpace(rule.Source.Value)
		}
	case "any", "":
		return ""
	}
	return ""
}

func destinationExprFromRule(rule shared.Rule) string {
	switch strings.ToLower(strings.TrimSpace(rule.Destination.Type)) {
	case "network":
		if strings.TrimSpace(rule.Destination.Value) != "" {
			return "ip daddr " + strings.TrimSpace(rule.Destination.Value)
		}
	case "any", "":
		return ""
	}
	return ""
}

func serviceExprFromRule(rule shared.Rule, serviceByID map[string]shared.ServiceObject) string {
	serviceType := strings.ToLower(strings.TrimSpace(rule.Service.Type))
	if serviceType == "any" || serviceType == "" {
		return ""
	}
	if serviceType != "object" {
		return ""
	}

	service, ok := serviceByID[strings.TrimSpace(rule.Service.Value)]
	if !ok {
		return ""
	}

	protocol := strings.ToLower(strings.TrimSpace(service.Protocol))
	if protocol == "" || protocol == "all" {
		return ""
	}

	if len(service.Ports) == 0 {
		return protocol
	}

	port := strings.TrimSpace(service.Ports[0])
	if port == "" {
		return protocol
	}
	return fmt.Sprintf("%s dport %s", protocol, port)
}

func backupRuleset(dir string) (string, error) {
	if strings.TrimSpace(dir) == "" {
		return "", errors.New("backup directory is empty")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	filename := filepath.Join(dir, "backup_"+time.Now().UTC().Format("20060102_150405")+".nft")
	cmd := exec.Command("nft", "list", "ruleset")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filename, out, 0o600); err != nil {
		return "", err
	}
	return filename, nil
}

func deleteNetcontrolTableIfExists() error {
	cmd := exec.Command("nft", "delete", "table", "inet", "netcontrol")
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}

	msg := strings.ToLower(strings.TrimSpace(string(out)))
	if strings.Contains(msg, "no such file or directory") || strings.Contains(msg, "not found") {
		return nil
	}
	return fmt.Errorf("delete table failed: %w: %s", err, strings.TrimSpace(string(out)))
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
