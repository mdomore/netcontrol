# Policy Confirmation and Automatic Rollback

This document describes the optional confirmation mechanism that allows administrators to review policy changes before they become permanent, with automatic rollback if confirmation is not received.

## Overview

NetControl supports two modes of policy deployment:

1. **Immediate Deployment**: Rules are applied immediately and remain active (default behavior)
2. **Confirmation Required**: Rules are applied but automatically rollback after a timeout if not confirmed by an administrator

This mechanism provides a safety net for critical policy changes, allowing administrators to verify that new rules don't cause issues before making them permanent.

## How It Works

### Deployment Flow

```
Admin Creates Policy
    ↓
Policy Applied to Agents
    ↓
[If confirmation_required=true]
    ↓
Agent Enters "Awaiting Confirmation" State
    ↓
Timer Starts (confirmation_timeout_seconds)
    ↓
    ├─→ Admin Confirms → Policy Becomes Permanent
    └─→ Timeout Expires → Automatic Rollback to Previous Policy
```

### State Transitions

1. **Policy Applied**: Agent applies new policy and enters "Awaiting Confirmation" state
2. **Confirmation Window**: Agent waits for confirmation from Control Plane
3. **Two Outcomes**:
   - **Confirmed**: Policy becomes permanent, agent returns to normal operation
   - **Timeout**: Agent automatically rolls back to previous policy

## Configuration

### Policy-Level Configuration

Policies can specify whether confirmation is required:

```json
{
  "policy_id": "pol-abc123",
  "confirmation_required": true,
  "confirmation_timeout_seconds": 300,
  "rules": [ ... ]
}
```

### Field Definitions

- **confirmation_required** (boolean): Whether this policy requires confirmation
  - `true`: Policy will rollback if not confirmed within timeout
  - `false`: Policy is applied immediately and permanently (default)
  
- **confirmation_timeout_seconds** (integer): Maximum time to wait for confirmation
  - Minimum: 60 seconds
  - Maximum: 3600 seconds (1 hour)
  - Default: 300 seconds (5 minutes)
  - Only used when `confirmation_required: true`

### Agent Configuration

Agents can globally enable/disable confirmation support:

```yaml
security:
  confirmation_enabled: true  # Enable confirmation mechanism
  confirmation_default_timeout: 300  # Default timeout if not specified
```

## Agent State Machine Integration

### New State: Awaiting Confirmation

**Description**: Policy has been applied but requires administrator confirmation.

**Entry Conditions**:
- Policy applied successfully
- `confirmation_required: true` in policy
- Previous policy backup exists

**Actions**:
1. Start confirmation timer
2. Send status report with `status: "awaiting_confirmation"`
3. Continue normal operation (polling, FQDN resolution)
4. Monitor for confirmation or timeout

**Transitions**:
- `CONFIRMED` → **Applied** (permanent)
- `TIMEOUT` → **Rollback** → **Polling**
- `NEW_POLICY` → **Validating** (new policy received, cancel confirmation)

**Timer Behavior**:
- Timer counts down from `confirmation_timeout_seconds`
- Agent checks for confirmation on each polling cycle
- If timeout expires, agent automatically rolls back

### Modified State: Applied

**Description**: Policy is permanently applied (either immediate or confirmed).

**Entry Conditions**:
- Policy applied successfully
- Either `confirmation_required: false` OR confirmation received

**Actions**:
- Mark policy as permanent
- Update local policy_id
- Store checksum
- Send success status report
- Clean up temporary files

## Control Plane API

### Confirm Policy

Administrator confirms that a policy is working correctly.

**Endpoint**: `POST /api/organizations/{org_id}/policies/{policy_id}/confirm`

**Request Body**:
```json
{
  "agent_ids": ["uuid"],  // Optional: specific agents, or all if empty
  "comment": "string"     // Optional: reason for confirmation
}
```

**Response**:
```json
{
  "confirmed": true,
  "agents_confirmed": ["uuid"],
  "timestamp": "ISO8601"
}
```

**Status Codes**:
- `200 OK`: Policy confirmed
- `400 Bad Request`: Policy not in awaiting confirmation state
- `404 Not Found`: Policy not found

### Cancel Confirmation (Rollback)

Administrator manually triggers rollback before timeout.

**Endpoint**: `POST /api/organizations/{org_id}/policies/{policy_id}/rollback`

**Request Body**:
```json
{
  "agent_ids": ["uuid"],  // Optional: specific agents
  "reason": "string"      // Reason for rollback
}
```

**Response**:
```json
{
  "rolled_back": true,
  "agents_rolled_back": ["uuid"],
  "timestamp": "ISO8601"
}
```

### Get Confirmation Status

Check which agents are awaiting confirmation.

**Endpoint**: `GET /api/organizations/{org_id}/policies/{policy_id}/confirmation-status`

**Response**:
```json
{
  "policy_id": "string",
  "confirmation_required": true,
  "timeout_seconds": 300,
  "created_at": "ISO8601",
  "expires_at": "ISO8601",
  "agents": [
    {
      "agent_id": "uuid",
      "hostname": "string",
      "status": "awaiting_confirmation|confirmed|rolled_back",
      "applied_at": "ISO8601",
      "timeout_at": "ISO8601"
    }
  ]
}
```

## Status Report Updates

Agents report confirmation status in status reports:

```json
{
  "agent_id": "uuid",
  "policy_id": "pol-abc123",
  "status": "awaiting_confirmation",
  "confirmation": {
    "required": true,
    "timeout_at": "ISO8601",
    "time_remaining_seconds": 180
  },
  "applied_at": "ISO8601"
}
```

## Automatic Rollback on Timeout

### Rollback Process

When confirmation timeout expires:

1. **Agent Detects Timeout**:
   - Timer expires during polling cycle
   - Agent transitions to Rollback state

2. **Rollback Execution**:
   - Restore previous policy from backup
   - Verify rollback successful
   - Send rollback status report to Control Plane

3. **Control Plane Updates**:
   - Mark policy as rolled back
   - Log rollback event in audit log
   - Notify administrators (if configured)

### Rollback Report

```json
{
  "agent_id": "uuid",
  "policy_id": "pol-abc123",
  "status": "rolled_back",
  "rollback_reason": "confirmation_timeout",
  "previous_policy_id": "pol-xyz789",
  "rolled_back_at": "ISO8601"
}
```

## Use Cases

### 1. Production Safety

Deploy new rules to production with confirmation required:
- Rules are applied immediately
- Operations team monitors for issues
- If no problems after 5 minutes, confirm policy
- If issues detected, rollback automatically or manually

### 2. Testing New Policies

Test new firewall rules in staging:
- Apply with short timeout (60 seconds)
- Verify rules work correctly
- Confirm if successful
- Automatic rollback if testing fails

### 3. Emergency Changes

For emergency changes, use immediate deployment:
- Set `confirmation_required: false`
- Rules applied and remain permanent
- No rollback mechanism

## Best Practices

### When to Use Confirmation

**Use confirmation for**:
- Major policy changes affecting many agents
- New rule patterns not previously tested
- Changes to critical security rules
- Production deployments during business hours

**Skip confirmation for**:
- Emergency security patches
- Well-tested rule patterns
- Development/staging environments
- Minor rule adjustments

### Timeout Selection

- **Short (60-120s)**: Testing, staging, low-risk changes
- **Medium (300-600s)**: Production changes, moderate risk
- **Long (900-3600s)**: Major changes, high-risk deployments

### Monitoring During Confirmation Window

Administrators should:
1. Monitor agent status reports
2. Check system logs for errors
3. Verify network connectivity
4. Test critical services
5. Confirm or rollback before timeout

## Integration with Change Tracking

The confirmation mechanism integrates with policy diff visualization:

1. **Before Deployment**: Admin sees diff of changes
2. **After Deployment**: Admin can review what was actually applied
3. **On Confirmation**: Diff is marked as confirmed in audit log
4. **On Rollback**: Diff shows what was rolled back

## Error Handling

### Confirmation Errors

**Network Failure During Confirmation**:
- Agent continues waiting for confirmation
- Timer continues counting down
- If timeout expires, rollback occurs
- Status report sent when connection restored

**Control Plane Unavailable**:
- Agent cannot receive confirmation
- Timer expires, automatic rollback
- Rollback report sent when connection restored

**Multiple Confirmations**:
- First confirmation received is accepted
- Subsequent confirmations are ignored
- Status updated to "confirmed"

## Audit Trail

All confirmation events are logged:

- Policy applied with confirmation required
- Confirmation received (by whom, when)
- Automatic rollback (timeout)
- Manual rollback (by whom, when, reason)

Audit log entries:
```json
{
  "event_type": "policy_confirmed",
  "policy_id": "pol-abc123",
  "agent_id": "uuid",
  "confirmed_by": "user-uuid",
  "confirmed_at": "ISO8601",
  "time_elapsed_seconds": 180
}
```
