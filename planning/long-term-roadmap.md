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

## Suggested delivery order

1. Git config versioning foundation (audit + rollback)
2. Ansible roles/playbooks for day-2 operations
3. Terraform modules for repeatable environment provisioning
4. Optional GitOps flow (PR-driven policy promotion)

## Out of scope for current POC

- Any mandatory GitOps gate for policy apply
- Full CI/CD policy promotion pipelines
- Multi-environment policy promotion logic
