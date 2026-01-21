# Error Handling

This document defines error handling strategies, error codes, and recovery procedures for NetControl.

## Overview

Error handling in NetControl follows a defense-in-depth approach: errors are handled at multiple layers (agent, API, database) with appropriate logging, reporting, and recovery mechanisms.

## Error Categories

### 1. Network Errors

**Agent → Control Plane Communication**

| Error | Cause | Agent Behavior | Control Plane Behavior |
|-------|-------|----------------|----------------------|
| Connection timeout | Network unreachable | Exponential backoff, transition to Offline state | N/A |
| DNS resolution failure | DNS server down | Use cached IP, retry | N/A |
| TLS handshake failure | Certificate invalid | Log error, abort connection | Log security event |
| 401 Unauthorized | Token expired | Refresh token, retry | Log authentication failure |
| 429 Rate Limited | Too many requests | Back off, respect Retry-After header | Return 429 with Retry-After |
| 500 Internal Server Error | Server error | Retry with exponential backoff | Log error, alert ops |

**Recovery Strategy**:
- Temporary errors: Retry with exponential backoff
- Authentication errors: Refresh token or re-register
- Persistent errors: Transition to Offline state, continue with last known good policy

### 2. Configuration Errors

**Policy Validation Failures**

| Error | Cause | Agent Behavior | Control Plane Behavior |
|-------|-------|----------------|----------------------|
| Invalid JSON | Malformed payload | Reject policy, stay on current | Log error, alert admin |
| Missing object reference | Object deleted | Reject policy, report error | Validate before sending |
| Invalid IP format | Malformed CIDR | Reject policy, report error | Validate on creation |
| Rule priority conflict | Duplicate priority | Reject policy, report error | Validate on creation |
| Safety violation | Would lock out agent | Reject policy, DO NOT APPLY | Validate before sending |

**Recovery Strategy**:
- Agent never applies invalid policies
- Agent reports validation errors to Control Plane
- Control Plane fixes policy and resends
- Agent continues with last known good policy

### 3. nftables Errors

**Rule Application Failures**

| Error | Cause | Agent Behavior | Control Plane Behavior |
|-------|-------|----------------|----------------------|
| Syntax error | Invalid nftables syntax | Rollback, report error | Log error, alert admin |
| Permission denied | Insufficient privileges | Rollback, report error | Log error, alert admin |
| Resource limit | Too many rules | Rollback, report error | Validate limits before sending |
| Kernel error | Kernel incompatibility | Rollback, report error | Log error, alert ops |

**Recovery Strategy**:
- Always backup before applying
- Rollback on any failure
- Report error to Control Plane
- Continue with previous policy

### 4. DNS Resolution Errors (FQDN)

**FQDN Resolution Failures**

| Error | Cause | Agent Behavior | Control Plane Behavior |
|-------|-------|----------------|----------------------|
| DNS timeout | DNS server slow | Keep existing IPs, retry with backoff | Log warning in status report |
| NXDOMAIN | Domain doesn't exist | Keep existing IPs, log error | Alert admin |
| SERVFAIL | DNS server error | Keep existing IPs, retry | Log warning |
| No A/AAAA records | Domain has no IPs | Clear set (if configured), log warning | Alert admin |

**Recovery Strategy**:
- Never clear sets on temporary failures
- Keep existing IPs until resolution succeeds
- Exponential backoff on failures
- Report failures in status reports

### 5. Database Errors

**Control Plane Database Issues**

| Error | Cause | Control Plane Behavior |
|-------|-------|----------------------|
| Connection pool exhausted | Too many connections | Return 503, retry logic in client |
| Query timeout | Slow query | Log error, return 500 |
| Constraint violation | Duplicate key, FK violation | Return 400 with details |
| Deadlock | Concurrent transactions | Retry transaction |

**Recovery Strategy**:
- Connection pooling with limits
- Query timeouts and cancellation
- Transaction retry logic
- Graceful degradation (read-only mode)

## Error Codes

### API Error Codes

Standard error codes returned by Control Plane API:

| Code | HTTP Status | Description |
|------|-------------|-------------|
| `INVALID_TOKEN` | 401 | Authentication token is invalid or expired |
| `AGENT_NOT_FOUND` | 404 | Agent ID not registered or deleted |
| `POLICY_NOT_FOUND` | 404 | No policy available for this agent |
| `INVALID_PAYLOAD` | 400 | Request payload is malformed |
| `VALIDATION_ERROR` | 400 | Policy validation failed |
| `RATE_LIMITED` | 429 | Too many requests |
| `INTERNAL_ERROR` | 500 | Server-side error |
| `SERVICE_UNAVAILABLE` | 503 | Service temporarily unavailable |
| `CONFLICT` | 409 | Resource conflict (e.g., duplicate name) |

### Agent Error Codes

Error codes used in agent logs and status reports:

| Code | Severity | Description |
|------|----------|-------------|
| `REGISTRATION_FAILED` | ERROR | Failed to register with Control Plane |
| `TOKEN_REFRESH_FAILED` | ERROR | Failed to refresh access token |
| `POLICY_FETCH_FAILED` | WARN | Failed to fetch policy from Control Plane |
| `POLICY_VALIDATION_FAILED` | ERROR | Policy validation failed |
| `NFTABLES_SYNTAX_ERROR` | ERROR | Generated nftables config has syntax error |
| `NFTABLES_APPLY_FAILED` | ERROR | Failed to apply nftables rules |
| `ROLLBACK_FAILED` | CRITICAL | Failed to rollback to previous configuration |
| `FQDN_RESOLUTION_FAILED` | WARN | FQDN DNS resolution failed |
| `LOCKOUT_RISK_DETECTED` | CRITICAL | Policy would lock out agent |

## Error Response Format

All API errors follow this structure:

```json
{
  "error": {
    "code": "ERROR_CODE",
    "message": "Human-readable error message",
    "details": {
      "field": "additional context",
      "validation_errors": ["specific validation failures"]
    }
  },
  "timestamp": "2024-01-15T10:30:00Z",
  "request_id": "550e8400-e29b-41d4-a716-446655440000"
}
```

## Status Report Error Format

Agent status reports include error details:

```json
{
  "status": "failure",
  "errors": [
    {
      "rule_id": "rule-123",
      "code": "NFTABLES_SYNTAX_ERROR",
      "message": "Invalid IP address format in source",
      "severity": "error",
      "timestamp": "2024-01-15T10:30:00Z"
    }
  ]
}
```

## Recovery Procedures

### Agent Recovery

**Scenario**: Agent cannot reach Control Plane

1. **Immediate**: Continue with last known good policy
2. **Short-term** (1-24 hours): Retry with exponential backoff
3. **Long-term** (>24 hours): Alert administrator, log critical error

**Scenario**: Policy application failed

1. **Immediate**: Rollback to previous configuration
2. **Report**: Send error status report to Control Plane
3. **Continue**: Stay in Polling state, wait for fixed policy

**Scenario**: FQDN resolution failed

1. **Immediate**: Keep existing IPs in nftables set
2. **Retry**: Exponential backoff (60s, 120s, 240s, 300s max)
3. **Report**: Include failure in status report
4. **Alert**: If failure persists >1 hour, alert admin

### Control Plane Recovery

**Scenario**: Database connection lost

1. **Immediate**: Return 503 Service Unavailable
2. **Retry**: Connection pool retry logic
3. **Degrade**: Read-only mode if write operations fail
4. **Alert**: Notify operations team

**Scenario**: Invalid policy sent to agent

1. **Detect**: Agent reports validation error
2. **Fix**: Admin corrects policy in UI
3. **Resend**: Control Plane sends corrected policy
4. **Verify**: Agent confirms successful application

## Logging and Monitoring

### Error Logging

All errors are logged with:
- Timestamp (ISO8601)
- Error code
- Error message
- Context (agent_id, policy_id, user_id, etc.)
- Stack trace (for internal errors)

### Error Metrics

Monitor these error rates:
- `agent_registration_errors_total`
- `policy_validation_errors_total`
- `nftables_apply_errors_total`
- `fqdn_resolution_errors_total`
- `api_errors_total{code="..."}`

### Alerting Thresholds

Alert on:
- Agent registration failure rate > 5%
- Policy application failure rate > 1%
- FQDN resolution failure rate > 10% (for >1 hour)
- API error rate > 1%
- Database connection errors

## Best Practices

### For Agents

1. **Always validate** before applying
2. **Always backup** before changes
3. **Always rollback** on failure
4. **Never apply** policies that would lock out the agent
5. **Report all errors** to Control Plane

### For Control Plane

1. **Validate early** (on creation, not on send)
2. **Validate safety** (check lockout risks)
3. **Log comprehensively** (for audit and debugging)
4. **Return clear errors** (actionable error messages)
5. **Monitor error rates** (proactive alerting)

## Testing Error Scenarios

### Agent Testing

Test these scenarios:
- Network partition (agent offline)
- Invalid policy JSON
- Missing object references
- nftables syntax errors
- FQDN resolution failures
- Token expiration
- Rollback failures

### Control Plane Testing

Test these scenarios:
- Database connection loss
- Invalid policy creation
- Concurrent policy updates
- Rate limiting
- Authentication failures
- Service degradation

## Error Documentation

All error codes should be documented with:
- When it occurs
- What causes it
- How to resolve it
- Prevention strategies

This documentation should be available in:
- API documentation
- Agent logs
- Control Plane dashboard
- Troubleshooting guides
