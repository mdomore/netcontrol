# NetControl

A distributed firewall management system for Linux infrastructure, providing centralized control of nftables policies with a Fortigate/ASA-like object-based abstraction.

## Overview

NetControl enables network engineers to manage firewall rules across large Linux server fleets using a centralized Control Plane and lightweight Edge Agents. Policies are defined using network and service objects, then automatically applied to individual agents or agent groups. Objects can represent IP addresses, IP ranges, service ports, or port ranges. Agents can also use nftables sets to support FQDN-based filtering.

NetControl is designed as a fully multi-tenant system: all objects, rules, agents, groups, and policies are strictly isolated per organization. Each tenant has its own logical namespace and data scope, ensuring that configurations and security policies cannot be shared or accessed across organizations.

For FQDN-based rules, agents periodically resolve the configured domain names and automatically update the underlying nftables sets when DNS entries change. These updates require no user action; each change is logged locally and reported back to the Control Plane for visibility and audit purposes.

NetControl includes comprehensive safety mechanisms: automatic configuration backups before policy changes, lockout prevention to ensure agents never lose connectivity to the Control Plane, and an optional confirmation-based rollback system that automatically reverts changes if not confirmed within a configurable timeout. Administrators can review policy changes through visual diffs before deployment, with full change history tracking for audit and compliance.

### Key Features

- **Object-Based Management**: Define IP groups and services once, reuse across rules
- **Group-Based Policies**: Apply policies to agent groups (e.g., "web-servers", "db-cluster")
- **Multi-Tenant**: Complete isolation between organizations
- **Dynamic FQDN Handling**: Agents periodically re-resolve FQDNs and update nftables sets automatically, with full logging and reporting
- **Pull-Based Architecture**: Agents initiate all communication (zero inbound ports)
- **Safety First**: Lockout prevention, automatic backups, and optional confirmation-based rollback
- **Change Visibility**: Visual diff of policy changes before deployment, with full change history
- **nftables Support**: Native support for modern Linux firewall

## Architecture

The system consists of two main components:

- **Control Plane**: SaaS backend (Go) managing policies, objects, and multi-tenant isolation
- **Edge Agent**: Lightweight binary (Go) installed on client infrastructure, pulls and applies configurations

See the [Architecture Documentation](./architecture/README.md) for detailed specifications.

## Documentation

All architectural specifications are located in the [`architecture/`](./architecture/) directory:

### Core Specifications
- **[JSON Payload Contract](./architecture/json-payload-contract.md)** - Configuration data structure
- **[REST API Specification](./architecture/rest-api-specification.md)** - Complete API endpoints
- **[Agent State Machine](./architecture/agent-state-machine.md)** - Agent behavior and lifecycle
- **[Handshake & Security](./architecture/handshake-security.md)** - Authentication and security protocol

### Features
- **[FQDN Resolution](./architecture/fqdn-resolution.md)** - Dynamic DNS resolution and nftables set updates
- **[Policy Confirmation and Rollback](./architecture/policy-confirmation-rollback.md)** - Optional confirmation mechanism with automatic rollback
- **[Policy Diff and Change Tracking](./architecture/policy-diff-tracking.md)** - Change visualization and diff generation

### Operations
- **[Error Handling](./architecture/error-handling.md)** - Error codes, recovery procedures, and troubleshooting
- **[Configuration Reference](./architecture/configuration-reference.md)** - Technical reference for all configuration options
- **[Agent Configuration Management](./architecture/agent-configuration-management.md)** - How admins create and manage agent configuration files
- **[Deployment Guide](./architecture/deployment.md)** - Deployment instructions for Control Plane and Agents
- **[Data Model](./architecture/data-model.md)** - Database schema and data structures

### Planning
- **[MVP Scope](./architecture/mvp-scope.md)** - Minimum Viable Product definition and development phases
- **[Future Features and Ideas](./architecture/future-features.md)** - Roadmap, potential enhancements, and ideas for future development

See the [Architecture Documentation Index](./architecture/README.md) for a complete overview.

Additional implementation planning notes are in [`planning/`](./planning/README.md), including:
- [POC Operations Runbook](./planning/poc-operations-runbook.md) for registration/reconnect troubleshooting and remote UI startup.

## Project Status

🚧 **POC in Progress** - Architecture is documented and an initial implementation scaffold now exists for:
- Control Plane: health, registration, policy pull, status report endpoints
- Agent: register -> poll loop -> validate -> safe apply modes (`mock`, `check`, `apply`) -> report

## POC Quick Start (local)

Prerequisites:
- Go 1.22+
- Linux VM recommended for realistic nftables testing

Run a local end-to-end smoke test:

```bash
./scripts/poc-e2e.sh
```

Useful environment variables:
- `NETCONTROL_ACTIVATION_TOKEN` (default: `act_demo_token`)
- `NETCONTROL_ACTIVATION_TOKEN_GROUPS` optional CSV token->group bootstrap mapping (`token=group,token2=group2`)
- `NETCONTROL_CONTROL_PLANE_URL` (default: `http://127.0.0.1:8080`)
- `NETCONTROL_NFT_MODE` (`mock`, `check`, or `apply`; default: `mock`)
- `NETCONTROL_RUN_ONCE` (`true` for one cycle, `false` for daemon mode)
- `NETCONTROL_FORCE_APPLY` (`true` forces one apply cycle even if policy is unchanged)
- `NETCONTROL_LOCKOUT_CHECK` (`true` by default, validates SSH/API management access before apply)
- `NETCONTROL_MANAGEMENT_CIDRS` (default private ranges, used by lockout check)
- `NETCONTROL_SSH_PORT` (default `22`, used by lockout check)
- `NETCONTROL_LOCKOUT_REQUIRE_API` (`false` by default, require API port allow when enabled)
- `NETCONTROL_CONTROL_PLANE_API_PORT` (default `8080`, used by lockout check when API check enabled)
- `NETCONTROL_STATE_FILE` (default: `~/.netcontrol/agent-state.json`)
- `NETCONTROL_DB_PATH` for Control Plane SQLite DB (default: `./netcontrol.db`)
- `NETCONTROL_MANAGEMENT_API_TOKENS` CSV token list for management API write access (default: `netcontrol-dev-token`)
- `NETCONTROL_MANAGEMENT_API_READONLY_TOKENS` CSV token list for management API read-only access (default: empty)

Notes:
- Activation tokens are single-use by design.
- Agent credentials are now persisted to `NETCONTROL_STATE_FILE`, so restarts should reuse saved tokens instead of re-registering.
- Control Plane state is now persisted in SQLite (`NETCONTROL_DB_PATH`), so registered agents survive Control Plane restarts.
- `NFT_MODE` is supported as a legacy alias, but `NETCONTROL_NFT_MODE` takes precedence.
- Control Plane policy now includes SSH and API (TCP/8080) allow rules for LAN CIDRs (configurable with env vars below).
- If you need to force a re-apply/cleanup on an unchanged policy, run agent with `NETCONTROL_FORCE_APPLY=true` (or `-force-apply=true`) and `-once=true`.

### SSH safety / LAN allow rules

For POC, rules are generated in code at:
- `internal/controlplane/server.go` (`buildPolicy`)

Control Plane env vars:
- `NETCONTROL_SSH_ALLOW_CIDRS` (default: `10.0.0.0/8,172.16.0.0/12,192.168.0.0/16`)
- `NETCONTROL_SSH_PORT` (default: `22`)
- `NETCONTROL_API_ALLOW_CIDRS` (default: `10.0.0.0/8,172.16.0.0/12,192.168.0.0/16`)
- `NETCONTROL_CONTROL_PLANE_API_PORT` (default: `8080`)

Example (your LAN only):

```bash
NETCONTROL_SSH_ALLOW_CIDRS=192.168.1.0/24 NETCONTROL_SSH_PORT=22 NETCONTROL_API_ALLOW_CIDRS=192.168.1.0/24 NETCONTROL_CONTROL_PLANE_API_PORT=8080 go run ./cmd/controlplane
```

## Management API (POC CRUD)

POC CRUD endpoints (token auth required):
- `GET/POST /api/organizations/{org_id}/objects/network`
- `PUT/DELETE /api/organizations/{org_id}/objects/network/{object_id}`
- `GET/POST /api/organizations/{org_id}/objects/service`
- `PUT/DELETE /api/organizations/{org_id}/objects/service/{object_id}`
- `GET/POST /api/organizations/{org_id}/rules`
- `PUT/DELETE /api/organizations/{org_id}/rules/{rule_id}`
- `GET/POST /api/organizations/{org_id}/groups`
- `PUT/DELETE /api/organizations/{org_id}/groups/{group_id}`
- `GET /api/organizations/{org_id}/agents`
- `GET/POST /api/organizations/{org_id}/agents/{agent_id}/groups`
- `DELETE /api/organizations/{org_id}/agents/{agent_id}/groups/{group_id}`

With default org id:
- `00000000-0000-0000-0000-000000000001`
- default write token: `netcontrol-dev-token` (change with `NETCONTROL_MANAGEMENT_API_TOKENS`)

Role behavior:
- Tokens in `NETCONTROL_MANAGEMENT_API_TOKENS`: read + write (`GET`, `POST`, `PUT`, `DELETE`)
- Tokens in `NETCONTROL_MANAGEMENT_API_READONLY_TOKENS`: read-only (`GET`), write methods return `403`
- Management write requests are audit-logged by Control Plane (method/path/org/resource/role/status/client IP/latency)

Examples:

```bash
MGMT_WRITE_TOKEN="netcontrol-dev-token"
MGMT_READ_TOKEN="optional-read-token"

# Create a network object
curl -s -X POST "http://127.0.0.1:8080/api/organizations/00000000-0000-0000-0000-000000000001/objects/network" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${MGMT_WRITE_TOKEN}" \
  -d '{"name":"lan_net","type":"network","values":["192.168.1.0/24"],"description":"local lan"}'

# Create a service object
curl -s -X POST "http://127.0.0.1:8080/api/organizations/00000000-0000-0000-0000-000000000001/objects/service" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${MGMT_WRITE_TOKEN}" \
  -d '{"name":"ssh","protocol":"tcp","ports":["22"]}'

# Create a firewall rule
curl -s -X POST "http://127.0.0.1:8080/api/organizations/00000000-0000-0000-0000-000000000001/rules" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${MGMT_WRITE_TOKEN}" \
  -d '{"priority":200,"table":"inet","chain":"input","source":{"type":"network","value":"192.168.1.0/24"},"destination":{"type":"any","value":""},"service":{"type":"object","value":"svc_ssh"},"action":"accept","description":"allow ssh from lan"}'

# Create an agent group
curl -s -X POST "http://127.0.0.1:8080/api/organizations/00000000-0000-0000-0000-000000000001/groups" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${MGMT_WRITE_TOKEN}" \
  -d '{"name":"elb","description":"load balancer agents"}'

# Assign agent to group
curl -s -X POST "http://127.0.0.1:8080/api/organizations/00000000-0000-0000-0000-000000000001/agents/<agent_id>/groups" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${MGMT_WRITE_TOKEN}" \
  -d '{"group_id":"<group_id>"}'

# Create a group-targeted rule
curl -s -X POST "http://127.0.0.1:8080/api/organizations/00000000-0000-0000-0000-000000000001/rules" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${MGMT_WRITE_TOKEN}" \
  -d '{"priority":220,"table":"inet","chain":"input","target_scope":"group","target_ref":"<group_id>","source":{"type":"network","value":"192.168.1.0/24"},"destination":{"type":"any","value":""},"service":{"type":"object","value":"svc_ssh"},"action":"accept","description":"allow ssh from lan for elb group"}'

# Update existing rule by id
curl -s -X PUT "http://127.0.0.1:8080/api/organizations/00000000-0000-0000-0000-000000000001/rules/<rule_id>" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${MGMT_WRITE_TOKEN}" \
  -d '{"priority":210,"table":"inet","chain":"input","source":{"type":"network","value":"192.168.1.0/24"},"destination":{"type":"any","value":""},"service":{"type":"object","value":"svc_ssh"},"action":"accept","description":"allow ssh from lan (updated)"}'

# Delete existing rule by id
curl -s -X DELETE "http://127.0.0.1:8080/api/organizations/00000000-0000-0000-0000-000000000001/rules/<rule_id>" \
  -H "Authorization: Bearer ${MGMT_WRITE_TOKEN}" -i

# List rules with a read-only token
curl -s "http://127.0.0.1:8080/api/organizations/00000000-0000-0000-0000-000000000001/rules" \
  -H "Authorization: Bearer ${MGMT_READ_TOKEN}"
```

Notes:
- Rules from this CRUD API are now included in `/v1/config/pull` policy generation.
- Rule targeting is supported with `target_scope` (`all`, `group`, `agent`) and `target_ref`.
- Priorities `0-199` are reserved for inline safety rules (SSH/API LAN allow and control-plane egress).
- Custom rules should use priority `>= 200`.
- Deleting a network/service object returns `409 CONFLICT` when it is still referenced by one or more rules.
- Deleting a group returns `409 CONFLICT` when it is still referenced by one or more rules.
- CRUD write requests run a control-plane lockout preflight check and return `409 LOCKOUT_RISK_DETECTED` if management access safety would be violated.

## Policy Validation API (pre-flight)

Endpoint:
- `POST /v1/config/validate`

Behavior:
- Accepts a full policy JSON payload
- Returns structured `valid/errors/warnings` result
- Includes lockout-risk checks for configured SSH/API management CIDRs and ports

Example:

```bash
curl -s -X POST "http://127.0.0.1:8080/v1/config/validate" \
  -H "Content-Type: application/json" \
  -d @policy.json | python3 -m json.tool
```

## Policy Generation Diagnostics API

Endpoint:
- `GET /v1/config/diagnostics`

Behavior:
- management token required (`Authorization: Bearer ...` or `X-API-Key`)
- read-only troubleshooting view of policy generation stages:
  - DB inputs (objects/rules)
  - inline safety objects/rules
  - merge output and skipped duplicate service object IDs
  - targeting output (agent groups, matched/skipped scoped rule IDs)
  - final generated policy and validation result

Example:

```bash
curl -s "http://127.0.0.1:8080/v1/config/diagnostics?agent_id=diag-agent" \
  -H "Authorization: Bearer ${MGMT_READ_TOKEN}" | python3 -m json.tool
```

## Policy Dry-Run Apply API

Endpoint:
- `POST /v1/config/dry-run`

Behavior:
- management token required (`Authorization: Bearer ...` or `X-API-Key`)
- simulates policy apply without changing firewall state
- returns:
  - `would_apply` result
  - validation details
  - status-style dry-run report
  - policy checksum
  - optional full policy payload when `include_policy=true`

Example:

```bash
curl -s -X POST "http://127.0.0.1:8080/v1/config/dry-run" \
  -H "Authorization: Bearer ${MGMT_READ_TOKEN}" \
  -H "Content-Type: application/json" \
  -d '{"agent_id":"dry-run-test","include_policy":true}' | python3 -m json.tool
```

## UI Management Interface (Priority 4)

UI is available in `ui/` using React + TypeScript + Vite, with:

- token login/session flow
- read-only views for objects, rules, groups/agents, generated policy, and diagnostics
- CRUD flows for network/service objects, rules, and groups
- agent-to-group assignment workflow
- lockout/conflict error surfacing (`LOCKOUT_RISK_DETECTED`, reference conflicts)
- basic audit/events timeline

Quick start:

```bash
cd ui
npm install
npm run dev
```

Build check:

```bash
cd ui
npm run build
```

## Agent systemd service (optional)

Templates are provided in `deploy/systemd/`:
- `netcontrol-agent.service`
- `agent.env.example`

Minimal install steps on VM:

```bash
sudo cp deploy/systemd/netcontrol-agent.service /etc/systemd/system/
sudo mkdir -p /etc/netcontrol
sudo cp deploy/systemd/agent.env.example /etc/netcontrol/agent.env
sudo systemctl daemon-reload
sudo systemctl enable --now netcontrol-agent
sudo systemctl status netcontrol-agent
```

## License

TBD
