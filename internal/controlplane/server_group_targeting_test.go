package controlplane

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mdomore/netcontrol/internal/shared"
)

func TestManagementAPIGroupLifecycleAndMembership(t *testing.T) {
	server := newTestServerForManagementAuth(t)

	reg := registerTestAgent(t, server, "group-lifecycle-agent", "act_demo_token")

	createGroupRec := doManagementJSONRequest(
		t,
		server,
		http.MethodPost,
		"/api/organizations/"+testOrgID+"/groups",
		shared.AgentGroup{
			Name:        "elb",
			Description: "edge load balancer",
		},
	)
	if createGroupRec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusCreated, createGroupRec.Code, createGroupRec.Body.String())
	}
	var createdGroup shared.AgentGroup
	mustDecodeResponse(t, createGroupRec, &createdGroup)
	if createdGroup.ID == "" || createdGroup.Name != "elb" {
		t.Fatalf("unexpected created group: %+v", createdGroup)
	}

	assignRec := doManagementJSONRequest(
		t,
		server,
		http.MethodPost,
		"/api/organizations/"+testOrgID+"/agents/"+reg.AgentID+"/groups",
		map[string]any{"group_id": createdGroup.ID},
	)
	if assignRec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusCreated, assignRec.Code, assignRec.Body.String())
	}

	agentsRec := doManagementJSONRequest(
		t,
		server,
		http.MethodGet,
		"/api/organizations/"+testOrgID+"/agents",
		nil,
	)
	if agentsRec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusOK, agentsRec.Code, agentsRec.Body.String())
	}
	var agentsList struct {
		Items []shared.ManagedAgent `json:"items"`
	}
	mustDecodeResponse(t, agentsRec, &agentsList)
	var found bool
	for _, agent := range agentsList.Items {
		if agent.ID == reg.AgentID {
			found = true
			if !slices.Contains(agent.GroupIDs, createdGroup.ID) {
				t.Fatalf("expected assigned group %q in agent groups %+v", createdGroup.ID, agent.GroupIDs)
			}
			break
		}
	}
	if !found {
		t.Fatalf("registered agent %q not found in list", reg.AgentID)
	}

	agentGroupsRec := doManagementJSONRequest(
		t,
		server,
		http.MethodGet,
		"/api/organizations/"+testOrgID+"/agents/"+reg.AgentID+"/groups",
		nil,
	)
	if agentGroupsRec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusOK, agentGroupsRec.Code, agentGroupsRec.Body.String())
	}
	var memberships struct {
		AgentID  string   `json:"agent_id"`
		GroupIDs []string `json:"group_ids"`
	}
	mustDecodeResponse(t, agentGroupsRec, &memberships)
	if memberships.AgentID != reg.AgentID || !slices.Contains(memberships.GroupIDs, createdGroup.ID) {
		t.Fatalf("unexpected membership response: %+v", memberships)
	}

	unassignRec := doManagementJSONRequest(
		t,
		server,
		http.MethodDelete,
		"/api/organizations/"+testOrgID+"/agents/"+reg.AgentID+"/groups/"+createdGroup.ID,
		nil,
	)
	if unassignRec.Code != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusNoContent, unassignRec.Code, unassignRec.Body.String())
	}
}

func TestPolicyPullRuleTargetScope(t *testing.T) {
	cfg := Config{
		ListenAddr:                  ":0",
		DBPath:                      filepath.Join(t.TempDir(), "netcontrol-targeting.db"),
		JWTSecret:                   "test-secret",
		OrganizationID:              testOrgID,
		ActivationTokens:            []string{"act_a", "act_b"},
		ActivationTokenGroups:       map[string]string{},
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
	server, err := NewServer(cfg)
	if err != nil {
		t.Fatalf("failed to create server: %v", err)
	}
	t.Cleanup(func() {
		_ = server.Close()
	})

	agentA := registerTestAgent(t, server, "target-agent-a", "act_a")
	agentB := registerTestAgent(t, server, "target-agent-b", "act_b")

	groupRec := doManagementJSONRequest(
		t,
		server,
		http.MethodPost,
		"/api/organizations/"+testOrgID+"/groups",
		shared.AgentGroup{Name: "elb"},
	)
	if groupRec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusCreated, groupRec.Code, groupRec.Body.String())
	}
	var group shared.AgentGroup
	mustDecodeResponse(t, groupRec, &group)

	assignRec := doManagementJSONRequest(
		t,
		server,
		http.MethodPost,
		"/api/organizations/"+testOrgID+"/agents/"+agentA.AgentID+"/groups",
		map[string]any{"group_id": group.ID},
	)
	if assignRec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusCreated, assignRec.Code, assignRec.Body.String())
	}

	globalRule := createRuleForTargetingTest(t, server, shared.Rule{
		Priority:    220,
		Table:       "inet",
		Chain:       "input",
		TargetScope: "all",
		Source: shared.ObjectRef{
			Type:  "network",
			Value: "192.168.1.0/24",
		},
		Destination: shared.ObjectRef{
			Type: "any",
		},
		Service: shared.ObjectRef{
			Type:  "object",
			Value: "svc_ssh",
		},
		Action:      "accept",
		Description: "global rule",
	})

	groupRule := createRuleForTargetingTest(t, server, shared.Rule{
		Priority:    221,
		Table:       "inet",
		Chain:       "input",
		TargetScope: "group",
		TargetRef:   group.ID,
		Source: shared.ObjectRef{
			Type:  "network",
			Value: "192.168.2.0/24",
		},
		Destination: shared.ObjectRef{
			Type: "any",
		},
		Service: shared.ObjectRef{
			Type:  "object",
			Value: "svc_ssh",
		},
		Action:      "accept",
		Description: "group rule",
	})

	agentRule := createRuleForTargetingTest(t, server, shared.Rule{
		Priority:    222,
		Table:       "inet",
		Chain:       "input",
		TargetScope: "agent",
		TargetRef:   agentB.AgentID,
		Source: shared.ObjectRef{
			Type:  "network",
			Value: "192.168.3.0/24",
		},
		Destination: shared.ObjectRef{
			Type: "any",
		},
		Service: shared.ObjectRef{
			Type:  "object",
			Value: "svc_ssh",
		},
		Action:      "accept",
		Description: "agent rule",
	})

	policyA := pullPolicyForAccessToken(t, server, agentA.AccessToken)
	assertRulePresent(t, policyA, globalRule.ID, true)
	assertRulePresent(t, policyA, groupRule.ID, true)
	assertRulePresent(t, policyA, agentRule.ID, false)
	if !slices.Contains(policyA.AgentGroups, group.ID) {
		t.Fatalf("expected agent A policy groups to include %q, got %+v", group.ID, policyA.AgentGroups)
	}

	policyB := pullPolicyForAccessToken(t, server, agentB.AccessToken)
	assertRulePresent(t, policyB, globalRule.ID, true)
	assertRulePresent(t, policyB, groupRule.ID, false)
	assertRulePresent(t, policyB, agentRule.ID, true)
}

func TestRegistrationBootstrapGroupAssignment(t *testing.T) {
	cfg := Config{
		ListenAddr:                  ":0",
		DBPath:                      filepath.Join(t.TempDir(), "netcontrol-bootstrap-groups.db"),
		JWTSecret:                   "test-secret",
		OrganizationID:              testOrgID,
		ActivationTokens:            []string{"act_boot"},
		ActivationTokenGroups:       map[string]string{"act_boot": "elb"},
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
	server, err := NewServer(cfg)
	if err != nil {
		t.Fatalf("failed to create server: %v", err)
	}
	t.Cleanup(func() {
		_ = server.Close()
	})

	reg := registerTestAgent(t, server, "bootstrap-agent", "act_boot")

	groupsRec := doManagementJSONRequest(
		t,
		server,
		http.MethodGet,
		"/api/organizations/"+testOrgID+"/groups",
		nil,
	)
	if groupsRec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusOK, groupsRec.Code, groupsRec.Body.String())
	}
	var groupsList struct {
		Items []shared.AgentGroup `json:"items"`
	}
	mustDecodeResponse(t, groupsRec, &groupsList)
	if len(groupsList.Items) == 0 || !slices.ContainsFunc(groupsList.Items, func(item shared.AgentGroup) bool {
		return item.Name == "elb"
	}) {
		t.Fatalf("expected bootstrap group elb to exist, got %+v", groupsList.Items)
	}

	agentsRec := doManagementJSONRequest(
		t,
		server,
		http.MethodGet,
		"/api/organizations/"+testOrgID+"/agents",
		nil,
	)
	if agentsRec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusOK, agentsRec.Code, agentsRec.Body.String())
	}
	var agentsList struct {
		Items []shared.ManagedAgent `json:"items"`
	}
	mustDecodeResponse(t, agentsRec, &agentsList)
	foundAgent := false
	for _, agent := range agentsList.Items {
		if agent.ID != reg.AgentID {
			continue
		}
		foundAgent = true
		if len(agent.GroupIDs) == 0 {
			t.Fatalf("expected bootstrap group assignment for agent %+v", agent)
		}
	}
	if !foundAgent {
		t.Fatalf("expected to find registered agent %q in managed list", reg.AgentID)
	}
}

func registerTestAgent(t *testing.T, server *Server, hostname, activationToken string) shared.RegistrationResponse {
	t.Helper()

	payload := shared.RegistrationRequest{
		Hostname:        hostname,
		ActivationToken: activationToken,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal registration payload: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/v1/auth/register", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusCreated, rec.Code, rec.Body.String())
	}

	var response shared.RegistrationResponse
	mustDecodeResponse(t, rec, &response)
	return response
}

func pullPolicyForAccessToken(t *testing.T, server *Server, accessToken string) shared.Policy {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/v1/config/pull", nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusOK, rec.Code, rec.Body.String())
	}

	var policy shared.Policy
	mustDecodeResponse(t, rec, &policy)
	return policy
}

func createRuleForTargetingTest(t *testing.T, server *Server, rule shared.Rule) shared.Rule {
	t.Helper()
	rec := doManagementJSONRequest(
		t,
		server,
		http.MethodPost,
		"/api/organizations/"+testOrgID+"/rules",
		rule,
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d body=%s", http.StatusCreated, rec.Code, rec.Body.String())
	}
	var created shared.Rule
	mustDecodeResponse(t, rec, &created)
	return created
}

func assertRulePresent(t *testing.T, policy shared.Policy, ruleID string, expected bool) {
	t.Helper()
	found := false
	for _, item := range policy.Rules {
		if item.ID == ruleID {
			found = true
			break
		}
	}
	if found != expected {
		t.Fatalf("rule %q present=%t expected=%t in policy %+v", ruleID, found, expected, policy.Rules)
	}
}
