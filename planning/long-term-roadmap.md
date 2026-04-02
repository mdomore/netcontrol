# NetControl Long-Term Roadmap (Post-POC)

This document tracks strategic items that are explicitly **out of POC scope** but important for future production readiness.

## Priority A - Git-based configuration versioning

Goal: make policy/configuration changes fully versioned, auditable, and recoverable with Git.

- [ ] Add Git-backed storage mode for effective policy snapshots
- [ ] Create commit per policy/config change with metadata (who/when/why)
- [ ] Support diff between deployed config and candidate config
- [ ] Support rollback to a previous commit/tag
- [ ] Enforce branch-based change flow (e.g. dev -> staging -> prod)
- [ ] Add optional signed commits/tags for compliance-sensitive environments

### Notes
- Keep SQLite/Postgres as runtime state for API performance.
- Use Git as source-of-truth history and promotion workflow.

## Priority B - Ansible automation

Goal: simplify deployment/operations for infra teams using Ansible.

- [ ] Create `controlplane` Ansible role (install, config, systemd, health checks)
- [ ] Create `agent` Ansible role (install, config, state path, systemd)
- [ ] Add token bootstrap workflow (secure variable handling)
- [ ] Add playbooks for upgrade/rollback and service restart
- [ ] Add idempotent validation tasks (ports, nftables, permissions, service status)

### Notes
- Keep templates environment-driven to align with current runtime model.
- Avoid storing activation tokens in plaintext inventories.

## Priority C - Terraform integration

Goal: make infrastructure reproducible and environment promotion easier.

- [ ] Provide Terraform modules for Control Plane VM/network/storage
- [ ] Provide Terraform module pattern for Agent VM groups
- [ ] Add optional modules for managed DB, security groups, and DNS
- [ ] Define outputs for Ansible handoff (inventory, IPs, env values)
- [ ] Evaluate dedicated Terraform provider for NetControl policy objects/rules

### Notes
- Initial target: infrastructure provisioning only.
- NetControl resource-provider can come later after API stabilizes.

## Priority D - LLM interface via MCP

Goal: enable safe interaction with Control Plane through an LLM assistant.

- [ ] Expose read-only MCP resources first (agents, objects, rules, policy status)
- [ ] Add "propose-only" mutation flow (LLM suggests changes, no direct apply)
- [ ] Integrate pre-flight validation (`/v1/config/validate`) before any apply
- [ ] Add explicit human approval gate for LLM-originated changes
- [ ] Use scoped credentials/service accounts for MCP actions
- [ ] Add full audit trail for LLM actions (who, prompt/session id, diff, outcome)
- [ ] Add guardrails for high-risk changes (SSH/API lockout protections cannot be bypassed)
- [ ] Add rate limits and policy boundaries for automated LLM workflows

### Notes
- Start with read visibility and assisted operations only.
- Move to controlled write operations only after approval/audit controls are proven.

## Priority E - Simple configuration auditability for users

Goal: provide non-expert-friendly auditing workflows for configuration history and compliance checks.

- [ ] Add audit timeline view (who changed what, when, and why)
- [ ] Add per-change and per-policy human-readable diff view
- [ ] Add filtering by agent/group/object/rule/action/user/date
- [ ] Add "show current effective policy" vs "last known applied policy" views
- [ ] Add one-click exports (JSON, Markdown, PDF) for audits
- [ ] Add signed change attestations (optional) for high-trust environments
- [ ] Add compliance-style reports (e.g., monthly change summary, rollback events, lockout-prevention events)
- [ ] Add immutable audit event retention policy controls

### Notes
- Keep the first audit UX simple and operator-focused.
- Reuse Git versioning and status-report data as source records.

## Priority F - Concurrent multi-user change management

Goal: safely handle multiple users changing objects/rules/policies at the same time.

- [ ] Add optimistic concurrency control (resource version/ETag on write APIs)
- [ ] Reject stale updates with clear conflict responses
- [ ] Add transaction boundaries for multi-resource policy edits
- [ ] Add policy draft sessions + explicit publish step
- [ ] Add merge/conflict UX for simultaneous edits on same rule/object
- [ ] Add optional short-lived edit locks for high-risk resources
- [ ] Add per-change conflict audit events (who conflicted with whom and when)
- [ ] Add retry-safe idempotency keys for API mutation requests

### Notes
- Prefer optimistic versioning first (scales better than heavy locking).
- Combine with Git versioning and audit trail for full traceability.

## Priority G - Multi-vendor router ACL management

Goal: extend NetControl intent to network-device ACLs (router/switch) across vendors while keeping safety controls.

- [ ] Define a vendor-neutral ACL intent model linked to NetControl objects/services/groups
- [ ] Build adapter framework to compile intent to vendor-specific ACL syntax/order
- [ ] Start with two vendor backends (for example: Cisco IOS-XE and Juniper Junos)
- [ ] Add pre-change validation (shadowing/order conflicts, platform limits, unsupported constructs)
- [ ] Add staged rollout with canary targets and automatic rollback on failure
- [ ] Add drift detection between intended ACL state and device running config
- [ ] Add credential scoping/rotation guidance and per-device audit events
- [ ] Document clear boundaries vs firewall features (L3/L4 ACL focus)

### Notes
- Treat this as long-term and incremental; multi-vendor parity takes time.
- Prefer read/simulate first, then controlled write in production environments.

## Suggested delivery order

1. Git config versioning foundation (audit + rollback)
2. Concurrent multi-user change controls (version checks + conflicts)
3. Ansible roles/playbooks for day-2 operations
4. Terraform modules for repeatable environment provisioning
5. LLM + MCP read-only integration
6. Simple user-facing audit and reporting features
7. Multi-vendor router ACL management foundation
8. Optional GitOps flow (PR-driven policy promotion + approved LLM proposals)

## Out of scope for current POC

- Any mandatory GitOps gate for policy apply
- Full CI/CD policy promotion pipelines
- Multi-environment policy promotion logic
- Direct autonomous LLM writes to production firewall policy
