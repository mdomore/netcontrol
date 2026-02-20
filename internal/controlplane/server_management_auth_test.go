package controlplane

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestManagementAPIReadOnlyTokenCanRead(t *testing.T) {
	server := newTestServerForManagementAuth(t)

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/organizations/00000000-0000-0000-0000-000000000001/objects/network",
		nil,
	)
	req.Header.Set("Authorization", "Bearer read-token")

	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}
}

func TestManagementAPIReadOnlyTokenCannotWrite(t *testing.T) {
	server := newTestServerForManagementAuth(t)

	payload := []byte(`{"name":"lan_net","type":"network","values":["192.168.1.0/24"]}`)
	req := httptest.NewRequest(
		http.MethodPost,
		"/api/organizations/00000000-0000-0000-0000-000000000001/objects/network",
		bytes.NewReader(payload),
	)
	req.Header.Set("Authorization", "Bearer read-token")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d", http.StatusForbidden, rec.Code)
	}
}

func TestManagementAPIWriteTokenCanWrite(t *testing.T) {
	server := newTestServerForManagementAuth(t)

	payload := []byte(`{"name":"lan_net","type":"network","values":["192.168.1.0/24"]}`)
	req := httptest.NewRequest(
		http.MethodPost,
		"/api/organizations/00000000-0000-0000-0000-000000000001/objects/network",
		bytes.NewReader(payload),
	)
	req.Header.Set("Authorization", "Bearer write-token")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d", http.StatusCreated, rec.Code)
	}
}

func TestManagementAPIWriteRequestAuditLog(t *testing.T) {
	server := newTestServerForManagementAuth(t)

	var logs bytes.Buffer
	previousOutput := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() {
		log.SetOutput(previousOutput)
	})

	payload := []byte(`{"name":"audit_net","type":"network","values":["192.168.2.0/24"]}`)
	req := httptest.NewRequest(
		http.MethodPost,
		"/api/organizations/00000000-0000-0000-0000-000000000001/objects/network",
		bytes.NewReader(payload),
	)
	req.Header.Set("Authorization", "Bearer write-token")
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "192.168.1.77:54321"

	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d", http.StatusCreated, rec.Code)
	}

	auditLine := logs.String()
	if !strings.Contains(auditLine, "management audit") {
		t.Fatalf("expected audit log line, got: %q", auditLine)
	}
	if !strings.Contains(auditLine, "method=POST") || !strings.Contains(auditLine, "resource=network_object") {
		t.Fatalf("expected method/resource details in audit log, got: %q", auditLine)
	}
	if !strings.Contains(auditLine, "status=201") || !strings.Contains(auditLine, "role=write") {
		t.Fatalf("expected status/role details in audit log, got: %q", auditLine)
	}
}

func newTestServerForManagementAuth(t *testing.T) *Server {
	t.Helper()

	cfg := Config{
		ListenAddr:                  ":0",
		DBPath:                      filepath.Join(t.TempDir(), "netcontrol-test.db"),
		JWTSecret:                   "test-secret",
		OrganizationID:              "00000000-0000-0000-0000-000000000001",
		ActivationTokens:            []string{"act_demo_token"},
		ManagementAPITokens:         []string{"write-token"},
		ManagementAPIReadOnlyTokens: []string{"read-token"},
		PollIntervalSec:             60,
		AccessTokenTTL:              time.Hour,
		RefreshTokenTTL:             24 * time.Hour,
		SSHAllowCIDRs:               []string{"192.168.1.0/24"},
		SSHPort:                     22,
		APIAllowCIDRs:               []string{"192.168.1.0/24"},
		APIPort:                     8080,
		Version:                     "test",
	}

	s, err := NewServer(cfg)
	if err != nil {
		t.Fatalf("failed to create server: %v", err)
	}

	t.Cleanup(func() {
		_ = s.Close()
	})

	return s
}
