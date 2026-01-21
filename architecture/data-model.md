# Data Model

This document defines the database schema and data structures for the NetControl Control Plane.

## Overview

The data model is designed for multi-tenant isolation, scalability, and auditability. All tables include organization-level isolation to ensure complete data separation between tenants.

## Database Technology

- **Primary Database**: PostgreSQL 14+
- **ORM**: GORM (Go Object-Relational Mapping)
- **Migrations**: Database schema versioning and migration support

## Core Tables

### Organizations

Root entity for multi-tenant isolation.

```sql
CREATE TABLE organizations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL UNIQUE,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMP,
    
    -- Billing/Subscription fields (future)
    subscription_tier TEXT DEFAULT 'free',
    max_agents INTEGER DEFAULT 10,
    max_groups INTEGER DEFAULT 5
);
```

### Users

System users (admins, operators) with organization membership.

```sql
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    full_name TEXT,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    last_login_at TIMESTAMP,
    is_active BOOLEAN DEFAULT true
);

CREATE TABLE user_organizations (
    user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    organization_id UUID REFERENCES organizations(id) ON DELETE CASCADE,
    role TEXT NOT NULL DEFAULT 'member', -- 'owner', 'admin', 'member', 'viewer'
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, organization_id)
);
```

### Agent Groups

Logical grouping of agents for policy application.

```sql
CREATE TABLE agent_groups (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    description TEXT,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMP,
    
    UNIQUE(organization_id, name)
);

CREATE INDEX idx_agent_groups_org ON agent_groups(organization_id);
```

### Group Configuration Overrides

Per-group configuration that applies to all agents in the group.

```sql
CREATE TABLE group_configs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    group_id UUID NOT NULL REFERENCES agent_groups(id) ON DELETE CASCADE,
    
    polling_interval INTEGER, -- Seconds
    log_level TEXT, -- 'debug', 'info', 'warn', 'error', 'critical'
    fqdn_default_ttl INTEGER, -- Seconds
    
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    
    UNIQUE(organization_id, group_id)
);

CREATE INDEX idx_group_configs_org ON group_configs(organization_id);
CREATE INDEX idx_group_configs_group ON group_configs(group_id);
```

### Agents

Registered edge agents.

```sql
CREATE TABLE agents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    hostname TEXT NOT NULL,
    os_distribution TEXT,
    os_version TEXT,
    kernel_version TEXT,
    nftables_version TEXT,
    last_seen_at TIMESTAMP,
    last_policy_id TEXT,
    status TEXT DEFAULT 'active', -- 'active', 'inactive', 'error', 'offline'
    registered_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    
    UNIQUE(organization_id, hostname)
);

CREATE INDEX idx_agents_org ON agents(organization_id);
CREATE INDEX idx_agents_status ON agents(status);
CREATE INDEX idx_agents_last_seen ON agents(last_seen_at);
```

### Agent Configuration Overrides

Per-agent configuration overrides managed by the Control Plane.

```sql
CREATE TABLE agent_configs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    agent_id UUID NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    
    polling_interval INTEGER, -- Seconds
    log_level TEXT, -- 'debug', 'info', 'warn', 'error', 'critical'
    fqdn_default_ttl INTEGER, -- Seconds
    features JSONB, -- { fqdn_resolution, nat_support, ipv6_support, ... }
    
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    
    UNIQUE(organization_id, agent_id)
);

CREATE INDEX idx_agent_configs_org ON agent_configs(organization_id);
CREATE INDEX idx_agent_configs_agent ON agent_configs(agent_id);
```

### Agent Group Membership

Many-to-many relationship between agents and groups.

```sql
CREATE TABLE agent_membership (
    agent_id UUID NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    group_id UUID NOT NULL REFERENCES agent_groups(id) ON DELETE CASCADE,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    PRIMARY KEY (agent_id, group_id)
);

CREATE INDEX idx_membership_agent ON agent_membership(agent_id);
CREATE INDEX idx_membership_group ON agent_membership(group_id);
```

### Network Objects

IP address, range, and network definitions.

```sql
CREATE TABLE network_objects (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    type TEXT NOT NULL, -- 'host', 'network', 'range'
    values TEXT[] NOT NULL, -- Array of IPs, CIDRs, or ranges
    description TEXT,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMP,
    
    UNIQUE(organization_id, name)
);

CREATE INDEX idx_network_objects_org ON network_objects(organization_id);
```

### Service Objects

Service port and protocol definitions.

```sql
CREATE TABLE service_objects (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    protocol TEXT NOT NULL, -- 'tcp', 'udp', 'icmp', 'all'
    ports TEXT[] NOT NULL, -- Array of port numbers or ranges
    description TEXT,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMP,
    
    UNIQUE(organization_id, name)
);

CREATE INDEX idx_service_objects_org ON service_objects(organization_id);
```

### FQDN Objects

FQDN definitions for dynamic DNS resolution.

```sql
CREATE TABLE fqdn_objects (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    domains TEXT[] NOT NULL, -- Array of FQDNs to resolve
    resolve_ipv4 BOOLEAN DEFAULT true,
    resolve_ipv6 BOOLEAN DEFAULT false,
    ttl_seconds INTEGER DEFAULT 300,
    description TEXT,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMP,
    
    UNIQUE(organization_id, name)
);

CREATE INDEX idx_fqdn_objects_org ON fqdn_objects(organization_id);
```

### Firewall Rules

Firewall rules attached to agent groups.

```sql
CREATE TABLE firewall_rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    group_id UUID NOT NULL REFERENCES agent_groups(id) ON DELETE CASCADE,
    priority INTEGER NOT NULL,
    table_name TEXT NOT NULL DEFAULT 'inet', -- 'inet', 'ip', 'ip6'
    chain TEXT NOT NULL DEFAULT 'input', -- 'input', 'forward', 'output', or custom
    description TEXT,
    
    -- Source matching
    source_type TEXT NOT NULL, -- 'object', 'any', 'network'
    source_value TEXT, -- Object ID or network string
    
    -- Destination matching
    destination_type TEXT NOT NULL, -- 'object', 'any', 'network'
    destination_value TEXT, -- Object ID or network string
    
    -- Service matching
    service_type TEXT NOT NULL, -- 'object', 'any'
    service_value TEXT, -- Object ID
    
    -- Interface matching
    interface_in TEXT,
    interface_out TEXT,
    
    -- Action
    action TEXT NOT NULL, -- 'accept', 'drop', 'reject', 'log'
    log_prefix TEXT,
    
    -- NAT (optional)
    nat_type TEXT, -- 'snat', 'dnat'
    nat_to TEXT,
    
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMP,
    
    UNIQUE(organization_id, group_id, priority)
);

CREATE INDEX idx_firewall_rules_org ON firewall_rules(organization_id);
CREATE INDEX idx_firewall_rules_group ON firewall_rules(group_id);
CREATE INDEX idx_firewall_rules_priority ON firewall_rules(group_id, priority);
```

### Policies

Policy versions and snapshots (for audit and rollback).

```sql
CREATE TABLE policies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    policy_id TEXT NOT NULL, -- Semantic version or UUID
    agent_id UUID REFERENCES agents(id) ON DELETE SET NULL,
    group_id UUID REFERENCES agent_groups(id) ON DELETE SET NULL,
    version TEXT NOT NULL, -- Schema version
    policy_data JSONB NOT NULL, -- Full policy JSON snapshot
    checksum TEXT NOT NULL, -- SHA256 of policy_data
    confirmation_required BOOLEAN DEFAULT false,
    confirmation_timeout_seconds INTEGER,
    confirmation_status TEXT, -- 'awaiting', 'confirmed', 'rolled_back', 'none'
    confirmed_at TIMESTAMP,
    confirmed_by UUID REFERENCES users(id),
    rolled_back_at TIMESTAMP,
    rolled_back_by UUID REFERENCES users(id),
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    created_by UUID REFERENCES users(id),
    
    UNIQUE(organization_id, policy_id)
);

CREATE INDEX idx_policies_org ON policies(organization_id);
CREATE INDEX idx_policies_agent ON policies(agent_id);
CREATE INDEX idx_policies_group ON policies(group_id);
CREATE INDEX idx_policies_created ON policies(created_at);
CREATE INDEX idx_policies_confirmation ON policies(confirmation_status, confirmation_required);
```

### Policy Diffs

Change tracking and diff visualization for policies.

```sql
CREATE TABLE policy_diffs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    policy_id TEXT NOT NULL,
    previous_policy_id TEXT,
    group_id UUID NOT NULL REFERENCES agent_groups(id) ON DELETE CASCADE,
    diff_data JSONB NOT NULL, -- Full diff structure
    summary JSONB NOT NULL, -- Summary statistics
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    created_by UUID REFERENCES users(id),
    confirmed BOOLEAN DEFAULT false,
    confirmed_at TIMESTAMP,
    confirmed_by UUID REFERENCES users(id),
    rolled_back BOOLEAN DEFAULT false,
    rolled_back_at TIMESTAMP,
    rolled_back_by UUID REFERENCES users(id),
    
    INDEX idx_policy_diffs_org ON policy_diffs(organization_id),
    INDEX idx_policy_diffs_group ON policy_diffs(group_id),
    INDEX idx_policy_diffs_policy ON policy_diffs(policy_id),
    INDEX idx_policy_diffs_created ON policy_diffs(created_at)
);
```

### Agent Status Reports

Status reports from agents (for monitoring and audit).

```sql
CREATE TABLE agent_status_reports (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    agent_id UUID NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    policy_id TEXT NOT NULL,
    status TEXT NOT NULL, -- 'success', 'failure', 'partial'
    applied_at TIMESTAMP,
    checksum TEXT,
    nftables_version TEXT,
    kernel_version TEXT,
    errors JSONB, -- Array of error objects
    metrics JSONB, -- Performance metrics
    fqdn_updates JSONB, -- FQDN resolution changes
    reported_at TIMESTAMP NOT NULL DEFAULT NOW(),
    
    INDEX idx_status_reports_org ON agent_status_reports(organization_id),
    INDEX idx_status_reports_agent ON agent_status_reports(agent_id),
    INDEX idx_status_reports_policy ON agent_status_reports(policy_id),
    INDEX idx_status_reports_reported ON agent_status_reports(reported_at)
);
```

### Activation Tokens

One-time tokens for agent registration.

```sql
CREATE TABLE activation_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    token TEXT NOT NULL UNIQUE, -- Hashed token
    token_plain TEXT NOT NULL, -- Plain token (only shown once)
    max_uses INTEGER DEFAULT 1,
    uses_count INTEGER DEFAULT 0,
    expires_at TIMESTAMP NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    created_by UUID REFERENCES users(id),
    
    INDEX idx_activation_tokens_org ON activation_tokens(organization_id);
    INDEX idx_activation_tokens_expires ON activation_tokens(expires_at);
);
```

### Audit Log

System-wide audit trail for compliance.

```sql
CREATE TABLE audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID REFERENCES organizations(id) ON DELETE SET NULL,
    user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    agent_id UUID REFERENCES agents(id) ON DELETE SET NULL,
    event_type TEXT NOT NULL, -- 'rule_created', 'object_updated', 'agent_registered', etc.
    resource_type TEXT NOT NULL, -- 'rule', 'object', 'agent', 'group'
    resource_id UUID,
    action TEXT NOT NULL, -- 'create', 'update', 'delete'
    changes JSONB, -- Before/after state
    ip_address INET,
    user_agent TEXT,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    
    INDEX idx_audit_logs_org ON audit_logs(organization_id);
    INDEX idx_audit_logs_user ON audit_logs(user_id);
    INDEX idx_audit_logs_event ON audit_logs(event_type);
    INDEX idx_audit_logs_created ON audit_logs(created_at);
);
```

## Data Relationships

```
Organization
  ├── Users (via user_organizations)
  ├── Agent Groups
  │     └── Firewall Rules
  ├── Agents
  │     └── Agent Status Reports
  ├── Network Objects
  ├── Service Objects
  ├── FQDN Objects
  ├── Policies
  ├── Activation Tokens
  └── Audit Logs

Agent Group
  ├── Agents (via agent_membership)
  └── Firewall Rules

Agent
  ├── Agent Groups (via agent_membership)
  └── Status Reports
```

## Multi-Tenant Isolation

All queries must include organization_id filtering:

```sql
-- Correct: Filtered by organization
SELECT * FROM agents WHERE organization_id = $1;

-- Incorrect: Missing organization filter
SELECT * FROM agents; -- NEVER do this
```

## Soft Deletes

Most tables use soft deletes (`deleted_at` timestamp) to:
- Preserve audit trail
- Enable recovery
- Maintain referential integrity

Queries should filter deleted records:
```sql
SELECT * FROM agents 
WHERE organization_id = $1 
  AND deleted_at IS NULL;
```

## Indexing Strategy

Indexes are created for:
- Foreign keys (organization_id, group_id, agent_id)
- Frequently queried fields (status, last_seen_at)
- Composite indexes for common query patterns
- Time-based queries (created_at, reported_at)

## Data Retention

- **Status Reports**: 90 days (configurable)
- **Policies**: 1 year (for rollback capability)
- **Audit Logs**: 7 years (compliance requirement)
- **Soft-deleted records**: 30 days before hard delete

## Migration Strategy

Schema changes are managed through migration files:
- Versioned sequentially (001_initial.sql, 002_add_fqdn.sql, etc.)
- Reversible (up/down migrations)
- Tested in staging before production
