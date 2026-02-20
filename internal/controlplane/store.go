package controlplane

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mdomore/netcontrol/internal/shared"
	_ "modernc.org/sqlite"
)

var ErrAgentAlreadyRegistered = errors.New("agent already registered")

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
