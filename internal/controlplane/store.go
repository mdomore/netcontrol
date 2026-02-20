package controlplane

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/mdomore/netcontrol/internal/shared"
	_ "modernc.org/sqlite"
)

var ErrAgentAlreadyRegistered = errors.New("agent already registered")
var ErrObjectAlreadyExists = errors.New("object already exists")
var ErrRulePriorityConflict = errors.New("rule priority conflict")
var ErrNotFound = errors.New("record not found")

type AgentRecord struct {
	ID           string    `json:"id"`
	Hostname     string    `json:"hostname"`
	Organization string    `json:"organization_id"`
	RegisteredAt time.Time `json:"registered_at"`
	LastSeenAt   time.Time `json:"last_seen_at"`
}

type Store struct {
	db *sql.DB
}

func NewStore(dbPath string, tokens []string) (*Store, error) {
	if strings.TrimSpace(dbPath) == "" {
		return nil, errors.New("db path is empty")
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite db: %w", err)
	}

	store := &Store{db: db}
	if err := store.initSchema(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := store.seedActivationTokens(tokens); err != nil {
		_ = db.Close()
		return nil, err
	}

	return store, nil
}

func (s *Store) ConsumeActivationToken(token string) bool {
	res, err := s.db.Exec(
		`UPDATE activation_tokens SET used = 1, updated_at = ? WHERE token = ? AND used = 0`,
		time.Now().UTC().Format(time.RFC3339),
		token,
	)
	if err != nil {
		return false
	}

	rows, err := res.RowsAffected()
	if err != nil {
		return false
	}
	return rows == 1
}

func (s *Store) RegisterAgent(agent AgentRecord) error {
	_, err := s.db.Exec(
		`INSERT INTO agents(id, hostname, organization_id, registered_at, last_seen_at) VALUES (?, ?, ?, ?, ?)`,
		agent.ID,
		agent.Hostname,
		agent.Organization,
		agent.RegisteredAt.Format(time.RFC3339),
		agent.LastSeenAt.Format(time.RFC3339),
	)
	if err != nil {
		if isUniqueConstraintErr(err) {
			return ErrAgentAlreadyRegistered
		}
		return err
	}
	return nil
}

func (s *Store) TouchAgent(agentID string) {
	_, _ = s.db.Exec(
		`UPDATE agents SET last_seen_at = ? WHERE id = ?`,
		time.Now().UTC().Format(time.RFC3339),
		agentID,
	)
}

func (s *Store) AgentExists(agentID string) bool {
	var exists int
	err := s.db.QueryRow(`SELECT 1 FROM agents WHERE id = ? LIMIT 1`, agentID).Scan(&exists)
	return err == nil && exists == 1
}

func (s *Store) SaveStatus(report shared.StatusReport) {
	payload, err := json.Marshal(report)
	if err != nil {
		return
	}
	_, _ = s.db.Exec(
		`INSERT INTO status_reports(agent_id, payload, updated_at) VALUES (?, ?, ?)
		 ON CONFLICT(agent_id) DO UPDATE SET payload = excluded.payload, updated_at = excluded.updated_at`,
		report.AgentID,
		string(payload),
		time.Now().UTC().Format(time.RFC3339),
	)
}

func (s *Store) initSchema() error {
	schema := `
CREATE TABLE IF NOT EXISTS activation_tokens (
    token TEXT PRIMARY KEY,
    used INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS agents (
    id TEXT PRIMARY KEY,
    hostname TEXT NOT NULL UNIQUE,
    organization_id TEXT NOT NULL,
    registered_at TEXT NOT NULL,
    last_seen_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS status_reports (
    agent_id TEXT PRIMARY KEY,
    payload TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS network_objects (
    id TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL,
    name TEXT NOT NULL,
    type TEXT NOT NULL,
    values_json TEXT NOT NULL,
    description TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(organization_id, name)
);

CREATE TABLE IF NOT EXISTS service_objects (
    id TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL,
    name TEXT NOT NULL,
    protocol TEXT NOT NULL,
    ports_json TEXT NOT NULL,
    description TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(organization_id, name)
);

CREATE TABLE IF NOT EXISTS firewall_rules (
    id TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL,
    priority INTEGER NOT NULL,
    table_name TEXT NOT NULL,
    chain_name TEXT NOT NULL,
    description TEXT,
    source_type TEXT NOT NULL,
    source_value TEXT,
    destination_type TEXT NOT NULL,
    destination_value TEXT,
    service_type TEXT NOT NULL,
    service_value TEXT,
    action TEXT NOT NULL,
    log_prefix TEXT,
    nat_type TEXT,
    nat_to TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(organization_id, priority)
);
`
	_, err := s.db.Exec(schema)
	if err != nil {
		return fmt.Errorf("init sqlite schema: %w", err)
	}
	return nil
}

func (s *Store) seedActivationTokens(tokens []string) error {
	if len(tokens) == 0 {
		return nil
	}

	tx, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	stmt, err := tx.Prepare(`INSERT OR IGNORE INTO activation_tokens(token, used) VALUES (?, 0)`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, token := range tokens {
		clean := strings.TrimSpace(token)
		if clean == "" {
			continue
		}
		if _, err := stmt.Exec(clean); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func isUniqueConstraintErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique constraint failed") || strings.Contains(msg, "constraint failed")
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) CreateNetworkObject(orgID string, in shared.NetworkObject) (shared.NetworkObject, error) {
	if strings.TrimSpace(in.ID) == "" {
		in.ID = uuid.NewString()
	}
	now := time.Now().UTC().Format(time.RFC3339)
	valuesRaw, err := json.Marshal(in.Values)
	if err != nil {
		return shared.NetworkObject{}, err
	}

	_, err = s.db.Exec(
		`INSERT INTO network_objects(id, organization_id, name, type, values_json, description, created_at, updated_at)
         VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		in.ID,
		orgID,
		in.Name,
		in.Type,
		string(valuesRaw),
		in.Description,
		now,
		now,
	)
	if err != nil {
		if isUniqueConstraintErr(err) {
			return shared.NetworkObject{}, ErrObjectAlreadyExists
		}
		return shared.NetworkObject{}, err
	}

	return in, nil
}

func (s *Store) UpdateNetworkObject(orgID, objectID string, in shared.NetworkObject) (shared.NetworkObject, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	valuesRaw, err := json.Marshal(in.Values)
	if err != nil {
		return shared.NetworkObject{}, err
	}

	res, err := s.db.Exec(
		`UPDATE network_objects
		    SET name = ?, type = ?, values_json = ?, description = ?, updated_at = ?
		  WHERE organization_id = ? AND id = ?`,
		in.Name,
		in.Type,
		string(valuesRaw),
		in.Description,
		now,
		orgID,
		objectID,
	)
	if err != nil {
		if isUniqueConstraintErr(err) {
			return shared.NetworkObject{}, ErrObjectAlreadyExists
		}
		return shared.NetworkObject{}, err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return shared.NetworkObject{}, err
	}
	if rows == 0 {
		return shared.NetworkObject{}, ErrNotFound
	}

	in.ID = objectID
	return in, nil
}

func (s *Store) DeleteNetworkObject(orgID, objectID string) error {
	res, err := s.db.Exec(
		`DELETE FROM network_objects WHERE organization_id = ? AND id = ?`,
		orgID,
		objectID,
	)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ListRuleIDsReferencingNetworkObject(orgID, objectID string) ([]string, error) {
	rows, err := s.db.Query(
		`SELECT id
		   FROM firewall_rules
		  WHERE organization_id = ?
		    AND (
		          (LOWER(source_type) = 'object' AND source_value = ?)
		       OR (LOWER(destination_type) = 'object' AND destination_value = ?)
		    )
		  ORDER BY priority ASC, id ASC`,
		orgID,
		objectID,
		objectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]string, 0)
	for rows.Next() {
		var ruleID string
		if err := rows.Scan(&ruleID); err != nil {
			return nil, err
		}
		out = append(out, ruleID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) ListNetworkObjects(orgID string) ([]shared.NetworkObject, error) {
	rows, err := s.db.Query(
		`SELECT id, name, type, values_json, description FROM network_objects WHERE organization_id = ? ORDER BY name ASC`,
		orgID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]shared.NetworkObject, 0)
	for rows.Next() {
		var obj shared.NetworkObject
		var valuesRaw string
		if err := rows.Scan(&obj.ID, &obj.Name, &obj.Type, &valuesRaw, &obj.Description); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(valuesRaw), &obj.Values); err != nil {
			return nil, err
		}
		out = append(out, obj)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) CreateServiceObject(orgID string, in shared.ServiceObject) (shared.ServiceObject, error) {
	if strings.TrimSpace(in.ID) == "" {
		in.ID = uuid.NewString()
	}
	now := time.Now().UTC().Format(time.RFC3339)
	portsRaw, err := json.Marshal(in.Ports)
	if err != nil {
		return shared.ServiceObject{}, err
	}

	_, err = s.db.Exec(
		`INSERT INTO service_objects(id, organization_id, name, protocol, ports_json, description, created_at, updated_at)
         VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		in.ID,
		orgID,
		in.Name,
		in.Protocol,
		string(portsRaw),
		in.Description,
		now,
		now,
	)
	if err != nil {
		if isUniqueConstraintErr(err) {
			return shared.ServiceObject{}, ErrObjectAlreadyExists
		}
		return shared.ServiceObject{}, err
	}
	return in, nil
}

func (s *Store) UpdateServiceObject(orgID, objectID string, in shared.ServiceObject) (shared.ServiceObject, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	portsRaw, err := json.Marshal(in.Ports)
	if err != nil {
		return shared.ServiceObject{}, err
	}

	res, err := s.db.Exec(
		`UPDATE service_objects
		    SET name = ?, protocol = ?, ports_json = ?, description = ?, updated_at = ?
		  WHERE organization_id = ? AND id = ?`,
		in.Name,
		in.Protocol,
		string(portsRaw),
		in.Description,
		now,
		orgID,
		objectID,
	)
	if err != nil {
		if isUniqueConstraintErr(err) {
			return shared.ServiceObject{}, ErrObjectAlreadyExists
		}
		return shared.ServiceObject{}, err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return shared.ServiceObject{}, err
	}
	if rows == 0 {
		return shared.ServiceObject{}, ErrNotFound
	}

	in.ID = objectID
	return in, nil
}

func (s *Store) DeleteServiceObject(orgID, objectID string) error {
	res, err := s.db.Exec(
		`DELETE FROM service_objects WHERE organization_id = ? AND id = ?`,
		orgID,
		objectID,
	)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ListRuleIDsReferencingServiceObject(orgID, objectID string) ([]string, error) {
	rows, err := s.db.Query(
		`SELECT id
		   FROM firewall_rules
		  WHERE organization_id = ?
		    AND LOWER(service_type) = 'object'
		    AND service_value = ?
		  ORDER BY priority ASC, id ASC`,
		orgID,
		objectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]string, 0)
	for rows.Next() {
		var ruleID string
		if err := rows.Scan(&ruleID); err != nil {
			return nil, err
		}
		out = append(out, ruleID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) ListServiceObjects(orgID string) ([]shared.ServiceObject, error) {
	rows, err := s.db.Query(
		`SELECT id, name, protocol, ports_json, description FROM service_objects WHERE organization_id = ? ORDER BY name ASC`,
		orgID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]shared.ServiceObject, 0)
	for rows.Next() {
		var obj shared.ServiceObject
		var portsRaw string
		if err := rows.Scan(&obj.ID, &obj.Name, &obj.Protocol, &portsRaw, &obj.Description); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(portsRaw), &obj.Ports); err != nil {
			return nil, err
		}
		out = append(out, obj)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) CreateRule(orgID string, in shared.Rule) (shared.Rule, error) {
	if strings.TrimSpace(in.ID) == "" {
		in.ID = uuid.NewString()
	}
	if strings.TrimSpace(in.Table) == "" {
		in.Table = "inet"
	}
	if strings.TrimSpace(in.Chain) == "" {
		in.Chain = "input"
	}
	now := time.Now().UTC().Format(time.RFC3339)

	_, err := s.db.Exec(
		`INSERT INTO firewall_rules(
            id, organization_id, priority, table_name, chain_name, description,
            source_type, source_value, destination_type, destination_value,
            service_type, service_value, action, log_prefix, nat_type, nat_to,
            created_at, updated_at
         ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.ID,
		orgID,
		in.Priority,
		in.Table,
		in.Chain,
		in.Description,
		in.Source.Type,
		in.Source.Value,
		in.Destination.Type,
		in.Destination.Value,
		in.Service.Type,
		in.Service.Value,
		in.Action,
		in.LogPrefix,
		in.NAT.Type,
		in.NAT.To,
		now,
		now,
	)
	if err != nil {
		if isUniqueConstraintErr(err) {
			return shared.Rule{}, ErrRulePriorityConflict
		}
		return shared.Rule{}, err
	}
	return in, nil
}

func (s *Store) UpdateRule(orgID, ruleID string, in shared.Rule) (shared.Rule, error) {
	if strings.TrimSpace(in.Table) == "" {
		in.Table = "inet"
	}
	if strings.TrimSpace(in.Chain) == "" {
		in.Chain = "input"
	}

	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.Exec(
		`UPDATE firewall_rules
		    SET priority = ?, table_name = ?, chain_name = ?, description = ?,
		        source_type = ?, source_value = ?, destination_type = ?, destination_value = ?,
		        service_type = ?, service_value = ?, action = ?, log_prefix = ?, nat_type = ?, nat_to = ?, updated_at = ?
		  WHERE organization_id = ? AND id = ?`,
		in.Priority,
		in.Table,
		in.Chain,
		in.Description,
		in.Source.Type,
		in.Source.Value,
		in.Destination.Type,
		in.Destination.Value,
		in.Service.Type,
		in.Service.Value,
		in.Action,
		in.LogPrefix,
		in.NAT.Type,
		in.NAT.To,
		now,
		orgID,
		ruleID,
	)
	if err != nil {
		if isUniqueConstraintErr(err) {
			return shared.Rule{}, ErrRulePriorityConflict
		}
		return shared.Rule{}, err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return shared.Rule{}, err
	}
	if rows == 0 {
		return shared.Rule{}, ErrNotFound
	}

	in.ID = ruleID
	return in, nil
}

func (s *Store) DeleteRule(orgID, ruleID string) error {
	res, err := s.db.Exec(
		`DELETE FROM firewall_rules WHERE organization_id = ? AND id = ?`,
		orgID,
		ruleID,
	)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ListRules(orgID string) ([]shared.Rule, error) {
	rows, err := s.db.Query(
		`SELECT id, priority, table_name, chain_name, description,
                source_type, source_value, destination_type, destination_value,
                service_type, service_value, action, log_prefix, nat_type, nat_to
           FROM firewall_rules
          WHERE organization_id = ?
       ORDER BY priority ASC`,
		orgID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]shared.Rule, 0)
	for rows.Next() {
		var rule shared.Rule
		if err := rows.Scan(
			&rule.ID,
			&rule.Priority,
			&rule.Table,
			&rule.Chain,
			&rule.Description,
			&rule.Source.Type,
			&rule.Source.Value,
			&rule.Destination.Type,
			&rule.Destination.Value,
			&rule.Service.Type,
			&rule.Service.Value,
			&rule.Action,
			&rule.LogPrefix,
			&rule.NAT.Type,
			&rule.NAT.To,
		); err != nil {
			return nil, err
		}
		out = append(out, rule)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
