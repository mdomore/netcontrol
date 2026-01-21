# MVP Scope (Version 1.0)

This document defines the Minimum Viable Product (MVP) scope for NetControl v1.0. It clearly delineates what features are included in the first release and what will be deferred to future versions.

## MVP Goals

The MVP aims to deliver a **functional, safe, and usable** firewall management system that:
1. Allows administrators to manage nftables rules via a centralized Control Plane
2. Automatically applies policies to Linux servers via lightweight agents
3. Provides essential safety mechanisms to prevent lockouts and data loss
4. Demonstrates the core value proposition: object-based firewall management at scale

## What's IN MVP (v1.0)

### Core Functionality

#### Control Plane
- ✅ **Multi-tenant architecture** with organization isolation
- ✅ **REST API** for all operations (API-first, no UI required for MVP)
- ✅ **PostgreSQL database** for data persistence
- ✅ **JWT authentication** for agents and users
- ✅ **Agent registration** with activation tokens
- ✅ **Policy generation** from rules, objects, and groups
- ✅ **Policy versioning** and storage

#### Agent
- ✅ **Agent registration** with Control Plane
- ✅ **Policy polling** (pull-based architecture)
- ✅ **nftables rule generation** from JSON policy
- ✅ **Rule application** to local nftables
- ✅ **Status reporting** back to Control Plane
- ✅ **Token refresh** mechanism
- ✅ **Offline resilience** (continue with last known good policy)

#### Objects and Rules
- ✅ **Network objects** (IP addresses, CIDRs, ranges)
- ✅ **Service objects** (ports, protocols)
- ✅ **Firewall rules** with source/destination/service matching
- ✅ **Agent groups** for policy application
- ✅ **Rule priorities** for ordering
- ✅ **Basic actions** (accept, drop, reject)

#### Safety Features
- ✅ **Lockout prevention** - Verify agent won't lose Control Plane access
- ✅ **Automatic backups** - Backup nftables config before changes
- ✅ **Rollback on failure** - Automatic rollback if rule application fails
- ✅ **Policy validation** - Validate policy before applying

#### FQDN Support (Basic)
- ✅ **FQDN objects** definition in policy
- ✅ **DNS resolution** by agent
- ✅ **nftables set updates** when IPs change
- ✅ **Change reporting** to Control Plane
- ⚠️ **Simplified**: Single DNS resolver, no custom DNS servers, no IPv6 (v1.0)

#### Configuration
- ✅ **Agent configuration file** (YAML)
- ✅ **Control Plane environment variables** configuration
- ✅ **Basic configuration options** (polling interval, log level, etc.)

### API Endpoints (MVP)

#### Agent Endpoints
- `POST /v1/auth/register` - Agent registration
- `GET /v1/config/pull` - Policy pull
- `POST /v1/status/report` - Status reporting
- `POST /v1/auth/refresh` - Token refresh
- `GET /v1/health` - Health check

#### Management API
- `GET /api/organizations/{org_id}/agents` - List agents
- `GET /api/organizations/{org_id}/agents/{agent_id}` - Get agent
- `POST /api/organizations/{org_id}/groups` - Create group
- `GET /api/organizations/{org_id}/groups/{group_id}/rules` - List rules
- `POST /api/organizations/{org_id}/groups/{group_id}/rules` - Create rule
- `GET /api/organizations/{org_id}/objects/network` - List network objects
- `POST /api/organizations/{org_id}/objects/network` - Create network object
- `GET /api/organizations/{org_id}/objects/service` - List service objects
- `POST /api/organizations/{org_id}/objects/service` - Create service object

### Database Schema (MVP)

**Core Tables**:
- `organizations`
- `users` + `user_organizations`
- `agents`
- `agent_groups` + `agent_membership`
- `network_objects`
- `service_objects`
- `fqdn_objects`
- `firewall_rules`
- `policies`
- `agent_status_reports`
- `activation_tokens`
- `audit_logs`

**Configuration Tables** (simplified for MVP):
- `agent_configs` (basic fields only)
- `group_configs` (basic fields only)

## What's OUT of MVP (Deferred to v2.0+)

### User Interface
- ❌ **Web UI** - MVP is API-only, use curl/Postman/scripts
- ❌ **Dashboard** - Deferred to v2.0
- ❌ **Visual rule editor** - Deferred to v2.0
- ❌ **Real-time monitoring** - Deferred to v2.0

### Advanced Features

#### Policy Management
- ❌ **Policy confirmation/rollback** - Deferred to v1.1
- ❌ **Policy diff visualization** - Deferred to v1.1
- ❌ **Change history UI** - Deferred to v1.1
- ❌ **Policy templates** - Deferred to v2.0
- ❌ **Policy import/export** - Deferred to v2.0

#### FQDN Advanced
- ❌ **Custom DNS servers** - Use system resolver only
- ❌ **IPv6 FQDN resolution** - IPv4 only in MVP
- ❌ **DNSSEC validation** - Deferred
- ❌ **FQDN resolution caching** - Basic caching only

#### NAT Support
- ❌ **NAT rules** (SNAT/DNAT) - Deferred to v1.1
- ❌ **Port forwarding** - Deferred to v1.1

#### Advanced Security
- ❌ **RBAC** (Role-Based Access Control) - Basic user roles only
- ❌ **SSO/SAML integration** - Deferred to v2.0
- ❌ **Certificate pinning** - Deferred to v1.1
- ❌ **mTLS** - Deferred to v1.1

#### Monitoring and Observability
- ❌ **Prometheus metrics** - Deferred to v1.1
- ❌ **Grafana dashboards** - Deferred to v1.1
- ❌ **Alerting system** - Deferred to v1.1
- ❌ **Performance metrics** - Basic metrics only

#### Deployment Options
- ❌ **On-premise Control Plane** - SaaS only for MVP
- ❌ **Kubernetes operator** - Deferred to v2.0
- ❌ **Docker Compose deployment** - Manual setup only
- ❌ **High Availability** - Single instance only

#### Advanced Configuration
- ❌ **Per-agent configuration overrides** - Basic only
- ❌ **Configuration templates** - Deferred to v1.1
- ❌ **Configuration versioning** - Deferred to v1.1

#### Integration
- ❌ **Terraform provider** - Deferred to v2.0
- ❌ **Ansible module** - Deferred to v2.0
- ❌ **CI/CD integration** - Deferred to v2.0
- ❌ **Webhooks** - Deferred to v1.1

## Success Criteria

### Functional Requirements
- [ ] Agent can register with Control Plane
- [ ] Agent can pull and apply nftables policy
- [ ] Administrator can create objects and rules via API
- [ ] Policies are correctly applied to agent groups
- [ ] FQDN objects resolve and update nftables sets
- [ ] Lockout prevention prevents agent disconnection
- [ ] Automatic rollback works on policy application failure

### Performance Requirements
- [ ] Agent registration: < 2 seconds
- [ ] Policy pull: < 1 second
- [ ] Policy application: < 5 seconds for 100 rules
- [ ] FQDN resolution: < 1 second per FQDN
- [ ] Support 100+ agents per organization
- [ ] Support 1000+ rules per group

### Safety Requirements
- [ ] Zero lockout incidents in testing
- [ ] 100% rollback success rate on failures
- [ ] All policy changes backed up before application
- [ ] Validation prevents invalid policies

### Usability Requirements
- [ ] API is well-documented (OpenAPI/Swagger)
- [ ] Agent installation takes < 5 minutes
- [ ] Configuration is intuitive (YAML)
- [ ] Error messages are clear and actionable

## Development Phases

### Phase 1: Foundation (Weeks 1-4)
**Goal**: Basic Control Plane and Agent communication

- [ ] Project structure setup
- [ ] Database schema and migrations
- [ ] Control Plane HTTP server
- [ ] Agent registration flow
- [ ] JWT token generation/validation
- [ ] Basic policy generation

**Deliverable**: Agent can register and receive a policy (even if dummy)

### Phase 2: Policy Application (Weeks 5-8)
**Goal**: Agent can apply nftables rules

- [ ] JSON to nftables conversion
- [ ] nftables rule application
- [ ] Status reporting
- [ ] Basic validation
- [ ] Lockout prevention
- [ ] Backup mechanism

**Deliverable**: End-to-end flow: Create rule → Agent applies → Status reported

### Phase 3: Objects and Groups (Weeks 9-12)
**Goal**: Full object-based management

- [ ] Network objects CRUD
- [ ] Service objects CRUD
- [ ] Agent groups management
- [ ] Policy generation from objects
- [ ] Group-based policy application

**Deliverable**: Create objects, reference in rules, apply to groups

### Phase 4: FQDN Support (Weeks 13-14)
**Goal**: Dynamic DNS resolution

- [ ] FQDN object definition
- [ ] DNS resolution in agent
- [ ] nftables set updates
- [ ] Change detection and reporting

**Deliverable**: FQDN objects resolve and update automatically

### Phase 5: Safety and Polish (Weeks 15-16)
**Goal**: Production-ready safety features

- [ ] Enhanced lockout checks
- [ ] Robust rollback mechanism
- [ ] Comprehensive error handling
- [ ] Logging and monitoring basics
- [ ] Documentation completion
- [ ] Testing and bug fixes

**Deliverable**: MVP ready for beta testing

## Technical Constraints

### MVP Limitations
- **Single Control Plane instance** (no HA)
- **PostgreSQL only** (no other databases)
- **Linux agents only** (no Windows/macOS)
- **nftables only** (no iptables, no eBPF)
- **IPv4 focus** (IPv6 support limited)
- **English only** (no i18n)

### Dependencies
- Go 1.21+
- PostgreSQL 14+
- Linux kernel 3.13+ (for nftables)
- nftables 0.9.0+

## Testing Strategy

### Unit Tests
- Policy generation logic
- nftables conversion
- Validation functions
- Object resolution

### Integration Tests
- Agent registration flow
- Policy pull and application
- FQDN resolution
- Rollback scenarios

### End-to-End Tests
- Complete workflow: Create rule → Apply → Verify
- Multi-agent scenarios
- Multi-tenant isolation
- Failure recovery

## Documentation Requirements

### MVP Documentation
- ✅ Architecture documentation (complete)
- [ ] API documentation (OpenAPI spec)
- [ ] Agent installation guide
- [ ] Control Plane deployment guide
- [ ] Quick start guide
- [ ] Troubleshooting guide

### Code Documentation
- [ ] Go code comments
- [ ] Package documentation
- [ ] Example usage

## Post-MVP Roadmap

### v1.1 (3-6 months after MVP)
- Policy confirmation and rollback
- Policy diff visualization
- NAT support
- Enhanced monitoring
- On-premise deployment option

### v1.2 (6-9 months after MVP)
- Web UI (basic)
- Advanced FQDN features
- Configuration templates
- Webhooks

### v2.0 (12+ months after MVP)
- Full web UI
- High Availability
- eBPF support
- Terraform/Ansible integration
- Advanced RBAC
- SSO integration

## Decision Log

### Why No UI in MVP?
- **Reason**: API-first approach allows faster iteration
- **Benefit**: Users can integrate with existing tools
- **Trade-off**: Less user-friendly, but more flexible

### Why No Confirmation/Rollback in MVP?
- **Reason**: Core functionality is priority
- **Benefit**: Simpler implementation, faster to market
- **Trade-off**: Less safety, but basic rollback on failure is included

### Why No NAT in MVP?
- **Reason**: NAT adds significant complexity
- **Benefit**: Focus on core filtering first
- **Trade-off**: Limited use cases, but covers 80% of needs

### Why FQDN in MVP?
- **Reason**: High-value feature, relatively simple to implement
- **Benefit**: Differentiates from competitors
- **Trade-off**: Adds complexity, but manageable

## Success Metrics

### Technical Metrics
- **Uptime**: 99.5%+ for Control Plane
- **Latency**: < 100ms for API calls
- **Error Rate**: < 0.1% for policy applications
- **Rollback Success**: 100%

### Business Metrics (Post-MVP)
- **User Adoption**: 10+ organizations in beta
- **Agent Deployment**: 100+ agents managed
- **Feature Usage**: 80%+ using FQDN objects
- **Satisfaction**: 4/5+ rating from beta users

---

**Last Updated**: 2024-01-15  
**Version**: 1.0  
**Status**: Draft - Ready for Review
