package controlplane

import (
	"errors"
	"sync"
	"time"

	"github.com/mdomore/netcontrol/internal/shared"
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
	mu sync.RWMutex

	activationTokens map[string]bool
	agentsByID       map[string]AgentRecord
	agentIDByHost    map[string]string
	lastStatusByID   map[string]shared.StatusReport
}

func NewStore(tokens []string) *Store {
	m := make(map[string]bool, len(tokens))
	for _, token := range tokens {
		m[token] = false
	}

	return &Store{
		activationTokens: m,
		agentsByID:       make(map[string]AgentRecord),
		agentIDByHost:    make(map[string]string),
		lastStatusByID:   make(map[string]shared.StatusReport),
	}
}

func (s *Store) ConsumeActivationToken(token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	used, ok := s.activationTokens[token]
	if !ok || used {
		return false
	}

	s.activationTokens[token] = true
	return true
}

func (s *Store) RegisterAgent(agent AgentRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.agentIDByHost[agent.Hostname]; exists {
		return ErrAgentAlreadyRegistered
	}

	s.agentsByID[agent.ID] = agent
	s.agentIDByHost[agent.Hostname] = agent.ID
	return nil
}

func (s *Store) TouchAgent(agentID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	agent, ok := s.agentsByID[agentID]
	if !ok {
		return
	}
	agent.LastSeenAt = time.Now().UTC()
	s.agentsByID[agentID] = agent
}

func (s *Store) AgentExists(agentID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	_, ok := s.agentsByID[agentID]
	return ok
}

func (s *Store) SaveStatus(report shared.StatusReport) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastStatusByID[report.AgentID] = report
}
