# Agent State Machine

This document defines the behavior and state transitions of the Edge Agent.

## Overview

The Edge Agent operates as a state machine that manages the lifecycle of firewall policy application. It must handle network failures, invalid configurations, and edge cases gracefully while maintaining system security.

## States

### 1. Uninitialized

**Description**: Agent has not yet registered with the Control Plane.

**Entry Conditions**:
- Agent binary is first executed
- Agent configuration file is missing or invalid

**Actions**:
- Read activation token from environment variable or config file
- Collect system information (hostname, OS, network interfaces, nftables version)
- Attempt registration with Control Plane

**Transitions**:
- `SUCCESS` → **Registered**
- `FAILURE` → **Error** (retry with exponential backoff)

**Error Handling**:
- Invalid activation token: Log error, exit with code 1
- Network failure: Retry with exponential backoff (max 5 attempts, then exit)

---

### 2. Registered

**Description**: Agent has successfully registered and received authentication tokens.

**Entry Conditions**:
- Successful registration response received
- Access token and refresh token stored securely

**Actions**:
- Store tokens in secure location (encrypted file or keyring)
- Start periodic polling loop
- Set initial poll interval from server response

**Transitions**:
- `START_POLLING` → **Polling**

**Data Stored**:
- Agent ID (UUID)
- Access token (JWT)
- Refresh token (JWT)
- Organization ID (UUID)
- Poll interval (seconds)

---

### 3. Polling

**Description**: Agent is actively polling the Control Plane for configuration updates.

**Entry Conditions**:
- Agent is registered
- Polling loop started

**Actions**:
- Every `poll_interval_seconds`:
  - Send `GET /config/pull` with current policy_id
  - Handle response:
    - `200 OK` with new policy → Transition to **Validating**
    - `304 Not Modified` → Stay in **Polling**
    - `401 Unauthorized` → Transition to **Refreshing**
    - Network error → Transition to **Offline**

**Transitions**:
- `NEW_POLICY` → **Validating**
- `TOKEN_EXPIRED` → **Refreshing**
- `NETWORK_ERROR` → **Offline**
- `SHUTDOWN` → **Stopped**

**Polling Behavior**:
- Use exponential backoff on consecutive failures (max interval: 300 seconds)
- Include `If-None-Match` header with last policy_id for conditional requests
- Continue FQDN resolution in background (independent of policy polling)

---

### 4. Validating

**Description**: Agent has received a new policy and is validating it before application.

**Entry Conditions**:
- New policy JSON received from Control Plane

**Actions**:
1. **Schema Validation**: Verify JSON structure matches expected schema
2. **Semantic Validation**:
   - Check all referenced objects exist
   - Validate IP address formats
   - Verify port ranges are valid
   - Check rule priorities are unique
3. **Safety Checks**:
   - Ensure at least one rule allows SSH (if agent connects via SSH)
   - Verify no rule would lock out the agent itself
   - Check for conflicting NAT rules

**Transitions**:
- `VALID` → **Applying**
- `INVALID` → **Error** (report to Control Plane, keep current policy)

**Error Handling**:
- Invalid JSON: Log error, send status report with error details, stay in **Polling**
- Missing objects: Log warning, send status report, stay in **Polling**
- Safety violation: Log critical error, send status report, **DO NOT APPLY**, stay in **Polling**

---

### 5. Applying

**Description**: Agent is generating and applying nftables configuration.

**Entry Conditions**:
- Policy validation successful

**Actions**:
1. **Generate nftables configuration**:
   - Convert JSON policy to nftables syntax
   - Create temporary configuration file
   - Validate syntax with `nft -c -f <config_file>`
2. **Backup current configuration**:
   - Export current rules: `nft list ruleset > backup_<timestamp>.nft`
   - Store backup location
3. **Apply new configuration**:
   - Load new rules: `nft -f <new_config_file>`
   - Verify rules loaded: `nft list ruleset`
4. **Calculate checksum**:
   - SHA256 hash of applied configuration
5. **Send status report** to Control Plane

**Transitions**:
- `SUCCESS` → **Applied** → **Polling**
- `FAILURE` → **Rollback** → **Error**

**Error Handling**:
- Syntax error: Rollback to previous configuration
- Application failure: Rollback immediately
- Status report failure: Log warning, continue (don't block)

---

### 6. Applied

**Description**: New policy has been successfully applied (permanently).

**Entry Conditions**:
- nftables configuration loaded successfully
- Rules verified active
- Either `confirmation_required: false` OR confirmation received

**Actions**:
- Update local policy_id
- Store checksum of applied configuration
- Mark policy as permanent
- Initialize FQDN resolution loops for any FQDN objects in policy
- Send success status report
- Clean up temporary files

**Transitions**:
- `REPORT_SENT` → **Polling**

**Data Stored**:
- Current policy_id
- Configuration checksum
- Applied timestamp
- FQDN resolution state (for dynamic updates)

---

### 6b. Awaiting Confirmation

**Description**: Policy has been applied but requires administrator confirmation before becoming permanent.

**Entry Conditions**:
- Policy applied successfully
- `confirmation_required: true` in policy
- Previous policy backup exists

**Actions**:
1. Start confirmation timer (countdown from `confirmation_timeout_seconds`)
2. Send status report with `status: "awaiting_confirmation"`
3. Continue normal operation (polling, FQDN resolution)
4. On each polling cycle:
   - Check for confirmation from Control Plane
   - Check if timeout expired
   - Update time remaining

**Transitions**:
- `CONFIRMED` → **Applied** (permanent)
- `TIMEOUT` → **Rollback** → **Polling**
- `NEW_POLICY` → **Validating** (new policy received, cancel confirmation)
- `MANUAL_ROLLBACK` → **Rollback** → **Polling**

**Timer Behavior**:
- Timer counts down from `confirmation_timeout_seconds`
- Agent checks for confirmation on each polling cycle
- If timeout expires, agent automatically transitions to Rollback
- Time remaining reported in status reports

**Data Stored**:
- Current policy_id (temporary)
- Previous policy_id (for rollback)
- Confirmation timeout timestamp
- Backup location

---

### 7. Rollback

**Description**: Policy application failed, rolling back to previous configuration.

**Entry Conditions**:
- Policy application failed
- Safety check violation detected

**Actions**:
1. Restore backup configuration: `nft -f <backup_file>`
2. Verify rollback successful
3. Send error status report to Control Plane
4. Log critical error

**Transitions**:
- `SUCCESS` → **Polling** (with previous policy)
- `FAILURE` → **Error** (critical state)

**Error Handling**:
- Rollback failure: This is a critical state. Agent should:
  - Log critical error
  - Send emergency status report
  - Attempt to restore minimal safe configuration (allow SSH, drop all else)
  - Alert system administrator

---

### 8. Refreshing

**Description**: Access token expired, refreshing authentication.

**Entry Conditions**:
- API request returned 401 Unauthorized
- Token expiration detected

**Actions**:
1. Send `POST /auth/refresh` with refresh token
2. Receive new access token
3. Update stored tokens

**Transitions**:
- `SUCCESS` → **Polling**
- `FAILURE` → **Error** (refresh token expired, re-registration required)

**Error Handling**:
- Refresh token expired: Transition to **Uninitialized** (requires new activation token)
- Network error: Retry with exponential backoff (max 3 attempts)

---

### 9. Offline

**Description**: Agent cannot reach Control Plane (network issue).

**Entry Conditions**:
- Network timeout or connection error
- DNS resolution failure

**Actions**:
- Continue using last known good configuration
- Retry connection with exponential backoff
- Log warnings (don't spam logs)

**Transitions**:
- `CONNECTION_RESTORED` → **Polling**
- `PROLONGED_FAILURE` → **Error** (after 24 hours offline)

**Offline Behavior**:
- Agent continues to enforce last applied policy
- No new rules are applied until connection restored
- Agent should not modify firewall rules while offline
- Log periodic warnings about offline status

---

### 10. Error

**Description**: Agent encountered an unrecoverable error.

**Entry Conditions**:
- Multiple consecutive failures
- Critical system error
- Invalid state transition

**Actions**:
- Log error with full context
- Send error status report (if possible)
- Attempt recovery based on error type
- Alert system administrator

**Transitions**:
- `RECOVERY` → **Polling** or **Registered** (depending on error)
- `CRITICAL` → **Stopped**

**Error Types**:
- **Recoverable**: Token issues, temporary network problems → Retry
- **Critical**: Configuration corruption, rollback failure → Stop agent

---

### 11. Stopped

**Description**: Agent has been gracefully shut down.

**Entry Conditions**:
- SIGTERM or SIGINT received
- Critical error requiring shutdown
- Manual stop command

**Actions**:
- Send final status report (if possible)
- Clean up temporary files
- Exit process

**Final State**: No transitions from this state.

---

## State Transition Diagram

```
[Uninitialized] --register--> [Registered]
[Registered] --start--> [Polling]
[Polling] --new_policy--> [Validating]
[Polling] --token_expired--> [Refreshing]
[Polling] --network_error--> [Offline]
[Validating] --valid--> [Applying]
[Validating] --invalid--> [Error]
[Applying] --success--> [Applied]
[Applying] --failure--> [Rollback]
[Applied] --continue--> [Polling]
[Applied] --confirmation_required--> [Awaiting Confirmation]
[Awaiting Confirmation] --confirmed--> [Applied]
[Awaiting Confirmation] --timeout--> [Rollback]
[Awaiting Confirmation] --new_policy--> [Validating]
[Rollback] --success--> [Polling]
[Rollback] --failure--> [Error]
[Refreshing] --success--> [Polling]
[Refreshing] --failure--> [Uninitialized]
[Offline] --reconnected--> [Polling]
[Error] --recovered--> [Polling]
[Error] --critical--> [Stopped]
```

## Safety Mechanisms

### Lockout Prevention

Before applying any policy, the agent must verify:
- At least one rule allows the agent's management IP/port to reach the Control Plane
- SSH access is maintained (if applicable, based on configured SSH port)
- Agent's own IP is not blocked
- Outbound HTTPS (port 443) to Control Plane is allowed
- Management interface is not blocked

**Lockout Check Algorithm**:
1. Identify agent's management IP (from network interfaces)
2. Identify Control Plane IP/domain
3. Check if any rule allows:
   - Source: agent's IP
   - Destination: Control Plane IP
   - Service: TCP/443 (HTTPS)
4. If no such rule exists, reject policy with lockout error
5. If SSH protection enabled, verify SSH port is accessible

**Lockout Error Response**:
```json
{
  "status": "validation_failed",
  "errors": [{
    "code": "LOCKOUT_RISK_DETECTED",
    "message": "Policy would block agent access to Control Plane",
    "severity": "critical"
  }]
}
```

### Configuration Backup

**Backup Strategy**:
- Always backup current configuration before applying new one
- Backup location: `/var/lib/netcontrol/backups/` (configurable)
- Backup format: nftables ruleset export (`nft list ruleset`)
- Backup naming: `backup_YYYYMMDD_HHMMSS_<policy_id>.nft`
- Compression: Optional (gzip) to save disk space

**Backup Retention**:
- Default: Keep last 3 backups
- Configurable via `backup.retention` setting
- Old backups automatically cleaned up
- Backups preserved on rollback (for recovery)

**Backup Triggers**:
- Before policy change (`backup.on_policy_change: true`)
- On error before rollback (`backup.on_error: true`)
- Manual backup via API (future)

**Backup Contents**:
- Complete nftables ruleset
- Policy metadata (policy_id, checksum, timestamp)
- Agent state snapshot

**Backup Recovery**:
- Automatic: On policy application failure
- Automatic: On confirmation timeout (if enabled)
- Manual: Via Control Plane rollback command
- Emergency: Agent can restore from backup if corrupted

### Rate Limiting

- Maximum one policy application per minute
- Respect server rate limits (back off on 429 responses)
- Don't spam Control Plane with status reports

### Idempotency

- Agent should be able to re-apply the same policy multiple times safely
- Policy application should be idempotent (same result every time)

## FQDN Resolution State

FQDN resolution operates as a parallel process independent of the main state machine:

### Resolution Loop

While agent is in **Polling** or **Applied** state:
1. Periodically resolve FQDN objects (every `ttl_seconds`)
2. Detect IP changes
3. Update nftables sets atomically
4. Log changes and report to Control Plane (via status report)

### Resolution States

- **Resolving**: DNS query in progress
- **Resolved**: IPs obtained, set updated successfully
- **Failed**: Resolution failed, retry scheduled
- **Stale**: No successful resolution for > 24 hours

See [FQDN Resolution](./fqdn-resolution.md) for complete details.

## Logging Requirements

Each state transition should log:
- Timestamp
- State name
- Transition reason
- Relevant data (policy_id, error messages, etc.)

Log levels:
- **DEBUG**: State transitions, polling attempts, FQDN DNS queries
- **INFO**: Successful policy applications, registrations, FQDN IP changes
- **WARN**: Validation warnings, network retries, FQDN resolution failures
- **ERROR**: Application failures, validation errors
- **CRITICAL**: Rollback failures, lockout risks
