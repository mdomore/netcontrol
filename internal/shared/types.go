package shared

type OSInfo struct {
	Distribution string `json:"distribution"`
	Version      string `json:"version"`
	Kernel       string `json:"kernel"`
}

type NetworkInterface struct {
	Name string   `json:"name"`
	IPv4 []string `json:"ipv4"`
	IPv6 []string `json:"ipv6"`
}

type NetworkInfo struct {
	Interfaces []NetworkInterface `json:"interfaces"`
}

type NftablesInfo struct {
	Version   string `json:"version"`
	Available bool   `json:"available"`
}

type RegistrationRequest struct {
	Hostname        string       `json:"hostname"`
	OS              OSInfo       `json:"os"`
	Network         NetworkInfo  `json:"network"`
	Nftables        NftablesInfo `json:"nftables"`
	ActivationToken string       `json:"activation_token"`
}

type RegistrationResponse struct {
	AgentID             string `json:"agent_id"`
	AccessToken         string `json:"access_token"`
	RefreshToken        string `json:"refresh_token"`
	OrganizationID      string `json:"organization_id"`
	PollIntervalSeconds int    `json:"poll_interval_seconds"`
	ExpiresAt           string `json:"expires_at"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type RefreshResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresAt   string `json:"expires_at"`
}

type DefaultPolicy struct {
	Input   string `json:"input"`
	Forward string `json:"forward"`
	Output  string `json:"output"`
}

type ObjectRef struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type InterfaceMatch struct {
	In  string `json:"in,omitempty"`
	Out string `json:"out,omitempty"`
}

type NATConfig struct {
	Type string `json:"type,omitempty"`
	To   string `json:"to,omitempty"`
}

type Rule struct {
	ID          string         `json:"id"`
	Priority    int            `json:"priority"`
	Table       string         `json:"table"`
	Chain       string         `json:"chain"`
	Description string         `json:"description,omitempty"`
	TargetScope string         `json:"target_scope,omitempty"`
	TargetRef   string         `json:"target_ref,omitempty"`
	Source      ObjectRef      `json:"source"`
	Destination ObjectRef      `json:"destination"`
	Service     ObjectRef      `json:"service"`
	Interface   InterfaceMatch `json:"interface,omitempty"`
	Action      string         `json:"action"`
	LogPrefix   string         `json:"log_prefix,omitempty"`
	NAT         NATConfig      `json:"nat,omitempty"`
}

type NetworkObject struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Values      []string `json:"values"`
	Description string   `json:"description,omitempty"`
}

type ServiceObject struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Protocol    string   `json:"protocol"`
	Ports       []string `json:"ports"`
	Description string   `json:"description,omitempty"`
}

type FQDNObject struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Domains     []string `json:"domains"`
	ResolveIPv4 bool     `json:"resolve_ipv4"`
	ResolveIPv6 bool     `json:"resolve_ipv6"`
	TTLSeconds  int      `json:"ttl_seconds"`
	Description string   `json:"description,omitempty"`
}

type Objects struct {
	Network []NetworkObject `json:"network"`
	Service []ServiceObject `json:"service"`
	FQDN    []FQDNObject    `json:"fqdn"`
}

type SetDef struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Elements []string `json:"elements"`
}

type Policy struct {
	PolicyID                  string        `json:"policy_id"`
	Version                   string        `json:"version"`
	Timestamp                 string        `json:"timestamp"`
	OrganizationID            string        `json:"organization_id"`
	AgentID                   string        `json:"agent_id"`
	AgentGroups               []string      `json:"agent_groups"`
	ConfirmationRequired      bool          `json:"confirmation_required"`
	ConfirmationTimeoutSecond int           `json:"confirmation_timeout_seconds"`
	DefaultPolicy             DefaultPolicy `json:"default_policy"`
	Objects                   Objects       `json:"objects"`
	Rules                     []Rule        `json:"rules"`
	Sets                      []SetDef      `json:"sets"`
}

type AgentGroup struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type ManagedAgent struct {
	ID             string   `json:"id"`
	Hostname       string   `json:"hostname"`
	OrganizationID string   `json:"organization_id"`
	RegisteredAt   string   `json:"registered_at"`
	LastSeenAt     string   `json:"last_seen_at"`
	GroupIDs       []string `json:"group_ids"`
}

type StatusError struct {
	RuleID    string `json:"rule_id,omitempty"`
	Code      string `json:"code,omitempty"`
	Message   string `json:"message"`
	Severity  string `json:"severity"`
	Timestamp string `json:"timestamp,omitempty"`
}

type StatusMetrics struct {
	RulesApplied    int `json:"rules_applied"`
	RulesFailed     int `json:"rules_failed"`
	ExecutionTimeMS int `json:"execution_time_ms"`
}

type ConfirmationStatus struct {
	Required             bool   `json:"required"`
	Status               string `json:"status"`
	TimeoutAt            string `json:"timeout_at,omitempty"`
	TimeRemainingSeconds int    `json:"time_remaining_seconds,omitempty"`
}

type FQDNUpdate struct {
	ObjectID     string   `json:"object_id"`
	Timestamp    string   `json:"timestamp"`
	Added        []string `json:"added"`
	Removed      []string `json:"removed"`
	CurrentCount int      `json:"current_count"`
}

type StatusReport struct {
	AgentID         string             `json:"agent_id"`
	PolicyID        string             `json:"policy_id"`
	Timestamp       string             `json:"timestamp"`
	Status          string             `json:"status"`
	AppliedAt       string             `json:"applied_at,omitempty"`
	Checksum        string             `json:"checksum,omitempty"`
	NftablesVersion string             `json:"nftables_version,omitempty"`
	KernelVersion   string             `json:"kernel_version,omitempty"`
	Errors          []StatusError      `json:"errors,omitempty"`
	Metrics         StatusMetrics      `json:"metrics"`
	Confirmation    ConfirmationStatus `json:"confirmation,omitempty"`
	FQDNUpdates     []FQDNUpdate       `json:"fqdn_updates,omitempty"`
}

type StatusResponse struct {
	Received  bool   `json:"received"`
	Timestamp string `json:"timestamp"`
}

type APIError struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

type APIErrorResponse struct {
	Error     APIError `json:"error"`
	Timestamp string   `json:"timestamp"`
	RequestID string   `json:"request_id"`
}

type ValidationIssue struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	Severity string `json:"severity"`
	Field    string `json:"field,omitempty"`
}

type PolicyValidationResponse struct {
	Valid     bool              `json:"valid"`
	Errors    []ValidationIssue `json:"errors"`
	Warnings  []ValidationIssue `json:"warnings"`
	Timestamp string            `json:"timestamp"`
}

type PolicyDryRunRequest struct {
	OrganizationID string `json:"organization_id,omitempty"`
	AgentID        string `json:"agent_id,omitempty"`
	IncludePolicy  bool   `json:"include_policy,omitempty"`
}

type PolicyDryRunResponse struct {
	DryRun         bool                     `json:"dry_run"`
	OrganizationID string                   `json:"organization_id"`
	AgentID        string                   `json:"agent_id"`
	PolicyID       string                   `json:"policy_id"`
	PolicyChecksum string                   `json:"policy_checksum"`
	WouldApply     bool                     `json:"would_apply"`
	Validation     PolicyValidationResponse `json:"validation"`
	Report         StatusReport             `json:"report"`
	LoadWarnings   []string                 `json:"load_warnings,omitempty"`
	Policy         *Policy                  `json:"policy,omitempty"`
	Timestamp      string                   `json:"timestamp"`
}
