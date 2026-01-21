# Handshake & Security Protocol

This document defines the authentication, authorization, and secure communication protocol between the Control Plane and Edge Agents.

## Overview

Security is paramount for a firewall management system. All communication must be encrypted, authenticated, and auditable. The protocol is designed to work in environments with strict security requirements (zero inbound ports, certificate pinning, etc.).

## Authentication Flow

### 1. Initial Registration (Bootstrap)

The agent registers with the Control Plane using a one-time activation token.

#### Prerequisites

- **Activation Token**: Provided during agent installation (environment variable, config file, or installation script)
- Token format: `act_<random_64_char_hex>`
- Token lifetime: 24 hours (single use)
- Token scope: Organization-specific

#### Registration Process

```
Agent                                    Control Plane
  |                                            |
  |-- POST /auth/register ------------------->|
  |    { activation_token, hostname, os, ... } |
  |                                            |
  |<-- 201 Created ----------------------------|
  |    { agent_id, access_token, refresh_token }
  |                                            |
```

#### Registration Request

```http
POST /v1/auth/register HTTP/1.1
Host: api.netcontrol.io
Content-Type: application/json

{
  "activation_token": "act_abc123...",
  "hostname": "web-server-01",
  "os": { ... },
  "network": { ... },
  "nftables": { ... }
}
```

#### Registration Response

```http
HTTP/1.1 201 Created
Content-Type: application/json

{
  "agent_id": "550e8400-e29b-41d4-a716-446655440000",
  "access_token": "eyJhbGciOiJSUzI1NiIsInR5cCI6IkpXVCJ9...",
  "refresh_token": "eyJhbGciOiJSUzI1NiIsInR5cCI6IkpXVCJ9...",
  "organization_id": "660e8400-e29b-41d4-a716-446655440001",
  "poll_interval_seconds": 60,
  "expires_at": "2024-01-16T10:30:00Z"
}
```

#### Security Measures

- Activation token is single-use (invalidated after registration)
- Token must be used within 24 hours of generation
- Failed registration attempts are rate-limited (5 per hour per IP)
- Agent information is logged for audit

---

### 2. Access Token (JWT)

After registration, the agent uses JWT tokens for all subsequent API calls.

#### Token Structure

**Header**:
```json
{
  "alg": "RS256",
  "typ": "JWT"
}
```

**Payload**:
```json
{
  "sub": "agent_id",
  "org": "organization_id",
  "iat": 1640995200,
  "exp": 1640998800,
  "type": "access"
}
```

**Signature**: RSA-256 signature using Control Plane private key

#### Token Claims

- **sub** (subject): Agent UUID
- **org** (organization): Organization UUID (for multi-tenant isolation)
- **iat** (issued at): Unix timestamp
- **exp** (expiration): Unix timestamp (typically 1 hour)
- **type**: Token type ("access" or "refresh")

#### Token Usage

All authenticated requests include the token in the Authorization header:

```http
GET /v1/config/pull HTTP/1.1
Host: api.netcontrol.io
Authorization: Bearer eyJhbGciOiJSUzI1NiIsInR5cCI6IkpXVCJ9...
```

#### Token Validation

Control Plane validates:
1. Token signature (RSA-256)
2. Token expiration
3. Agent ID exists and is active
4. Organization ID matches request context

---

### 3. Token Refresh

Access tokens expire after 1 hour. Agents must refresh them using the refresh token.

#### Refresh Flow

```
Agent                                    Control Plane
  |                                            |
  |-- POST /auth/refresh -------------------->|
  |    { refresh_token }                       |
  |                                            |
  |<-- 200 OK ---------------------------------|
  |    { access_token, expires_at }            |
  |                                            |
```

#### Refresh Request

```http
POST /v1/auth/refresh HTTP/1.1
Host: api.netcontrol.io
Content-Type: application/json

{
  "refresh_token": "eyJhbGciOiJSUzI1NiIsInR5cCI6IkpXVCJ9..."
}
```

#### Refresh Response

```http
HTTP/1.1 200 OK
Content-Type: application/json

{
  "access_token": "eyJhbGciOiJSUzI1NiIsInR5cCI6IkpXVCJ9...",
  "expires_at": "2024-01-15T11:30:00Z"
}
```

#### Refresh Token Security

- Refresh tokens expire after 30 days
- Refresh tokens are single-use (new refresh token issued on each refresh)
- Refresh tokens can be revoked by organization admin
- Failed refresh attempts are logged and rate-limited

---

## Transport Security

### TLS Requirements

All communication must use TLS 1.2 or higher (TLS 1.3 preferred).

#### TLS Configuration

**Control Plane**:
- Valid X.509 certificate from trusted CA (Let's Encrypt, commercial CA)
- Certificate must include Subject Alternative Names (SAN) for all domains
- Strong cipher suites only (no TLS 1.0/1.1, no weak ciphers)

**Agent**:
- Verify server certificate against system CA bundle
- Support certificate pinning for on-premise deployments
- Reject self-signed certificates (unless explicitly configured)

#### Certificate Pinning (Optional)

For on-premise deployments, agents can pin the Control Plane certificate:

```go
// Example: Pin certificate fingerprint
expectedFingerprint := "SHA256:abc123..."
actualFingerprint := getServerCertFingerprint(conn)
if actualFingerprint != expectedFingerprint {
    return error("certificate pinning failed")
}
```

---

## Communication Patterns

### Pull-Based Architecture

**Principle**: Agents initiate all communication. No inbound connections required.

**Benefits**:
- No firewall rules needed on client side
- Works behind NAT
- Reduces attack surface
- Easier to deploy in restricted environments

### Polling Strategy

Agents poll the Control Plane at configurable intervals:

- **Default**: 60 seconds
- **Minimum**: 30 seconds (rate limit protection)
- **Maximum**: 300 seconds (for offline resilience)
- **Backoff**: Exponential backoff on failures (1s, 2s, 4s, 8s, 16s, 32s, 60s)

### Conditional Requests

Agents include the last known policy_id to enable conditional requests:

```http
GET /v1/config/pull HTTP/1.1
If-None-Match: "policy-abc123"
```

Control Plane responds:
- `200 OK` with new policy if changed
- `304 Not Modified` if unchanged (saves bandwidth)

---

## Agent Identity & Authorization

### Agent Identification

Each agent has a unique identity:
- **Agent ID**: UUID assigned during registration
- **Hostname**: System hostname (for display purposes)
- **Fingerprint**: SHA256 hash of (hostname + MAC address + CPU ID)

### Multi-Tenant Isolation

All API requests are scoped to an organization:

1. Agent token contains `org` claim
2. Control Plane validates organization ID on every request
3. Database queries filtered by organization_id
4. Agents can only access their organization's data

### Group-Based Authorization

Agents inherit policies from their assigned groups:
- Agent can belong to multiple groups
- Policies from all groups are merged (with priority rules)
- Group membership managed by organization admins

---

## Secret Management

### Agent-Side Secrets

**Storage Options** (in order of preference):

1. **Keyring/Keychain** (Linux: libsecret, macOS: Keychain, Windows: Credential Manager)
2. **Encrypted file** (AES-256-GCM) with key derived from system TPM or hardware ID
3. **Environment variables** (least secure, only for development)

**Secrets Stored**:
- Access token (encrypted)
- Refresh token (encrypted)
- Agent ID (plaintext, not sensitive)

**File Permissions**:
- Config directory: `0700` (owner read/write/execute only)
- Token file: `0600` (owner read/write only)

### Control Plane Secrets

- JWT signing keys (RSA-2048 or higher)
- Database credentials
- Activation token generation keys

All stored in:
- Environment variables (12-factor app)
- Secret management service (HashiCorp Vault, AWS Secrets Manager)
- Never committed to version control

---

## Audit & Logging

### Audit Requirements

All security-relevant events must be logged:

**Events Logged**:
- Agent registration (success/failure)
- Token refresh (success/failure)
- Policy application (success/failure)
- Authentication failures
- Authorization violations
- Token revocation

**Log Fields**:
- Timestamp (ISO8601)
- Event type
- Agent ID
- Organization ID
- IP address
- User ID (for admin actions)
- Result (success/failure)
- Error message (if applicable)

### Log Retention

- **Security events**: 1 year minimum
- **Policy changes**: 7 years (compliance)
- **Status reports**: 90 days

---

## Threat Mitigation

### Common Attacks

#### 1. Token Theft

**Mitigation**:
- Short-lived access tokens (1 hour)
- Token rotation on refresh
- Revocation capability
- IP-based rate limiting

#### 2. Replay Attacks

**Mitigation**:
- JWT includes `iat` (issued at) timestamp
- Server validates token freshness
- Nonce in critical operations (future enhancement)

#### 3. Man-in-the-Middle

**Mitigation**:
- TLS 1.3 with certificate validation
- Certificate pinning (optional)
- HSTS headers

#### 4. Brute Force Registration

**Mitigation**:
- Rate limiting (5 attempts per hour per IP)
- Activation tokens are single-use
- Token expiration (24 hours)

#### 5. Agent Impersonation

**Mitigation**:
- Agent ID is UUID (not guessable)
- Token contains agent ID (validated server-side)
- Agent fingerprint validation (future enhancement)

---

## On-Premise Deployment Considerations

For on-premise deployments, additional security measures:

### Certificate Management

- Control Plane uses organization's internal CA
- Agents configured with custom CA bundle
- Certificate pinning recommended

### Network Isolation

- Control Plane accessible only on internal network
- Agents communicate via internal DNS
- No internet connectivity required

### Key Rotation

- JWT signing keys rotated quarterly
- Activation tokens regenerated per deployment
- Database encryption keys managed by organization

---

## Compliance

### Security Standards

The protocol is designed to meet:
- **SOC 2**: Access controls, encryption, audit logging
- **ISO 27001**: Information security management
- **PCI DSS**: If handling payment card data (network segmentation)

### Data Protection

- **Encryption at rest**: Database encryption (AES-256)
- **Encryption in transit**: TLS 1.3
- **Data minimization**: Only necessary data collected
- **Retention**: Configurable data retention policies

---

## Future Enhancements

### Mutual TLS (mTLS)

For enhanced security, future versions may support:
- Client certificates for agent authentication
- Certificate-based agent enrollment
- Hardware security modules (HSM) support

### OAuth 2.0 / OIDC

For web UI authentication:
- OAuth 2.0 for user authentication
- OpenID Connect for identity federation
- SAML 2.0 for enterprise SSO

### API Keys

For programmatic access:
- Service account API keys
- Scoped permissions
- Key rotation policies
