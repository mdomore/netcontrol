package controlplane

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mdomore/netcontrol/internal/shared"
)

func TestConfigDiagnosticsRequiresManagementToken(t *testing.T) {
	server := newTestServerForManagementAuth(t)

	req := httptest.NewRequest(http.MethodGet, "/v1/config/diagnostics", nil)
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusUnauthorized, rec.Code, rec.Body.String())
	}
}

func TestConfigDiagnosticsReturnsBuildDetails(t *testing.T) {
	server := newTestServerForManagementAuth(t)

	// Add one DB-backed object/rule to ensure diagnostics contains inputs.
	createNetwork := shared.NetworkObject{
		Name:   "diag_net",
		Type:   "network",
		Values: []string{"10.80.0.0/24"},
	}
	networkRec := doManagementJSONRequest(
		t,
		server,
		http.MethodPost,
		"/api/organizations/"+testOrgID+"/objects/network",
		createNetwork,
	)
	if networkRec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusCreated, networkRec.Code, networkRec.Body.String())
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/config/diagnostics?agent_id=diag-agent", nil)
	req.Header.Set("Authorization", "Bearer read-token")
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusOK, rec.Code, rec.Body.String())
	}

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode response: %v body=%s", err, rec.Body.String())
	}

	if _, ok := body["inputs"]; !ok {
		t.Fatalf("missing inputs section in diagnostics response: %v", body)
	}
	if _, ok := body["inline"]; !ok {
		t.Fatalf("missing inline section in diagnostics response: %v", body)
	}
	if _, ok := body["merge"]; !ok {
		t.Fatalf("missing merge section in diagnostics response: %v", body)
	}
	if _, ok := body["policy"]; !ok {
		t.Fatalf("missing policy section in diagnostics response: %v", body)
	}
	if _, ok := body["validation"]; !ok {
		t.Fatalf("missing validation section in diagnostics response: %v", body)
	}
}
