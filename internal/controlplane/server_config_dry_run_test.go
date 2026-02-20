package controlplane

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/mdomore/netcontrol/internal/shared"
)

func TestConfigDryRunRequiresManagementToken(t *testing.T) {
	server := newTestServerForManagementAuth(t)

	req := httptest.NewRequest(http.MethodPost, "/v1/config/dry-run", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusUnauthorized, rec.Code, rec.Body.String())
	}
}

func TestConfigDryRunReturnsReport(t *testing.T) {
	server := newTestServerForManagementAuth(t)

	req := httptest.NewRequest(
		http.MethodPost,
		"/v1/config/dry-run",
		bytes.NewReader([]byte(`{"agent_id":"dry-run-test","include_policy":true}`)),
	)
	req.Header.Set("Authorization", "Bearer read-token")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusOK, rec.Code, rec.Body.String())
	}

	var resp shared.PolicyDryRunResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v body=%s", err, rec.Body.String())
	}

	if !resp.DryRun {
		t.Fatalf("expected dry_run=true, got false")
	}
	if !resp.WouldApply || !resp.Validation.Valid {
		t.Fatalf("expected dry-run to be applicable, got would_apply=%t valid=%t", resp.WouldApply, resp.Validation.Valid)
	}
	if resp.Report.Status != "success" {
		t.Fatalf("expected report status success, got %q", resp.Report.Status)
	}
	if resp.Policy == nil || resp.Policy.PolicyID == "" {
		t.Fatalf("expected policy payload in response, got %+v", resp.Policy)
	}
	if resp.AgentID != "dry-run-test" {
		t.Fatalf("expected agent_id dry-run-test, got %q", resp.AgentID)
	}
}

func TestConfigDryRunReportsLockoutRisk(t *testing.T) {
	cfg := Config{
		ListenAddr:                  ":0",
		DBPath:                      filepath.Join(t.TempDir(), "netcontrol-dry-run-lockout.db"),
		JWTSecret:                   "test-secret",
		OrganizationID:              testOrgID,
		ActivationTokens:            []string{"act_demo_token"},
		ManagementAPITokens:         []string{"write-token"},
		ManagementAPIReadOnlyTokens: []string{"read-token"},
		PollIntervalSec:             60,
		AccessTokenTTL:              time.Hour,
		RefreshTokenTTL:             24 * time.Hour,
		SSHAllowCIDRs:               []string{"not-a-cidr"},
		SSHPort:                     22,
		APIAllowCIDRs:               []string{},
		APIPort:                     8080,
		Version:                     "test",
	}

	server, err := NewServer(cfg)
	if err != nil {
		t.Fatalf("failed to create server: %v", err)
	}
	t.Cleanup(func() {
		_ = server.Close()
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/config/dry-run", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("Authorization", "Bearer write-token")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusOK, rec.Code, rec.Body.String())
	}

	var resp shared.PolicyDryRunResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v body=%s", err, rec.Body.String())
	}

	if resp.WouldApply || resp.Validation.Valid {
		t.Fatalf("expected dry-run lockout failure, got would_apply=%t valid=%t", resp.WouldApply, resp.Validation.Valid)
	}
	if resp.Report.Status != "failure" {
		t.Fatalf("expected report status failure, got %q", resp.Report.Status)
	}
	if len(resp.Validation.Errors) == 0 {
		t.Fatalf("expected validation errors, got none")
	}
}
