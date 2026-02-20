package controlplane

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestManagementWriteBlockedWhenLockoutRiskDetected(t *testing.T) {
	cfg := Config{
		ListenAddr:                  ":0",
		DBPath:                      filepath.Join(t.TempDir(), "netcontrol-lockout-test.db"),
		JWTSecret:                   "test-secret",
		OrganizationID:              testOrgID,
		ActivationTokens:            []string{"act_demo_token"},
		ManagementAPITokens:         []string{"write-token"},
		ManagementAPIReadOnlyTokens: []string{"read-token"},
		PollIntervalSec:             60,
		AccessTokenTTL:              time.Hour,
		RefreshTokenTTL:             24 * time.Hour,
		SSHAllowCIDRs:               []string{"192.168.1.0/24"},
		SSHPort:                     -1, // intentionally invalid to force lockout validation failure path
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

	payload := map[string]any{
		"name":   "lockout_test_net",
		"type":   "network",
		"values": []string{"10.50.0.0/24"},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/organizations/"+testOrgID+"/objects/network",
		bytes.NewReader(raw),
	)
	req.Header.Set("Authorization", "Bearer write-token")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusConflict, rec.Code, rec.Body.String())
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v body=%s", err, rec.Body.String())
	}

	errorBody, ok := resp["error"].(map[string]any)
	if !ok {
		t.Fatalf("missing error body: %v", resp)
	}
	code, _ := errorBody["code"].(string)
	if code != "LOCKOUT_RISK_DETECTED" {
		t.Fatalf("expected error code LOCKOUT_RISK_DETECTED, got %q body=%s", code, rec.Body.String())
	}
}
