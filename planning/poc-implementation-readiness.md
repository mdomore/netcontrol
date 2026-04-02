# NetControl POC - Status and Near-Term Plan

This document is the current POC status snapshot (updated after implementation work), plus the short-term features planned next.

## 1) Current POC status

### Implemented and working
- [x] Control Plane endpoints:
  - `GET /health`, `GET /v1/health`
  - `POST /v1/auth/register`
  - `POST /v1/auth/refresh`
  - `GET /v1/config/pull`
  - `POST /v1/config/validate`
  - `POST /v1/config/dry-run`
  - `POST /v1/status/report`
- [x] Management CRUD endpoints (POC):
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
- [x] SQLite persistence in Control Plane:
  - activation tokens
  - agent registration state
  - status reports
  - network/service/rule objects
- [x] Policy generation:
  - inline safety rules from env vars (SSH/API LAN allow + egress HTTPS)
  - merged with DB CRUD rules and objects
  - rule targeting by scope (`all`, `group`, `agent`)
  - agent group memberships included in policy output
- [x] Agent behavior:
  - persistent local state file
  - polling loop with `last_policy_id`
  - token refresh on `401`
  - safe modes: `mock`, `check`, `apply`
  - `force-apply` for unchanged policy cleanup
  - duplicate rule issue fixed by table reset before apply
- [x] Safety:
  - agent-side lockout-prevention validation before apply
  - pre-flight policy validation endpoint (`/v1/config/validate`)
- [x] Basic operational support:
  - agent systemd template (`deploy/systemd/`)
  - improved apply lifecycle logs
  - POC operations runbook (`planning/poc-operations-runbook.md`)
- [x] UI management interface:
  - token login/session flow for management API usage
  - read-only views for objects, rules, groups/agents, generated policy, diagnostics
  - CRUD flows for network objects, service objects, rules, and groups
  - agent-to-group assignment flow
  - explicit lockout/conflict error surfacing
  - basic client-side audit/events timeline

### Current recommended topology
- Control Plane on dedicated Linux VM
- Agents on separate Linux VM(s)
- Shared LAN for initial POC testing
- Control Plane DB path persisted (e.g. `/var/lib/netcontrol/controlplane.db`)

## 2) In scope for current POC

- API-driven policy management, now with a basic UI layer
- Linux-only agent with nftables
- Single-org default flow (org id from env)
- Safety-first defaults to avoid lockout in common LAN setups

## 3) Known limitations (not done yet)

- Management CRUD API now supports token roles (write vs read-only), with basic write audit logs
- UI now supports token login, read views, CRUD, conflict surfacing, and client-side event timeline, but remains a basic single-page interface
- CRUD now supports GET/POST/PUT/DELETE for network objects, service objects, rules, and groups
- Grouping and rule targeting exist, but there is no full staged policy profile workflow yet
- No full policy promotion workflow (dev/staging/prod)
- No comprehensive automated integration test suite
- No control-plane systemd/deployment hardening package yet

## 4) Short-term roadmap (next implementation iterations)

## Priority 1 - Secure and harden management API
- [x] Add auth for `/api/organizations/...` endpoints
- [x] Add role checks for write operations
- [x] Add request audit logging for management changes

## Priority 2 - Complete CRUD lifecycle
- [x] Add PUT/DELETE for network objects
- [x] Add PUT/DELETE for service objects
- [x] Add PUT/DELETE for rules
- [x] Add reference safety checks before deletion

## Priority 3 - Improve policy safety and operability
- [x] Add control-plane-side lockout validation in CRUD write path
- [x] Add explicit policy generation diagnostics endpoint
- [x] Add optional dry-run apply endpoint/reporting

## Priority 4 - UI foundation (before long-term features)
- [x] Select frontend stack and project structure (simple web UI first)
- [x] Add login/auth flow for management API token usage in UI
- [x] Build read-only views (objects, rules, generated policy, diagnostics)
- [x] Build CRUD flows for network/service objects and rules
- [x] Surface lockout/validation conflicts clearly in UI (`LOCKOUT_RISK_DETECTED`, reference conflicts)
- [x] Add basic audit/events view for management changes

## Priority 5 - Operations quality
- [ ] Add control-plane systemd service template
- [ ] Add smoke/integration test script for multi-agent scenarios
- [ ] Add backup/restore procedure doc for SQLite DB

## Mid-term features (after POC stabilization)
- [ ] Publish an Ansible collection (`netcontrol.core`) with idempotent modules for:
  - network objects, service objects, rules
  - groups and agent memberships
  - pre-flight validate and dry-run operations

## 5) Infrastructure guidance for near-term work

- Keep local VM workflow for rapid iteration.
- Use Ansible/Terraform later for repeatable deployment.
- Track long-run items in:
  - [`planning/long-term-roadmap.md`](./long-term-roadmap.md)
