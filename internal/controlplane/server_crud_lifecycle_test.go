package controlplane

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestManagementAPIDeleteNetworkObjectBlockedWhenReferenced(t *testing.T) {
	server := newTestServerForManagementAuth(t)
	basePath := "/api/organizations/" + testOrgID

	networkCreate := shared.NetworkObject{
		Name:        "ref_net",
		Type:        "network",
		Values:      []string{"10.10.0.0/24"},
		Description: "referenced network",
	}
	networkCreateRec := doManagementJSONRequest(t, server, http.MethodPost, basePath+"/objects/network", networkCreate)
	if networkCreateRec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusCreated, networkCreateRec.Code, networkCreateRec.Body.String())
	}
	var createdNetwork shared.NetworkObject
	mustDecodeResponse(t, networkCreateRec, &createdNetwork)

	ruleCreate := shared.Rule{
		Priority: 240,
		Table:    "inet",
		Chain:    "input",
		Source: shared.ObjectRef{
			Type:  "object",
			Value: createdNetwork.ID,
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
		Description: "rule references network object",
	}
	ruleCreateRec := doManagementJSONRequest(t, server, http.MethodPost, basePath+"/rules", ruleCreate)
	if ruleCreateRec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusCreated, ruleCreateRec.Code, ruleCreateRec.Body.String())
	}
	var createdRule shared.Rule
	mustDecodeResponse(t, ruleCreateRec, &createdRule)

	deleteRec := doManagementJSONRequest(t, server, http.MethodDelete, basePath+"/objects/network/"+createdNetwork.ID, nil)
	if deleteRec.Code != http.StatusConflict {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusConflict, deleteRec.Code, deleteRec.Body.String())
	}
	if !strings.Contains(deleteRec.Body.String(), createdRule.ID) {
		t.Fatalf("expected response to include referencing rule id %q, got body=%s", createdRule.ID, deleteRec.Body.String())
	}
}

func TestManagementAPIDeleteServiceObjectBlockedWhenReferenced(t *testing.T) {
	server := newTestServerForManagementAuth(t)
	basePath := "/api/organizations/" + testOrgID

	serviceCreate := shared.ServiceObject{
		Name:        "ref_service",
		Protocol:    "tcp",
		Ports:       []string{"8443"},
		Description: "referenced service",
	}
	serviceCreateRec := doManagementJSONRequest(t, server, http.MethodPost, basePath+"/objects/service", serviceCreate)
	if serviceCreateRec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusCreated, serviceCreateRec.Code, serviceCreateRec.Body.String())
	}
	var createdService shared.ServiceObject
	mustDecodeResponse(t, serviceCreateRec, &createdService)

	ruleCreate := shared.Rule{
		Priority: 250,
		Table:    "inet",
		Chain:    "input",
		Source: shared.ObjectRef{
			Type:  "network",
			Value: "10.0.0.0/8",
		},
		Destination: shared.ObjectRef{
			Type:  "any",
			Value: "",
		},
		Service: shared.ObjectRef{
			Type:  "object",
			Value: createdService.ID,
		},
		Action:      "accept",
		Description: "rule references service object",
	}
	ruleCreateRec := doManagementJSONRequest(t, server, http.MethodPost, basePath+"/rules", ruleCreate)
	if ruleCreateRec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusCreated, ruleCreateRec.Code, ruleCreateRec.Body.String())
	}
	var createdRule shared.Rule
	mustDecodeResponse(t, ruleCreateRec, &createdRule)

	deleteRec := doManagementJSONRequest(t, server, http.MethodDelete, basePath+"/objects/service/"+createdService.ID, nil)
	if deleteRec.Code != http.StatusConflict {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusConflict, deleteRec.Code, deleteRec.Body.String())
	}
	if !strings.Contains(deleteRec.Body.String(), createdRule.ID) {
		t.Fatalf("expected response to include referencing rule id %q, got body=%s", createdRule.ID, deleteRec.Body.String())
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
