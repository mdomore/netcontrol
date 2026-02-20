package controlplane

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mdomore/netcontrol/internal/shared"
)

const testOrgID = "00000000-0000-0000-0000-000000000001"

func TestManagementAPINetworkObjectPutDeleteLifecycle(t *testing.T) {
	server := newTestServerForManagementAuth(t)
	basePath := "/api/organizations/" + testOrgID + "/objects/network"

	createReq := shared.NetworkObject{
		Name:        "lan_net",
		Type:        "network",
		Values:      []string{"192.168.10.0/24"},
		Description: "lan",
	}
	createRec := doManagementJSONRequest(t, server, http.MethodPost, basePath, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusCreated, createRec.Code, createRec.Body.String())
	}
	var created shared.NetworkObject
	mustDecodeResponse(t, createRec, &created)

	updateReq := shared.NetworkObject{
		Name:        "lan_net_updated",
		Type:        "network",
		Values:      []string{"192.168.20.0/24"},
		Description: "lan-updated",
	}
	updateRec := doManagementJSONRequest(t, server, http.MethodPut, basePath+"/"+created.ID, updateReq)
	if updateRec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusOK, updateRec.Code, updateRec.Body.String())
	}
	var updated shared.NetworkObject
	mustDecodeResponse(t, updateRec, &updated)
	if updated.ID != created.ID || updated.Name != "lan_net_updated" {
		t.Fatalf("unexpected updated object: %+v", updated)
	}

	deleteRec := doManagementJSONRequest(t, server, http.MethodDelete, basePath+"/"+created.ID, nil)
	if deleteRec.Code != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusNoContent, deleteRec.Code, deleteRec.Body.String())
	}

	deleteAgainRec := doManagementJSONRequest(t, server, http.MethodDelete, basePath+"/"+created.ID, nil)
	if deleteAgainRec.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusNotFound, deleteAgainRec.Code, deleteAgainRec.Body.String())
	}
}

func TestManagementAPIServiceObjectPutDeleteLifecycle(t *testing.T) {
	server := newTestServerForManagementAuth(t)
	basePath := "/api/organizations/" + testOrgID + "/objects/service"

	createReq := shared.ServiceObject{
		Name:        "web_http",
		Protocol:    "tcp",
		Ports:       []string{"80"},
		Description: "http service",
	}
	createRec := doManagementJSONRequest(t, server, http.MethodPost, basePath, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusCreated, createRec.Code, createRec.Body.String())
	}
	var created shared.ServiceObject
	mustDecodeResponse(t, createRec, &created)

	updateReq := shared.ServiceObject{
		Name:        "web_http_updated",
		Protocol:    "tcp",
		Ports:       []string{"8080"},
		Description: "http updated",
	}
	updateRec := doManagementJSONRequest(t, server, http.MethodPut, basePath+"/"+created.ID, updateReq)
	if updateRec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusOK, updateRec.Code, updateRec.Body.String())
	}
	var updated shared.ServiceObject
	mustDecodeResponse(t, updateRec, &updated)
	if updated.ID != created.ID || updated.Name != "web_http_updated" {
		t.Fatalf("unexpected updated object: %+v", updated)
	}

	deleteRec := doManagementJSONRequest(t, server, http.MethodDelete, basePath+"/"+created.ID, nil)
	if deleteRec.Code != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusNoContent, deleteRec.Code, deleteRec.Body.String())
	}

	deleteAgainRec := doManagementJSONRequest(t, server, http.MethodDelete, basePath+"/"+created.ID, nil)
	if deleteAgainRec.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusNotFound, deleteAgainRec.Code, deleteAgainRec.Body.String())
	}
}

func TestManagementAPIRulePutDeleteLifecycle(t *testing.T) {
	server := newTestServerForManagementAuth(t)
	basePath := "/api/organizations/" + testOrgID + "/rules"

	createReq := shared.Rule{
		Priority: 220,
		Table:    "inet",
		Chain:    "input",
		Source: shared.ObjectRef{
			Type:  "network",
			Value: "192.168.1.0/24",
		},
		Destination: shared.ObjectRef{
			Type:  "any",
			Value: "",
		},
		Service: shared.ObjectRef{
			Type:  "object",
			Value: "svc_ssh",
		},
		Action:      "accept",
		Description: "allow ssh",
	}
	createRec := doManagementJSONRequest(t, server, http.MethodPost, basePath, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusCreated, createRec.Code, createRec.Body.String())
	}
	var created shared.Rule
	mustDecodeResponse(t, createRec, &created)

	updateReq := shared.Rule{
		Priority: 221,
		Table:    "inet",
		Chain:    "input",
		Source: shared.ObjectRef{
			Type:  "network",
			Value: "192.168.1.0/24",
		},
		Destination: shared.ObjectRef{
			Type:  "any",
			Value: "",
		},
		Service: shared.ObjectRef{
			Type:  "object",
			Value: "svc_ssh",
		},
		Action:      "accept",
		Description: "allow ssh updated",
	}
	updateRec := doManagementJSONRequest(t, server, http.MethodPut, basePath+"/"+created.ID, updateReq)
	if updateRec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusOK, updateRec.Code, updateRec.Body.String())
	}
	var updated shared.Rule
	mustDecodeResponse(t, updateRec, &updated)
	if updated.ID != created.ID || updated.Priority != 221 {
		t.Fatalf("unexpected updated rule: %+v", updated)
	}

	deleteRec := doManagementJSONRequest(t, server, http.MethodDelete, basePath+"/"+created.ID, nil)
	if deleteRec.Code != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusNoContent, deleteRec.Code, deleteRec.Body.String())
	}

	deleteAgainRec := doManagementJSONRequest(t, server, http.MethodDelete, basePath+"/"+created.ID, nil)
	if deleteAgainRec.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusNotFound, deleteAgainRec.Code, deleteAgainRec.Body.String())
	}
}

func doManagementJSONRequest(t *testing.T, server *Server, method, path string, payload any) *httptest.ResponseRecorder {
	t.Helper()

	var body *bytes.Reader
	if payload == nil {
		body = bytes.NewReader(nil)
	} else {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("failed to marshal payload: %v", err)
		}
		body = bytes.NewReader(raw)
	}

	req := httptest.NewRequest(method, path, body)
	req.Header.Set("Authorization", "Bearer write-token")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)
	return rec
}

func mustDecodeResponse(t *testing.T, rec *httptest.ResponseRecorder, out any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
		t.Fatalf("failed to decode response: %v body=%s", err, rec.Body.String())
	}
}
