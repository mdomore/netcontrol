package controlplane

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"log"
	"net/http"
	"sort"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/mdomore/netcontrol/internal/shared"
)

type Server struct {
	cfg   Config
	store *Store
	mux   *http.ServeMux
}

type policyDraft struct {
	networkObjects []shared.NetworkObject
	serviceObjects []shared.ServiceObject
	rules          []shared.Rule
}

type policyDiagnostics struct {
	DBNetworkObjects        []shared.NetworkObject
	DBServiceObjects        []shared.ServiceObject
	DBRules                 []shared.Rule
	AgentGroupIDs           []string
	InlineServiceObjects    []shared.ServiceObject
	InlineRules             []shared.Rule
	TargetMatchedRuleIDs    []string
	TargetSkippedRuleIDs    []string
	FinalServiceObjects     []shared.ServiceObject
	FinalRules              []shared.Rule
	SkippedServiceObjectIDs []string
	LoadWarnings            []string
	Policy                  shared.Policy
}

const (
	managementRoleRead  = "read"
	managementRoleWrite = "write"
)

func NewServer(cfg Config) (*Server, error) {
	store, err := NewStore(cfg.DBPath, cfg.ActivationTokens, cfg.ActivationTokenGroups)
	if err != nil {
		return nil, err
	}

	s := &Server{
		cfg:   cfg,
		store: store,
		mux:   http.NewServeMux(),
	}
	s.registerRoutes()
	return s, nil
}

func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		applyCORSHeaders(w, r)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		s.mux.ServeHTTP(w, r)
	})
}

func (s *Server) Close() error {
	if s == nil || s.store == nil {
		return nil
	}
	return s.store.Close()
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("/health", s.handleHealth)
	s.mux.HandleFunc("/v1/health", s.handleHealth)
	s.mux.HandleFunc("/v1/auth/register", s.handleRegister)
	s.mux.HandleFunc("/v1/auth/refresh", s.handleRefresh)
	s.mux.HandleFunc("/v1/config/pull", s.handleConfigPull)
	s.mux.HandleFunc("/v1/config/validate", s.handleConfigValidate)
	s.mux.HandleFunc("/v1/config/diagnostics", s.handleConfigDiagnostics)
	s.mux.HandleFunc("/v1/config/dry-run", s.handleConfigDryRun)
	s.mux.HandleFunc("/v1/status/report", s.handleStatusReport)
	s.mux.HandleFunc("/api/organizations/", s.handleManagementAPI)
}

func applyCORSHeaders(w http.ResponseWriter, r *http.Request) {
	if strings.TrimSpace(r.Header.Get("Origin")) == "" {
		return
	}
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-API-Key")
	w.Header().Set("Access-Control-Max-Age", "600")
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"status":    "healthy",
		"version":   s.cfg.Version,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}

	var req shared.RegistrationRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid registration payload", map[string]any{"error": err.Error()})
		return
	}

	if req.Hostname == "" || req.ActivationToken == "" {
		writeAPIError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "hostname and activation_token are required", nil)
		return
	}

	bootstrapGroupName, ok := s.store.ConsumeActivationToken(req.ActivationToken)
	if !ok {
		writeAPIError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid or already used activation token", nil)
		return
	}

	now := time.Now().UTC()
	agent := AgentRecord{
		ID:           uuid.NewString(),
		Hostname:     req.Hostname,
		Organization: s.cfg.OrganizationID,
		RegisteredAt: now,
		LastSeenAt:   now,
	}

	if err := s.store.RegisterAgent(agent); err != nil {
		if errors.Is(err, ErrAgentAlreadyRegistered) {
			writeAPIError(w, http.StatusConflict, "CONFLICT", "agent already registered", map[string]any{"hostname": req.Hostname})
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to register agent", nil)
		return
	}

	if strings.TrimSpace(bootstrapGroupName) != "" {
		group, err := s.store.EnsureAgentGroupByName(s.cfg.OrganizationID, bootstrapGroupName)
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to ensure bootstrap agent group", map[string]any{"error": err.Error()})
			return
		}
		if err := s.store.AssignAgentToGroup(s.cfg.OrganizationID, agent.ID, group.ID); err != nil && !errors.Is(err, ErrMembershipAlreadyExists) {
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to assign bootstrap agent group", map[string]any{"error": err.Error()})
			return
		}
	}

	accessToken, err := issueToken(s.cfg.JWTSecret, "access", agent.ID, s.cfg.OrganizationID, s.cfg.AccessTokenTTL, now)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to issue access token", nil)
		return
	}

	refreshToken, err := issueToken(s.cfg.JWTSecret, "refresh", agent.ID, s.cfg.OrganizationID, s.cfg.RefreshTokenTTL, now)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to issue refresh token", nil)
		return
	}

	resp := shared.RegistrationResponse{
		AgentID:             agent.ID,
		AccessToken:         accessToken,
		RefreshToken:        refreshToken,
		OrganizationID:      s.cfg.OrganizationID,
		PollIntervalSeconds: s.cfg.PollIntervalSec,
		ExpiresAt:           now.Add(s.cfg.AccessTokenTTL).Format(time.RFC3339),
	}

	writeJSON(w, http.StatusCreated, resp)
	log.Printf("registered agent hostname=%s agent_id=%s", req.Hostname, agent.ID)
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}

	var req shared.RefreshRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid refresh payload", map[string]any{"error": err.Error()})
		return
	}
	if req.RefreshToken == "" {
		writeAPIError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "refresh_token is required", nil)
		return
	}

	claims, err := validateRefreshToken(s.cfg.JWTSecret, req.RefreshToken, time.Now().UTC())
	if err != nil {
		writeAPIError(w, http.StatusUnauthorized, "INVALID_TOKEN", "refresh token validation failed", map[string]any{"error": err.Error()})
		return
	}
	if !s.store.AgentExists(claims.Subject) {
		writeAPIError(w, http.StatusNotFound, "AGENT_NOT_FOUND", "agent is not registered", nil)
		return
	}

	now := time.Now().UTC()
	accessToken, err := issueToken(s.cfg.JWTSecret, "access", claims.Subject, claims.OrgID, s.cfg.AccessTokenTTL, now)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to issue access token", nil)
		return
	}

	s.store.TouchAgent(claims.Subject)
	writeJSON(w, http.StatusOK, shared.RefreshResponse{
		AccessToken: accessToken,
		ExpiresAt:   now.Add(s.cfg.AccessTokenTTL).Format(time.RFC3339),
	})
	log.Printf("refreshed access token agent_id=%s", claims.Subject)
}

func (s *Server) handleConfigPull(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}

	claims, ok := s.authenticateAgent(w, r)
	if !ok {
		return
	}

	if !s.store.AgentExists(claims.Subject) {
		writeAPIError(w, http.StatusNotFound, "AGENT_NOT_FOUND", "agent is not registered", nil)
		return
	}
	s.store.TouchAgent(claims.Subject)

	policy := s.buildPolicy(claims.Subject)
	if lastPolicyID := r.URL.Query().Get("last_policy_id"); lastPolicyID != "" && lastPolicyID == policy.PolicyID {
		w.WriteHeader(http.StatusNotModified)
		log.Printf("config unchanged agent_id=%s policy_id=%s", claims.Subject, policy.PolicyID)
		return
	}

	writeJSON(w, http.StatusOK, policy)
	log.Printf("config served agent_id=%s policy_id=%s", claims.Subject, policy.PolicyID)
}

func (s *Server) handleConfigValidate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}

	var candidate shared.Policy
	if err := decodeJSONBody(r, &candidate); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid policy validation payload", map[string]any{"error": err.Error()})
		return
	}

	validationErrors, warnings := validateCandidatePolicy(candidate, s.cfg)
	response := shared.PolicyValidationResponse{
		Valid:     len(validationErrors) == 0,
		Errors:    validationErrors,
		Warnings:  warnings,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}
	writeJSON(w, http.StatusOK, response)
	log.Printf("config validate result valid=%t errors=%d warnings=%d", response.Valid, len(response.Errors), len(response.Warnings))
}

func (s *Server) handleConfigDiagnostics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}

	_, ok := s.authenticateManagementAPI(w, r)
	if !ok {
		return
	}

	orgID := strings.TrimSpace(r.URL.Query().Get("org_id"))
	if orgID == "" {
		orgID = s.cfg.OrganizationID
	}
	if orgID != s.cfg.OrganizationID {
		writeAPIError(w, http.StatusForbidden, "VALIDATION_ERROR", "organization not allowed", nil)
		return
	}

	agentID := strings.TrimSpace(r.URL.Query().Get("agent_id"))
	if agentID == "" {
		agentID = "diagnostics"
	}

	diagnostics := s.generatePolicyDiagnostics(orgID, agentID)
	validationErrors, warnings := validateCandidatePolicy(diagnostics.Policy, s.cfg)

	writeJSON(w, http.StatusOK, map[string]any{
		"timestamp":       time.Now().UTC().Format(time.RFC3339),
		"organization_id": orgID,
		"agent_id":        agentID,
		"inputs": map[string]any{
			"network_objects": diagnostics.DBNetworkObjects,
			"service_objects": diagnostics.DBServiceObjects,
			"rules":           diagnostics.DBRules,
		},
		"inline": map[string]any{
			"service_objects": diagnostics.InlineServiceObjects,
			"rules":           diagnostics.InlineRules,
		},
		"merge": map[string]any{
			"skipped_service_object_ids": diagnostics.SkippedServiceObjectIDs,
			"final_service_objects":      diagnostics.FinalServiceObjects,
			"final_rules":                diagnostics.FinalRules,
		},
		"targeting": map[string]any{
			"agent_group_ids":   diagnostics.AgentGroupIDs,
			"matched_rule_ids":  diagnostics.TargetMatchedRuleIDs,
			"skipped_rule_ids":  diagnostics.TargetSkippedRuleIDs,
			"scoped_rule_count": len(diagnostics.TargetMatchedRuleIDs),
		},
		"load_warnings": diagnostics.LoadWarnings,
		"policy":        diagnostics.Policy,
		"validation": shared.PolicyValidationResponse{
			Valid:     len(validationErrors) == 0,
			Errors:    validationErrors,
			Warnings:  warnings,
			Timestamp: time.Now().UTC().Format(time.RFC3339),
		},
	})

	log.Printf("config diagnostics served org_id=%s agent_id=%s valid=%t", orgID, agentID, len(validationErrors) == 0)
}

func (s *Server) handleConfigDryRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}

	_, ok := s.authenticateManagementAPI(w, r)
	if !ok {
		return
	}

	var req shared.PolicyDryRunRequest
	if err := decodeOptionalJSONBody(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid dry-run payload", map[string]any{"error": err.Error()})
		return
	}

	orgID := strings.TrimSpace(req.OrganizationID)
	if orgID == "" {
		orgID = s.cfg.OrganizationID
	}
	if orgID != s.cfg.OrganizationID {
		writeAPIError(w, http.StatusForbidden, "VALIDATION_ERROR", "organization not allowed", nil)
		return
	}

	agentID := strings.TrimSpace(req.AgentID)
	if agentID == "" {
		agentID = "dry-run"
	}

	start := time.Now()
	diagnostics := s.generatePolicyDiagnostics(orgID, agentID)
	validationErrors, warnings := validateCandidatePolicy(diagnostics.Policy, s.cfg)
	validation := shared.PolicyValidationResponse{
		Valid:     len(validationErrors) == 0,
		Errors:    validationErrors,
		Warnings:  warnings,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}

	policyRaw, err := json.Marshal(diagnostics.Policy)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to encode policy for dry-run checksum", map[string]any{"error": err.Error()})
		return
	}
	sum := sha256.Sum256(policyRaw)
	policyChecksum := hex.EncodeToString(sum[:])

	report := buildDryRunStatusReport(agentID, diagnostics.Policy, validation, policyChecksum, int(time.Since(start).Milliseconds()))
	response := shared.PolicyDryRunResponse{
		DryRun:         true,
		OrganizationID: orgID,
		AgentID:        agentID,
		PolicyID:       diagnostics.Policy.PolicyID,
		PolicyChecksum: policyChecksum,
		WouldApply:     validation.Valid,
		Validation:     validation,
		Report:         report,
		LoadWarnings:   diagnostics.LoadWarnings,
		Timestamp:      time.Now().UTC().Format(time.RFC3339),
	}
	if req.IncludePolicy {
		policyCopy := diagnostics.Policy
		response.Policy = &policyCopy
	}

	writeJSON(w, http.StatusOK, response)
	log.Printf("config dry-run org_id=%s agent_id=%s would_apply=%t", orgID, agentID, response.WouldApply)
}

func (s *Server) handleStatusReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}

	claims, ok := s.authenticateAgent(w, r)
	if !ok {
		return
	}

	var report shared.StatusReport
	if err := decodeJSONBody(r, &report); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid status report payload", map[string]any{"error": err.Error()})
		return
	}

	if report.AgentID != "" && report.AgentID != claims.Subject {
		writeAPIError(w, http.StatusForbidden, "VALIDATION_ERROR", "agent_id does not match token subject", nil)
		return
	}

	if report.AgentID == "" {
		report.AgentID = claims.Subject
	}
	if report.Timestamp == "" {
		report.Timestamp = time.Now().UTC().Format(time.RFC3339)
	}

	s.store.SaveStatus(report)
	s.store.TouchAgent(report.AgentID)

	writeJSON(w, http.StatusOK, shared.StatusResponse{
		Received:  true,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	})
	log.Printf("status received agent_id=%s policy_id=%s status=%s", report.AgentID, report.PolicyID, report.Status)
}

func (s *Server) handleManagementAPI(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	orgID := managementOrgIDFromPath(r.URL.Path)
	resource := managementResourceFromPath(r.URL.Path)
	tokenFP := managementTokenFingerprint(r)
	role := "unknown"

	if isManagementWriteMethod(r.Method) {
		sw := &statusWriter{ResponseWriter: w}
		defer func() {
			s.logManagementAuditEvent(r, orgID, resource, role, tokenFP, sw.statusCode(), time.Since(start))
		}()
		w = sw
	}

	role, ok := s.authenticateManagementAPI(w, r)
	if !ok {
		return
	}
	if isManagementWriteMethod(r.Method) && role != managementRoleWrite {
		writeAPIError(w, http.StatusForbidden, "FORBIDDEN", "write role required for this operation", nil)
		return
	}

	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 4 || parts[0] != "api" || parts[1] != "organizations" {
		writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "endpoint not found", nil)
		return
	}

	orgID = parts[2]
	if orgID != s.cfg.OrganizationID {
		writeAPIError(w, http.StatusForbidden, "VALIDATION_ERROR", "organization not allowed", nil)
		return
	}

	switch {
	case len(parts) == 4 && parts[3] == "groups":
		s.handleGroups(w, r, orgID, "")
		return
	case len(parts) == 5 && parts[3] == "groups":
		s.handleGroups(w, r, orgID, parts[4])
		return
	case len(parts) == 4 && parts[3] == "agents":
		s.handleAgents(w, r, orgID)
		return
	case len(parts) == 6 && parts[3] == "agents" && parts[5] == "groups":
		s.handleAgentGroupMemberships(w, r, orgID, parts[4], "")
		return
	case len(parts) == 7 && parts[3] == "agents" && parts[5] == "groups":
		s.handleAgentGroupMemberships(w, r, orgID, parts[4], parts[6])
		return
	case len(parts) == 5 && parts[3] == "objects" && parts[4] == "network":
		s.handleNetworkObjects(w, r, orgID, "")
		return
	case len(parts) == 6 && parts[3] == "objects" && parts[4] == "network":
		s.handleNetworkObjects(w, r, orgID, parts[5])
		return
	case len(parts) == 5 && parts[3] == "objects" && parts[4] == "service":
		s.handleServiceObjects(w, r, orgID, "")
		return
	case len(parts) == 6 && parts[3] == "objects" && parts[4] == "service":
		s.handleServiceObjects(w, r, orgID, parts[5])
		return
	case len(parts) == 4 && parts[3] == "rules":
		s.handleRules(w, r, orgID, "")
		return
	case len(parts) == 5 && parts[3] == "rules":
		s.handleRules(w, r, orgID, parts[4])
		return
	default:
		writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "endpoint not found", nil)
		return
	}
}

func (s *Server) handleNetworkObjects(w http.ResponseWriter, r *http.Request, orgID, objectID string) {
	switch r.Method {
	case http.MethodGet:
		if objectID != "" {
			writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET by id is not implemented yet", nil)
			return
		}
		items, err := s.store.ListNetworkObjects(orgID)
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list network objects", map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
		return
	case http.MethodPost:
		if objectID != "" {
			writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST is only allowed on collection endpoint", nil)
			return
		}
		var req shared.NetworkObject
		if err := decodeJSONBody(r, &req); err != nil {
			writeAPIError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid network object payload", map[string]any{"error": err.Error()})
			return
		}
		if err := validateNetworkObjectPayload(&req); err != nil {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
			return
		}
		if strings.TrimSpace(req.ID) == "" {
			req.ID = uuid.NewString()
		}
		lockoutIssues, err := s.validateManagementWriteLockout(orgID, func(draft *policyDraft) error {
			draft.networkObjects = append(draft.networkObjects, req)
			return nil
		})
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to validate lockout risk for network object create", map[string]any{"error": err.Error()})
			return
		}
		if len(lockoutIssues) > 0 {
			writeAPIError(w, http.StatusConflict, "LOCKOUT_RISK_DETECTED", "candidate policy failed lockout-prevention checks", map[string]any{"issues": lockoutIssues})
			return
		}
		created, err := s.store.CreateNetworkObject(orgID, req)
		if err != nil {
			if errors.Is(err, ErrObjectAlreadyExists) {
				writeAPIError(w, http.StatusConflict, "CONFLICT", "network object name already exists", nil)
				return
			}
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create network object", map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, created)
		return
	case http.MethodPut:
		if strings.TrimSpace(objectID) == "" {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "object id is required in path", nil)
			return
		}
		var req shared.NetworkObject
		if err := decodeJSONBody(r, &req); err != nil {
			writeAPIError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid network object payload", map[string]any{"error": err.Error()})
			return
		}
		if strings.TrimSpace(req.ID) != "" && req.ID != objectID {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "payload id must match path id", nil)
			return
		}
		if err := validateNetworkObjectPayload(&req); err != nil {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
			return
		}
		req.ID = objectID
		lockoutIssues, err := s.validateManagementWriteLockout(orgID, func(draft *policyDraft) error {
			for idx, obj := range draft.networkObjects {
				if obj.ID == objectID {
					draft.networkObjects[idx] = req
					return nil
				}
			}
			return ErrNotFound
		})
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "network object not found", nil)
				return
			}
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to validate lockout risk for network object update", map[string]any{"error": err.Error()})
			return
		}
		if len(lockoutIssues) > 0 {
			writeAPIError(w, http.StatusConflict, "LOCKOUT_RISK_DETECTED", "candidate policy failed lockout-prevention checks", map[string]any{"issues": lockoutIssues})
			return
		}
		updated, err := s.store.UpdateNetworkObject(orgID, objectID, req)
		if err != nil {
			switch {
			case errors.Is(err, ErrNotFound):
				writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "network object not found", nil)
				return
			case errors.Is(err, ErrObjectAlreadyExists):
				writeAPIError(w, http.StatusConflict, "CONFLICT", "network object name already exists", nil)
				return
			default:
				writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update network object", map[string]any{"error": err.Error()})
				return
			}
		}
		writeJSON(w, http.StatusOK, updated)
		return
	case http.MethodDelete:
		if strings.TrimSpace(objectID) == "" {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "object id is required in path", nil)
			return
		}
		references, err := s.store.ListRuleIDsReferencingNetworkObject(orgID, objectID)
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to check network object references", map[string]any{"error": err.Error()})
			return
		}
		if len(references) > 0 {
			writeAPIError(w, http.StatusConflict, "CONFLICT", "network object is still referenced by existing rules", map[string]any{
				"object_id":            objectID,
				"referencing_rule_ids": references,
			})
			return
		}
		lockoutIssues, err := s.validateManagementWriteLockout(orgID, func(draft *policyDraft) error {
			next := make([]shared.NetworkObject, 0, len(draft.networkObjects))
			found := false
			for _, obj := range draft.networkObjects {
				if obj.ID == objectID {
					found = true
					continue
				}
				next = append(next, obj)
			}
			if !found {
				return ErrNotFound
			}
			draft.networkObjects = next
			return nil
		})
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "network object not found", nil)
				return
			}
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to validate lockout risk for network object delete", map[string]any{"error": err.Error()})
			return
		}
		if len(lockoutIssues) > 0 {
			writeAPIError(w, http.StatusConflict, "LOCKOUT_RISK_DETECTED", "candidate policy failed lockout-prevention checks", map[string]any{"issues": lockoutIssues})
			return
		}
		err = s.store.DeleteNetworkObject(orgID, objectID)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "network object not found", nil)
				return
			}
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to delete network object", map[string]any{"error": err.Error()})
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	default:
		writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}
}

func (s *Server) handleServiceObjects(w http.ResponseWriter, r *http.Request, orgID, objectID string) {
	switch r.Method {
	case http.MethodGet:
		if objectID != "" {
			writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET by id is not implemented yet", nil)
			return
		}
		items, err := s.store.ListServiceObjects(orgID)
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list service objects", map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
		return
	case http.MethodPost:
		if objectID != "" {
			writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST is only allowed on collection endpoint", nil)
			return
		}
		var req shared.ServiceObject
		if err := decodeJSONBody(r, &req); err != nil {
			writeAPIError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid service object payload", map[string]any{"error": err.Error()})
			return
		}
		if err := validateServiceObjectPayload(&req); err != nil {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
			return
		}
		if strings.TrimSpace(req.ID) == "" {
			req.ID = uuid.NewString()
		}
		lockoutIssues, err := s.validateManagementWriteLockout(orgID, func(draft *policyDraft) error {
			draft.serviceObjects = append(draft.serviceObjects, req)
			return nil
		})
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to validate lockout risk for service object create", map[string]any{"error": err.Error()})
			return
		}
		if len(lockoutIssues) > 0 {
			writeAPIError(w, http.StatusConflict, "LOCKOUT_RISK_DETECTED", "candidate policy failed lockout-prevention checks", map[string]any{"issues": lockoutIssues})
			return
		}
		created, err := s.store.CreateServiceObject(orgID, req)
		if err != nil {
			if errors.Is(err, ErrObjectAlreadyExists) {
				writeAPIError(w, http.StatusConflict, "CONFLICT", "service object name already exists", nil)
				return
			}
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create service object", map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, created)
		return
	case http.MethodPut:
		if strings.TrimSpace(objectID) == "" {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "object id is required in path", nil)
			return
		}
		var req shared.ServiceObject
		if err := decodeJSONBody(r, &req); err != nil {
			writeAPIError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid service object payload", map[string]any{"error": err.Error()})
			return
		}
		if strings.TrimSpace(req.ID) != "" && req.ID != objectID {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "payload id must match path id", nil)
			return
		}
		if err := validateServiceObjectPayload(&req); err != nil {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
			return
		}
		req.ID = objectID
		lockoutIssues, err := s.validateManagementWriteLockout(orgID, func(draft *policyDraft) error {
			for idx, obj := range draft.serviceObjects {
				if obj.ID == objectID {
					draft.serviceObjects[idx] = req
					return nil
				}
			}
			return ErrNotFound
		})
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "service object not found", nil)
				return
			}
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to validate lockout risk for service object update", map[string]any{"error": err.Error()})
			return
		}
		if len(lockoutIssues) > 0 {
			writeAPIError(w, http.StatusConflict, "LOCKOUT_RISK_DETECTED", "candidate policy failed lockout-prevention checks", map[string]any{"issues": lockoutIssues})
			return
		}
		updated, err := s.store.UpdateServiceObject(orgID, objectID, req)
		if err != nil {
			switch {
			case errors.Is(err, ErrNotFound):
				writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "service object not found", nil)
				return
			case errors.Is(err, ErrObjectAlreadyExists):
				writeAPIError(w, http.StatusConflict, "CONFLICT", "service object name already exists", nil)
				return
			default:
				writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update service object", map[string]any{"error": err.Error()})
				return
			}
		}
		writeJSON(w, http.StatusOK, updated)
		return
	case http.MethodDelete:
		if strings.TrimSpace(objectID) == "" {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "object id is required in path", nil)
			return
		}
		references, err := s.store.ListRuleIDsReferencingServiceObject(orgID, objectID)
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to check service object references", map[string]any{"error": err.Error()})
			return
		}
		if len(references) > 0 {
			writeAPIError(w, http.StatusConflict, "CONFLICT", "service object is still referenced by existing rules", map[string]any{
				"object_id":            objectID,
				"referencing_rule_ids": references,
			})
			return
		}
		lockoutIssues, err := s.validateManagementWriteLockout(orgID, func(draft *policyDraft) error {
			next := make([]shared.ServiceObject, 0, len(draft.serviceObjects))
			found := false
			for _, obj := range draft.serviceObjects {
				if obj.ID == objectID {
					found = true
					continue
				}
				next = append(next, obj)
			}
			if !found {
				return ErrNotFound
			}
			draft.serviceObjects = next
			return nil
		})
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "service object not found", nil)
				return
			}
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to validate lockout risk for service object delete", map[string]any{"error": err.Error()})
			return
		}
		if len(lockoutIssues) > 0 {
			writeAPIError(w, http.StatusConflict, "LOCKOUT_RISK_DETECTED", "candidate policy failed lockout-prevention checks", map[string]any{"issues": lockoutIssues})
			return
		}
		err = s.store.DeleteServiceObject(orgID, objectID)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "service object not found", nil)
				return
			}
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to delete service object", map[string]any{"error": err.Error()})
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	default:
		writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}
}

func (s *Server) handleRules(w http.ResponseWriter, r *http.Request, orgID, ruleID string) {
	switch r.Method {
	case http.MethodGet:
		if ruleID != "" {
			writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET by id is not implemented yet", nil)
			return
		}
		items, err := s.store.ListRules(orgID)
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list rules", map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
		return
	case http.MethodPost:
		if ruleID != "" {
			writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST is only allowed on collection endpoint", nil)
			return
		}
		var req shared.Rule
		if err := decodeJSONBody(r, &req); err != nil {
			writeAPIError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid rule payload", map[string]any{"error": err.Error()})
			return
		}
		if err := validateRulePayload(&req); err != nil {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
			return
		}
		if err := s.validateRuleTargetReference(orgID, &req); err != nil {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
			return
		}
		if strings.TrimSpace(req.ID) == "" {
			req.ID = uuid.NewString()
		}
		lockoutIssues, err := s.validateManagementWriteLockout(orgID, func(draft *policyDraft) error {
			draft.rules = append(draft.rules, req)
			return nil
		})
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to validate lockout risk for rule create", map[string]any{"error": err.Error()})
			return
		}
		if len(lockoutIssues) > 0 {
			writeAPIError(w, http.StatusConflict, "LOCKOUT_RISK_DETECTED", "candidate policy failed lockout-prevention checks", map[string]any{"issues": lockoutIssues})
			return
		}
		created, err := s.store.CreateRule(orgID, req)
		if err != nil {
			if errors.Is(err, ErrRulePriorityConflict) {
				writeAPIError(w, http.StatusConflict, "CONFLICT", "rule priority already exists", nil)
				return
			}
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create rule", map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, created)
		return
	case http.MethodPut:
		if strings.TrimSpace(ruleID) == "" {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "rule id is required in path", nil)
			return
		}
		var req shared.Rule
		if err := decodeJSONBody(r, &req); err != nil {
			writeAPIError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid rule payload", map[string]any{"error": err.Error()})
			return
		}
		if strings.TrimSpace(req.ID) != "" && req.ID != ruleID {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "payload id must match path id", nil)
			return
		}
		if err := validateRulePayload(&req); err != nil {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
			return
		}
		if err := s.validateRuleTargetReference(orgID, &req); err != nil {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
			return
		}
		req.ID = ruleID
		lockoutIssues, err := s.validateManagementWriteLockout(orgID, func(draft *policyDraft) error {
			for idx, rule := range draft.rules {
				if rule.ID == ruleID {
					draft.rules[idx] = req
					return nil
				}
			}
			return ErrNotFound
		})
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "rule not found", nil)
				return
			}
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to validate lockout risk for rule update", map[string]any{"error": err.Error()})
			return
		}
		if len(lockoutIssues) > 0 {
			writeAPIError(w, http.StatusConflict, "LOCKOUT_RISK_DETECTED", "candidate policy failed lockout-prevention checks", map[string]any{"issues": lockoutIssues})
			return
		}
		updated, err := s.store.UpdateRule(orgID, ruleID, req)
		if err != nil {
			switch {
			case errors.Is(err, ErrNotFound):
				writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "rule not found", nil)
				return
			case errors.Is(err, ErrRulePriorityConflict):
				writeAPIError(w, http.StatusConflict, "CONFLICT", "rule priority already exists", nil)
				return
			default:
				writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update rule", map[string]any{"error": err.Error()})
				return
			}
		}
		writeJSON(w, http.StatusOK, updated)
		return
	case http.MethodDelete:
		if strings.TrimSpace(ruleID) == "" {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "rule id is required in path", nil)
			return
		}
		lockoutIssues, err := s.validateManagementWriteLockout(orgID, func(draft *policyDraft) error {
			next := make([]shared.Rule, 0, len(draft.rules))
			found := false
			for _, rule := range draft.rules {
				if rule.ID == ruleID {
					found = true
					continue
				}
				next = append(next, rule)
			}
			if !found {
				return ErrNotFound
			}
			draft.rules = next
			return nil
		})
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "rule not found", nil)
				return
			}
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to validate lockout risk for rule delete", map[string]any{"error": err.Error()})
			return
		}
		if len(lockoutIssues) > 0 {
			writeAPIError(w, http.StatusConflict, "LOCKOUT_RISK_DETECTED", "candidate policy failed lockout-prevention checks", map[string]any{"issues": lockoutIssues})
			return
		}
		err = s.store.DeleteRule(orgID, ruleID)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "rule not found", nil)
				return
			}
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to delete rule", map[string]any{"error": err.Error()})
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	default:
		writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}
}

func (s *Server) handleGroups(w http.ResponseWriter, r *http.Request, orgID, groupID string) {
	switch r.Method {
	case http.MethodGet:
		if groupID != "" {
			writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET by id is not implemented yet", nil)
			return
		}
		items, err := s.store.ListAgentGroups(orgID)
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list groups", map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
		return
	case http.MethodPost:
		if groupID != "" {
			writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST is only allowed on collection endpoint", nil)
			return
		}
		var req shared.AgentGroup
		if err := decodeJSONBody(r, &req); err != nil {
			writeAPIError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid group payload", map[string]any{"error": err.Error()})
			return
		}
		req.Name = strings.TrimSpace(req.Name)
		if req.Name == "" {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "group name is required", nil)
			return
		}
		if strings.TrimSpace(req.ID) == "" {
			req.ID = uuid.NewString()
		}
		created, err := s.store.CreateAgentGroup(orgID, req)
		if err != nil {
			if errors.Is(err, ErrGroupAlreadyExists) {
				writeAPIError(w, http.StatusConflict, "CONFLICT", "group name already exists", nil)
				return
			}
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create group", map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, created)
		return
	case http.MethodPut:
		if strings.TrimSpace(groupID) == "" {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "group id is required in path", nil)
			return
		}
		var req shared.AgentGroup
		if err := decodeJSONBody(r, &req); err != nil {
			writeAPIError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid group payload", map[string]any{"error": err.Error()})
			return
		}
		if strings.TrimSpace(req.ID) != "" && req.ID != groupID {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "payload id must match path id", nil)
			return
		}
		req.Name = strings.TrimSpace(req.Name)
		if req.Name == "" {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "group name is required", nil)
			return
		}
		updated, err := s.store.UpdateAgentGroup(orgID, groupID, req)
		if err != nil {
			switch {
			case errors.Is(err, ErrNotFound):
				writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "group not found", nil)
				return
			case errors.Is(err, ErrGroupAlreadyExists):
				writeAPIError(w, http.StatusConflict, "CONFLICT", "group name already exists", nil)
				return
			default:
				writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update group", map[string]any{"error": err.Error()})
				return
			}
		}
		writeJSON(w, http.StatusOK, updated)
		return
	case http.MethodDelete:
		if strings.TrimSpace(groupID) == "" {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "group id is required in path", nil)
			return
		}
		references, err := s.store.ListRuleIDsTargetingGroup(orgID, groupID)
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to check group references", map[string]any{"error": err.Error()})
			return
		}
		if len(references) > 0 {
			writeAPIError(w, http.StatusConflict, "CONFLICT", "group is still referenced by existing rules", map[string]any{
				"group_id":             groupID,
				"referencing_rule_ids": references,
			})
			return
		}
		err = s.store.DeleteAgentGroup(orgID, groupID)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "group not found", nil)
				return
			}
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to delete group", map[string]any{"error": err.Error()})
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	default:
		writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}
}

func (s *Server) handleAgents(w http.ResponseWriter, r *http.Request, orgID string) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}
	items, err := s.store.ListManagedAgents(orgID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list agents", map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleAgentGroupMemberships(w http.ResponseWriter, r *http.Request, orgID, agentID, groupID string) {
	if strings.TrimSpace(agentID) == "" {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "agent id is required in path", nil)
		return
	}

	switch r.Method {
	case http.MethodGet:
		if groupID != "" {
			writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET by id is not implemented yet", nil)
			return
		}
		groupIDs, err := s.store.ListGroupIDsForAgent(orgID, agentID)
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list agent groups", map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"agent_id":  agentID,
			"group_ids": groupIDs,
		})
		return
	case http.MethodPost:
		if groupID != "" {
			writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST is only allowed on collection endpoint", nil)
			return
		}
		var req struct {
			GroupID string `json:"group_id"`
		}
		if err := decodeJSONBody(r, &req); err != nil {
			writeAPIError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid membership payload", map[string]any{"error": err.Error()})
			return
		}
		req.GroupID = strings.TrimSpace(req.GroupID)
		if req.GroupID == "" {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "group_id is required", nil)
			return
		}
		currentGroupIDs, err := s.store.ListGroupIDsForAgent(orgID, agentID)
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load current agent groups", map[string]any{"error": err.Error()})
			return
		}
		candidateGroupIDs := append([]string{}, currentGroupIDs...)
		if !slices.Contains(candidateGroupIDs, req.GroupID) {
			candidateGroupIDs = append(candidateGroupIDs, req.GroupID)
		}
		lockoutIssues, err := s.validateAgentMembershipLockout(orgID, agentID, candidateGroupIDs)
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to validate lockout risk for membership create", map[string]any{"error": err.Error()})
			return
		}
		if len(lockoutIssues) > 0 {
			writeAPIError(w, http.StatusConflict, "LOCKOUT_RISK_DETECTED", "candidate membership change failed lockout-prevention checks", map[string]any{"issues": lockoutIssues})
			return
		}
		err = s.store.AssignAgentToGroup(orgID, agentID, req.GroupID)
		if err != nil {
			switch {
			case errors.Is(err, ErrNotFound):
				writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "agent or group not found", nil)
				return
			case errors.Is(err, ErrMembershipAlreadyExists):
				writeAPIError(w, http.StatusConflict, "CONFLICT", "membership already exists", nil)
				return
			default:
				writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to assign agent to group", map[string]any{"error": err.Error()})
				return
			}
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"agent_id": agentID,
			"group_id": req.GroupID,
		})
		return
	case http.MethodDelete:
		if strings.TrimSpace(groupID) == "" {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "group id is required in path", nil)
			return
		}
		currentGroupIDs, err := s.store.ListGroupIDsForAgent(orgID, agentID)
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load current agent groups", map[string]any{"error": err.Error()})
			return
		}
		candidateGroupIDs := make([]string, 0, len(currentGroupIDs))
		for _, existingID := range currentGroupIDs {
			if existingID == groupID {
				continue
			}
			candidateGroupIDs = append(candidateGroupIDs, existingID)
		}
		lockoutIssues, err := s.validateAgentMembershipLockout(orgID, agentID, candidateGroupIDs)
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to validate lockout risk for membership delete", map[string]any{"error": err.Error()})
			return
		}
		if len(lockoutIssues) > 0 {
			writeAPIError(w, http.StatusConflict, "LOCKOUT_RISK_DETECTED", "candidate membership change failed lockout-prevention checks", map[string]any{"issues": lockoutIssues})
			return
		}
		err = s.store.RemoveAgentFromGroup(orgID, agentID, groupID)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "membership not found", nil)
				return
			}
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to remove agent from group", map[string]any{"error": err.Error()})
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	default:
		writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", nil)
		return
	}
}

func validateNetworkObjectPayload(req *shared.NetworkObject) error {
	req.Type = strings.ToLower(strings.TrimSpace(req.Type))
	if strings.TrimSpace(req.Name) == "" || req.Type == "" || len(req.Values) == 0 {
		return errors.New("name, type and values are required")
	}
	if req.Type != "host" && req.Type != "network" && req.Type != "range" {
		return errors.New("type must be host, network or range")
	}
	return nil
}

func validateServiceObjectPayload(req *shared.ServiceObject) error {
	req.Protocol = strings.ToLower(strings.TrimSpace(req.Protocol))
	if strings.TrimSpace(req.Name) == "" || req.Protocol == "" || len(req.Ports) == 0 {
		return errors.New("name, protocol and ports are required")
	}
	if req.Protocol != "tcp" && req.Protocol != "udp" && req.Protocol != "icmp" && req.Protocol != "all" {
		return errors.New("protocol must be tcp, udp, icmp or all")
	}
	return nil
}

func validateRulePayload(req *shared.Rule) error {
	if strings.TrimSpace(req.Table) == "" {
		req.Table = "inet"
	}
	if strings.TrimSpace(req.Chain) == "" {
		req.Chain = "input"
	}
	if req.Priority < 200 {
		return errors.New("priority must be >= 200 (0-199 reserved for inline safety rules)")
	}
	req.Action = strings.ToLower(strings.TrimSpace(req.Action))
	if req.Action == "" {
		return errors.New("action is required")
	}
	if req.Source.Type == "" {
		req.Source.Type = "any"
	}
	if req.Destination.Type == "" {
		req.Destination.Type = "any"
	}
	if req.Service.Type == "" {
		req.Service.Type = "any"
	}
	req.TargetScope = strings.ToLower(strings.TrimSpace(req.TargetScope))
	if req.TargetScope == "" {
		req.TargetScope = "all"
	}
	switch req.TargetScope {
	case "all":
		req.TargetRef = ""
	case "group", "agent":
		req.TargetRef = strings.TrimSpace(req.TargetRef)
		if req.TargetRef == "" {
			return errors.New("target_ref is required for target_scope group or agent")
		}
	default:
		return errors.New("target_scope must be all, group or agent")
	}
	return nil
}

func (s *Server) validateRuleTargetReference(orgID string, req *shared.Rule) error {
	switch req.TargetScope {
	case "all":
		return nil
	case "group":
		if !s.store.groupExistsInOrg(orgID, req.TargetRef) {
			return errors.New("target_ref group does not exist")
		}
		return nil
	case "agent":
		if !s.store.agentExistsInOrg(orgID, req.TargetRef) {
			return errors.New("target_ref agent does not exist")
		}
		return nil
	default:
		return errors.New("invalid target_scope")
	}
}

func buildDryRunStatusReport(agentID string, policy shared.Policy, validation shared.PolicyValidationResponse, checksum string, execMS int) shared.StatusReport {
	errorsOut := validationIssuesToStatusErrors(validation.Errors)
	errorsOut = append(errorsOut, validationIssuesToStatusErrors(validation.Warnings)...)
	errorsOut = append(errorsOut, shared.StatusError{
		Code:      "DRY_RUN_ONLY",
		Message:   "dry-run simulation only; no firewall changes were applied",
		Severity:  "warning",
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	})

	status := "success"
	rulesApplied := len(policy.Rules)
	rulesFailed := 0
	if !validation.Valid {
		status = "failure"
		rulesApplied = 0
		rulesFailed = len(policy.Rules)
	}

	return shared.StatusReport{
		AgentID:   agentID,
		PolicyID:  policy.PolicyID,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Status:    status,
		Checksum:  checksum,
		Metrics: shared.StatusMetrics{
			RulesApplied:    rulesApplied,
			RulesFailed:     rulesFailed,
			ExecutionTimeMS: execMS,
		},
		Errors: errorsOut,
	}
}

func validationIssuesToStatusErrors(items []shared.ValidationIssue) []shared.StatusError {
	out := make([]shared.StatusError, 0, len(items))
	for _, item := range items {
		severity := strings.ToLower(strings.TrimSpace(item.Severity))
		if severity == "" {
			severity = "error"
		}
		msg := item.Message
		if strings.TrimSpace(item.Field) != "" {
			msg = fmt.Sprintf("%s (%s)", item.Message, item.Field)
		}
		out = append(out, shared.StatusError{
			Code:      item.Code,
			Message:   msg,
			Severity:  severity,
			Timestamp: time.Now().UTC().Format(time.RFC3339),
		})
	}
	return out
}

func (s *Server) validateManagementWriteLockout(orgID string, mutate func(*policyDraft) error) ([]shared.ValidationIssue, error) {
	draft, err := s.loadPolicyDraft(orgID)
	if err != nil {
		return nil, err
	}
	if err := mutate(&draft); err != nil {
		return nil, err
	}

	type target struct {
		agentID  string
		groupIDs []string
		label    string
	}
	targets := []target{
		{
			agentID:  "management-write-preflight",
			groupIDs: []string{},
			label:    "all",
		},
	}
	targetSeen := map[string]struct{}{
		"all": {},
	}

	for _, rule := range draft.rules {
		scope := strings.ToLower(strings.TrimSpace(rule.TargetScope))
		ref := strings.TrimSpace(rule.TargetRef)
		switch scope {
		case "group":
			if ref == "" {
				continue
			}
			key := "group:" + ref
			if _, exists := targetSeen[key]; exists {
				continue
			}
			targetSeen[key] = struct{}{}
			targets = append(targets, target{
				agentID:  "management-write-preflight-group-" + ref,
				groupIDs: []string{ref},
				label:    key,
			})
		case "agent":
			if ref == "" {
				continue
			}
			key := "agent:" + ref
			if _, exists := targetSeen[key]; exists {
				continue
			}
			targetSeen[key] = struct{}{}
			targets = append(targets, target{
				agentID:  ref,
				groupIDs: []string{},
				label:    key,
			})
		}
	}

	issues := make([]shared.ValidationIssue, 0)
	for _, target := range targets {
		targetedRules, _, _ := filterRulesForAgent(draft.rules, target.agentID, target.groupIDs)
		candidate := s.buildPolicyFromData(
			target.agentID,
			orgID,
			target.groupIDs,
			draft.networkObjects,
			draft.serviceObjects,
			targetedRules,
		)
		validationErrors, _ := validateCandidatePolicy(candidate, s.cfg)
		for _, v := range validationErrors {
			if strings.EqualFold(v.Code, "LOCKOUT_RISK_DETECTED") {
				if target.label != "all" {
					v.Message = fmt.Sprintf("%s [%s]", v.Message, target.label)
				}
				issues = append(issues, v)
			}
		}
	}
	return issues, nil
}

func (s *Server) validateAgentMembershipLockout(orgID, agentID string, candidateGroupIDs []string) ([]shared.ValidationIssue, error) {
	draft, err := s.loadPolicyDraft(orgID)
	if err != nil {
		return nil, err
	}
	targetedRules, _, _ := filterRulesForAgent(draft.rules, agentID, candidateGroupIDs)
	candidate := s.buildPolicyFromData(
		agentID,
		orgID,
		candidateGroupIDs,
		draft.networkObjects,
		draft.serviceObjects,
		targetedRules,
	)
	validationErrors, _ := validateCandidatePolicy(candidate, s.cfg)
	issues := make([]shared.ValidationIssue, 0)
	for _, v := range validationErrors {
		if strings.EqualFold(v.Code, "LOCKOUT_RISK_DETECTED") {
			issues = append(issues, v)
		}
	}
	return issues, nil
}

func (s *Server) loadPolicyDraft(orgID string) (policyDraft, error) {
	networkObjects, err := s.store.ListNetworkObjects(orgID)
	if err != nil {
		return policyDraft{}, err
	}
	serviceObjects, err := s.store.ListServiceObjects(orgID)
	if err != nil {
		return policyDraft{}, err
	}
	rules, err := s.store.ListRules(orgID)
	if err != nil {
		return policyDraft{}, err
	}
	return policyDraft{
		networkObjects: networkObjects,
		serviceObjects: serviceObjects,
		rules:          rules,
	}, nil
}

func (s *Server) authenticateAgent(w http.ResponseWriter, r *http.Request) (*TokenClaims, bool) {
	bearer, err := parseBearerToken(r.Header.Get("Authorization"))
	if err != nil {
		writeAPIError(w, http.StatusUnauthorized, "INVALID_TOKEN", "missing or invalid Authorization header", nil)
		return nil, false
	}

	claims, err := validateAccessToken(s.cfg.JWTSecret, bearer, time.Now().UTC())
	if err != nil {
		writeAPIError(w, http.StatusUnauthorized, "INVALID_TOKEN", "token validation failed", map[string]any{"error": err.Error()})
		return nil, false
	}

	return claims, true
}

func (s *Server) authenticateManagementAPI(w http.ResponseWriter, r *http.Request) (string, bool) {
	token := strings.TrimSpace(r.Header.Get("X-API-Key"))
	if token == "" {
		bearer, err := parseBearerToken(r.Header.Get("Authorization"))
		if err != nil {
			writeAPIError(w, http.StatusUnauthorized, "INVALID_TOKEN", "missing management API token", nil)
			return "", false
		}
		token = bearer
	}

	if hasMatchingToken(token, s.cfg.ManagementAPITokens) {
		return managementRoleWrite, true
	}
	if hasMatchingToken(token, s.cfg.ManagementAPIReadOnlyTokens) {
		return managementRoleRead, true
	}

	writeAPIError(w, http.StatusUnauthorized, "INVALID_TOKEN", "invalid management API token", nil)
	return "", false
}

func hasMatchingToken(candidate string, allowedTokens []string) bool {
	for _, allowed := range allowedTokens {
		if strings.TrimSpace(allowed) == "" {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(candidate), []byte(allowed)) == 1 {
			return true
		}
	}
	return false
}

func isManagementWriteMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}

func (s *Server) logManagementAuditEvent(r *http.Request, orgID, resource, role, tokenFingerprint string, statusCode int, duration time.Duration) {
	log.Printf(
		"management audit method=%s path=%s org=%s resource=%s role=%s token_fingerprint=%s remote=%s user_agent=%q status=%d duration_ms=%d",
		r.Method,
		r.URL.Path,
		orgID,
		resource,
		role,
		tokenFingerprint,
		clientIPFromRequest(r),
		r.UserAgent(),
		statusCode,
		duration.Milliseconds(),
	)
}

func managementOrgIDFromPath(path string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) >= 3 && parts[0] == "api" && parts[1] == "organizations" {
		return parts[2]
	}
	return "unknown"
}

func managementResourceFromPath(path string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) >= 4 && parts[0] == "api" && parts[1] == "organizations" {
		if parts[3] == "groups" {
			return "agent_group"
		}
		if parts[3] == "agents" {
			if len(parts) >= 6 && parts[5] == "groups" {
				return "agent_group_membership"
			}
			return "agent"
		}
	}
	if len(parts) >= 5 && parts[0] == "api" && parts[1] == "organizations" && parts[3] == "objects" {
		switch parts[4] {
		case "network":
			return "network_object"
		case "service":
			return "service_object"
		}
	}
	if len(parts) >= 4 && parts[0] == "api" && parts[1] == "organizations" && parts[3] == "rules" {
		return "rule"
	}
	return "unknown"
}

func managementTokenFingerprint(r *http.Request) string {
	token := strings.TrimSpace(r.Header.Get("X-API-Key"))
	if token == "" {
		bearer, err := parseBearerToken(r.Header.Get("Authorization"))
		if err != nil {
			return "missing"
		}
		token = bearer
	}
	if token == "" {
		return "missing"
	}

	hasher := fnv.New32a()
	_, _ = hasher.Write([]byte(token))
	return fmt.Sprintf("%08x", hasher.Sum32())
}

func clientIPFromRequest(r *http.Request) string {
	xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For"))
	if xff != "" {
		first := strings.TrimSpace(strings.Split(xff, ",")[0])
		if first != "" {
			return first
		}
	}
	return strings.TrimSpace(r.RemoteAddr)
}

type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) statusCode() int {
	if w.status == 0 {
		return http.StatusOK
	}
	return w.status
}

func (s *Server) buildPolicy(agentID string) shared.Policy {
	diagnostics := s.generatePolicyDiagnostics(s.cfg.OrganizationID, agentID)
	return diagnostics.Policy
}

func (s *Server) generatePolicyDiagnostics(orgID, agentID string) policyDiagnostics {
	dbNetworks, err := s.store.ListNetworkObjects(orgID)
	loadWarnings := make([]string, 0)
	if err != nil {
		loadWarnings = append(loadWarnings, fmt.Sprintf("failed to list network objects: %v", err))
		dbNetworks = []shared.NetworkObject{}
	}

	dbServices, err := s.store.ListServiceObjects(orgID)
	if err != nil {
		loadWarnings = append(loadWarnings, fmt.Sprintf("failed to list service objects: %v", err))
		dbServices = []shared.ServiceObject{}
	}

	dbRules, err := s.store.ListRules(orgID)
	if err != nil {
		loadWarnings = append(loadWarnings, fmt.Sprintf("failed to list rules: %v", err))
		dbRules = []shared.Rule{}
	}

	agentGroupIDs, err := s.store.ListGroupIDsForAgent(orgID, agentID)
	if err != nil {
		loadWarnings = append(loadWarnings, fmt.Sprintf("failed to list agent groups: %v", err))
		agentGroupIDs = []string{}
	}

	targetedRules, matchedRuleIDs, skippedRuleIDs := filterRulesForAgent(dbRules, agentID, agentGroupIDs)

	inlineServices := s.inlineServiceObjects()
	inlineRules := s.inlineSafetyRules()
	serviceObjects, skippedServiceIDs := mergeServiceObjectsWithDiagnostics(inlineServices, dbServices)
	rules := mergeRules(inlineRules, targetedRules)

	policy := s.buildPolicyFromData(agentID, orgID, agentGroupIDs, dbNetworks, dbServices, targetedRules)
	return policyDiagnostics{
		DBNetworkObjects:        dbNetworks,
		DBServiceObjects:        dbServices,
		DBRules:                 dbRules,
		AgentGroupIDs:           agentGroupIDs,
		InlineServiceObjects:    inlineServices,
		InlineRules:             inlineRules,
		TargetMatchedRuleIDs:    matchedRuleIDs,
		TargetSkippedRuleIDs:    skippedRuleIDs,
		FinalServiceObjects:     serviceObjects,
		FinalRules:              rules,
		SkippedServiceObjectIDs: skippedServiceIDs,
		LoadWarnings:            loadWarnings,
		Policy:                  policy,
	}
}

func (s *Server) buildPolicyFromData(agentID, orgID string, agentGroupIDs []string, dbNetworks []shared.NetworkObject, dbServices []shared.ServiceObject, dbRules []shared.Rule) shared.Policy {
	inlineServices := s.inlineServiceObjects()
	inlineRules := s.inlineSafetyRules()
	serviceObjects := mergeServiceObjects(inlineServices, dbServices)
	rules := mergeRules(inlineRules, dbRules)

	policyHash := fnv.New32a()
	hashPayload, _ := json.Marshal(map[string]any{
		"ssh_port":      s.cfg.SSHPort,
		"ssh_cidrs":     s.cfg.SSHAllowCIDRs,
		"api_port":      s.cfg.APIPort,
		"api_cidrs":     s.cfg.APIAllowCIDRs,
		"agent_groups":  agentGroupIDs,
		"networks":      dbNetworks,
		"services":      serviceObjects,
		"rules":         rules,
		"policy_schema": "v5",
	})
	_, _ = policyHash.Write(hashPayload)
	policyID := fmt.Sprintf("poc-policy-%x", policyHash.Sum32())

	return shared.Policy{
		PolicyID:                  policyID,
		Version:                   "1.0",
		Timestamp:                 time.Now().UTC().Format(time.RFC3339),
		OrganizationID:            orgID,
		AgentID:                   agentID,
		AgentGroups:               agentGroupIDs,
		ConfirmationRequired:      false,
		ConfirmationTimeoutSecond: 0,
		DefaultPolicy: shared.DefaultPolicy{
			Input:   "drop",
			Forward: "drop",
			Output:  "accept",
		},
		Objects: shared.Objects{
			Network: dbNetworks,
			Service: serviceObjects,
			FQDN:    []shared.FQDNObject{},
		},
		Rules: rules,
		Sets:  []shared.SetDef{},
	}
}

func (s *Server) inlineServiceObjects() []shared.ServiceObject {
	return []shared.ServiceObject{
		{
			ID:       "svc_https",
			Name:     "HTTPS",
			Protocol: "tcp",
			Ports:    []string{"443"},
		},
		{
			ID:       "svc_ssh",
			Name:     "SSH",
			Protocol: "tcp",
			Ports:    []string{fmt.Sprintf("%d", s.cfg.SSHPort)},
		},
		{
			ID:       "svc_control_plane_api",
			Name:     "Control Plane API",
			Protocol: "tcp",
			Ports:    []string{fmt.Sprintf("%d", s.cfg.APIPort)},
		},
	}
}

func (s *Server) inlineSafetyRules() []shared.Rule {
	rules := []shared.Rule{
		{
			ID:       "rule-allow-egress-https",
			Priority: 100,
			Table:    "inet",
			Chain:    "output",
			Source: shared.ObjectRef{
				Type:  "any",
				Value: "",
			},
			Destination: shared.ObjectRef{
				Type:  "any",
				Value: "",
			},
			Service: shared.ObjectRef{
				Type:  "object",
				Value: "svc_https",
			},
			Action:      "accept",
			Description: "Allow outbound HTTPS for control-plane communication",
		},
	}

	for idx, cidr := range s.cfg.SSHAllowCIDRs {
		cleanCIDR := strings.TrimSpace(cidr)
		if cleanCIDR == "" {
			continue
		}
		rules = append(rules, shared.Rule{
			ID:       fmt.Sprintf("rule-allow-ssh-lan-%d", idx+1),
			Priority: 10 + idx,
			Table:    "inet",
			Chain:    "input",
			Source: shared.ObjectRef{
				Type:  "network",
				Value: cleanCIDR,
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
			Description: "Allow SSH from LAN",
		})
	}

	for idx, cidr := range s.cfg.APIAllowCIDRs {
		cleanCIDR := strings.TrimSpace(cidr)
		if cleanCIDR == "" {
			continue
		}
		rules = append(rules, shared.Rule{
			ID:       fmt.Sprintf("rule-allow-api-lan-%d", idx+1),
			Priority: 30 + idx,
			Table:    "inet",
			Chain:    "input",
			Source: shared.ObjectRef{
				Type:  "network",
				Value: cleanCIDR,
			},
			Destination: shared.ObjectRef{
				Type:  "any",
				Value: "",
			},
			Service: shared.ObjectRef{
				Type:  "object",
				Value: "svc_control_plane_api",
			},
			Action:      "accept",
			Description: "Allow Control Plane API from LAN",
		})
	}

	return rules
}

func mergeServiceObjects(inline, fromDB []shared.ServiceObject) []shared.ServiceObject {
	out, _ := mergeServiceObjectsWithDiagnostics(inline, fromDB)
	return out
}

func mergeServiceObjectsWithDiagnostics(inline, fromDB []shared.ServiceObject) ([]shared.ServiceObject, []string) {
	out := make([]shared.ServiceObject, 0, len(inline)+len(fromDB))
	seen := make(map[string]bool, len(inline)+len(fromDB))
	skipped := make([]string, 0)

	for _, svc := range inline {
		if strings.TrimSpace(svc.ID) == "" {
			continue
		}
		seen[svc.ID] = true
		out = append(out, svc)
	}
	for _, svc := range fromDB {
		if strings.TrimSpace(svc.ID) == "" {
			continue
		}
		if seen[svc.ID] {
			log.Printf("skipping db service object with duplicate id=%s", svc.ID)
			skipped = append(skipped, svc.ID)
			continue
		}
		seen[svc.ID] = true
		out = append(out, svc)
	}

	return out, skipped
}

func mergeRules(inline, fromDB []shared.Rule) []shared.Rule {
	out := make([]shared.Rule, 0, len(inline)+len(fromDB))
	out = append(out, inline...)
	out = append(out, fromDB...)

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Priority == out[j].Priority {
			return out[i].ID < out[j].ID
		}
		return out[i].Priority < out[j].Priority
	})
	return out
}

func filterRulesForAgent(rules []shared.Rule, agentID string, groupIDs []string) ([]shared.Rule, []string, []string) {
	groupSet := make(map[string]struct{}, len(groupIDs))
	for _, groupID := range groupIDs {
		clean := strings.TrimSpace(groupID)
		if clean == "" {
			continue
		}
		groupSet[clean] = struct{}{}
	}

	filtered := make([]shared.Rule, 0, len(rules))
	matchedIDs := make([]string, 0, len(rules))
	skippedIDs := make([]string, 0, len(rules))

	for _, rule := range rules {
		scope := strings.ToLower(strings.TrimSpace(rule.TargetScope))
		if scope == "" {
			scope = "all"
		}
		ref := strings.TrimSpace(rule.TargetRef)
		matched := false
		switch scope {
		case "all":
			matched = true
		case "group":
			if _, ok := groupSet[ref]; ok {
				matched = true
			}
		case "agent":
			if ref != "" && ref == agentID {
				matched = true
			}
		default:
			// Invalid scope should be ignored here; payload validation blocks bad writes.
		}

		if matched {
			filtered = append(filtered, rule)
			matchedIDs = append(matchedIDs, rule.ID)
		} else {
			skippedIDs = append(skippedIDs, rule.ID)
		}
	}

	return filtered, matchedIDs, skippedIDs
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("failed to write json response: %v", err)
	}
}

func writeAPIError(w http.ResponseWriter, status int, code, message string, details map[string]any) {
	writeJSON(w, status, shared.APIErrorResponse{
		Error: shared.APIError{
			Code:    code,
			Message: message,
			Details: details,
		},
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		RequestID: uuid.NewString(),
	})
}

func decodeJSONBody(r *http.Request, out any) error {
	defer r.Body.Close()

	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}

	dec := json.NewDecoder(io.NopCloser(io.MultiReader(bytesReader(body))))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return err
	}
	return nil
}

func decodeOptionalJSONBody(r *http.Request, out any) error {
	defer r.Body.Close()

	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(body)) == "" {
		return nil
	}

	dec := json.NewDecoder(io.NopCloser(io.MultiReader(bytesReader(body))))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return err
	}
	return nil
}

func bytesReader(b []byte) *byteReader {
	return &byteReader{data: b}
}

type byteReader struct {
	data []byte
	pos  int
}

func (r *byteReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	n := copy(p, r.data[r.pos:])
	r.pos += n
	return n, nil
}
