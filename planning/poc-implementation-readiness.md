# NetControl POC - Implementation Readiness

This document captures what we finalize **before writing code** for the first POC.

## 1) POC scope (frozen)

### In scope
- Control Plane health endpoint
- Agent registration with activation token
- Policy pull (polling)
- Basic policy validation on agent
- Basic nftables apply flow (safe mode)
- Status report back to Control Plane

### Out of scope
- UI
- Advanced multi-tenant/RBAC features
- Advanced NAT/FQDN features
- Policy confirmation workflow
- HA and production hardening

## 2) Implementation order (first coding sequence)

1. Bootstrap Control Plane + `GET /v1/health`
2. Implement `POST /v1/auth/register`
3. Implement `GET /v1/config/pull`
4. Implement agent poll loop + payload validation
5. Implement safe apply path (generate + `nft -c` check + backup)
6. Implement `POST /v1/status/report`
7. Add local E2E script: register -> pull -> apply -> report
8. Write short runbook

## 3) Pre-coding checklist

- [ ] Finalize minimal API payload fields for POC (strict subset only)
- [ ] Decide token strategy for POC (simple JWT secret, short TTL)
- [ ] Define local persistence for POC (file/SQLite/Postgres)
- [ ] Freeze minimal project layout (`cmd/`, `internal/`, `pkg/`)
- [ ] Define POC demo scenario and expected outputs
- [ ] Define pass/fail criteria for E2E test

## 4) Infrastructure options for testing (macOS)

## Option A - Local Linux VMs on macOS (recommended first)
- Use UTM/Parallels/VMware with Ubuntu VMs
- Run Agent in Linux VM (required for nftables realism)
- Run Control Plane either on macOS host or separate Linux VM

**Pros**
- Fast start, low cost, easy iteration
- Good enough for first functional POC

**Cons**
- Less reproducible than Terraform-managed infra
- Manual setup if not scripted

## Option B - Local Proxmox-based lab (VPC style)
- Proxmox host(s), isolated networks, optional pfSense/router VMs

**Pros**
- Realistic network segmentation
- Good for firewall/path testing and multi-agent behavior

**Cons**
- Higher setup and operations overhead
- Overkill for first POC

## Option C - Infomaniak OpenStack + Terraform
- Build reusable environment with Terraform modules
- Deploy Control Plane VM + Agent VM(s) + network/security groups

**Pros**
- Reproducible and sharable environments
- Good path to team testing and CI-style labs

**Cons**
- Slower to start and higher complexity
- Cloud cost and platform-specific Terraform work

## Option D - Hybrid
- Start local (Option A), then codify stable setup in Terraform (Option C)

**Pros**
- Fast start + later reproducibility
- Best balance for early-stage engineering

## 5) Quick comparison

| Option | Speed to start | Realism | Reproducibility | Cost | Best stage |
|---|---|---|---|---|---|
| A. Local VMs on macOS | High | Medium | Medium | Low | First POC |
| B. Proxmox lab | Low-Med | High | Medium | Med | Network-heavy validation |
| C. OpenStack + Terraform | Medium | High | High | Med | Team/staging setup |
| D. Hybrid | High (initial) | High (later) | High (later) | Med | Recommended path |

## 6) Recommendation

For your current goal (first POC, pre-coding):

1. **Start with Option A now**:  
   - 1 Control Plane instance (host or VM)  
   - 1 Linux Agent VM (Ubuntu, nftables available)  
2. **Move to Option C after first successful E2E**:  
   - Terraform on Infomaniak OpenStack for repeatable team environments  
3. Use **Proxmox/VPC lab later** if you need advanced network-path or multi-segment firewall validation.

## 7) Minimal test topology for the first POC

- **control-plane**: 2 vCPU, 2-4 GB RAM, Linux
- **agent-1**: 1 vCPU, 1-2 GB RAM, Linux + nftables + root/CAP_NET_ADMIN
- **Connectivity**:
  - Agent outbound HTTPS to Control Plane
  - DNS outbound for FQDN tests (later)

## 8) Ready-to-code gate

Start coding only when:
- [ ] You approve this sequence and infra choice
- [ ] We lock the minimal API payload subset
- [ ] We confirm the initial local topology (Option A or D)
