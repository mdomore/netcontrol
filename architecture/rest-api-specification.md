# REST API Specification

This document defines the REST API endpoints for the NetControl Control Plane.

## Base URL

```
https://api.netcontrol.io/v1
```

For on-premise deployments:
```
https://control-plane.internal.domain/v1
```

## Authentication

All endpoints (except `/health`) require authentication using JWT tokens in the Authorization header:

```
Authorization: Bearer <token>
```

## Endpoints

### Health Check

Check if the Control Plane is operational.

**Endpoint**: `GET /health`

**Authentication**: None

**Response**:
```json
{
  "status": "healthy|degraded|unhealthy",
  "version": "string",
  "timestamp": "ISO8601"
}
```

**Status Codes**:
- `200 OK`: Service is operational

---

### Agent Registration

Register a new agent with the Control Plane.

**Endpoint**: `POST /auth/register`

**Authentication**: None (uses activation token)

**Request Body**:
```json
{
  "hostname": "string",
  "os": {
    "distribution": "string",
    "version": "string",
    "kernel": "string"
  },
  "network": {
    "interfaces": [
      {
        "name": "string",
        "ipv4": ["string"],
        "ipv6": ["string"]
      }
    ]
  },
  "nftables": {
    "version": "string",
    "available": "boolean"
  },
  "activation_token": "string"
}
```

**Response**:
```json
{
  "agent_id": "uuid",
  "access_token": "jwt_token",
  "refresh_token": "jwt_token",
  "organization_id": "uuid",
  "poll_interval_seconds": "integer",
  "expires_at": "ISO8601"
}
```

**Status Codes**:
- `201 Created`: Agent registered successfully
- `400 Bad Request`: Invalid activation token or malformed request
- `409 Conflict`: Agent already registered

---

### Configuration Pull

Agent requests its current firewall policy configuration.

**Endpoint**: `GET /config/pull`

**Authentication**: Required (JWT)

**Query Parameters**:
- `last_policy_id` (optional): Last known policy ID for conditional requests

**Response**:
```json
{
  "policy_id": "string",
  "version": "string",
  "timestamp": "ISO8601",
  "organization_id": "uuid",
  "agent_id": "uuid",
  "agent_groups": ["string"],
  "default_policy": { ... },
  "objects": { ... },
  "rules": [ ... ],
  "sets": [ ... ]
}
```

**Status Codes**:
- `200 OK`: Policy configuration returned
- `304 Not Modified`: Policy unchanged (if last_policy_id matches)
- `401 Unauthorized`: Invalid or expired token
- `404 Not Found`: No policy available for this agent

---

### Status Report

Agent reports execution status and results.

**Endpoint**: `POST /status/report`

**Authentication**: Required (JWT)

**Request Body**:
```json
{
  "agent_id": "uuid",
  "policy_id": "string",
  "timestamp": "ISO8601",
  "status": "success|failure|partial",
  "applied_at": "ISO8601",
  "checksum": "string",
  "nftables_version": "string",
  "kernel_version": "string",
  "errors": [
    {
      "rule_id": "string",
      "message": "string",
      "severity": "error|warning"
    }
  ],
  "metrics": {
    "rules_applied": "integer",
    "rules_failed": "integer",
    "execution_time_ms": "integer"
  }
}
```

**Response**:
```json
{
  "received": "boolean",
  "timestamp": "ISO8601"
}
```

**Status Codes**:
- `200 OK`: Status report received
- `400 Bad Request`: Malformed request
- `401 Unauthorized`: Invalid token

---

### Token Refresh

Refresh an expired access token.

**Endpoint**: `POST /auth/refresh`

**Authentication**: None (uses refresh token in body)

**Request Body**:
```json
{
  "refresh_token": "jwt_token"
}
```

**Response**:
```json
{
  "access_token": "jwt_token",
  "expires_at": "ISO8601"
}
```

**Status Codes**:
- `200 OK`: New token issued
- `401 Unauthorized`: Invalid refresh token

---

## Management API (Web UI)

The following endpoints are used by the web interface for policy management.

### Organizations

**Endpoint**: `GET /api/organizations`

List all organizations (admin only).

**Endpoint**: `GET /api/organizations/{org_id}`

Get organization details.

**Endpoint**: `POST /api/organizations`

Create a new organization.

---

### Agent Groups

**Endpoint**: `GET /api/organizations/{org_id}/groups`

List all agent groups for an organization.

**Endpoint**: `POST /api/organizations/{org_id}/groups`

Create a new agent group.

**Request Body**:
```json
{
  "name": "string",
  "description": "string"
}
```

**Endpoint**: `GET /api/organizations/{org_id}/groups/{group_id}`

Get group details.

**Endpoint**: `PUT /api/organizations/{org_id}/groups/{group_id}`

Update group.

**Endpoint**: `DELETE /api/organizations/{org_id}/groups/{group_id}`

Delete group.

---

### Group Configuration

Per-group configuration that applies to all agents in the group.

**Endpoint**: `GET /api/organizations/{org_id}/groups/{group_id}/config`

Get configuration overrides applied to agents in this group.

**Response**:
```json
{
  "polling_interval": "integer",
  "log_level": "debug|info|warn|error|critical",
  "fqdn_default_ttl": "integer"
}
```

**Endpoint**: `PUT /api/organizations/{org_id}/groups/{group_id}/config`

Set configuration defaults for all agents in the group.

**Request Body**:
```json
{
  "polling_interval": "integer",
  "log_level": "debug|info|warn|error|critical",
  "fqdn_default_ttl": "integer"
}
```

**Status Codes**:
- `200 OK`: Configuration updated
- `400 Bad Request`: Invalid configuration
- `404 Not Found`: Group not found

---

### Agents

**Endpoint**: `GET /api/organizations/{org_id}/agents`

List all agents for an organization.

**Query Parameters**:
- `group_id` (optional): Filter by group
- `status` (optional): Filter by status (active, inactive, error)

**Endpoint**: `GET /api/organizations/{org_id}/agents/{agent_id}`

Get agent details.

**Endpoint**: `PUT /api/organizations/{org_id}/agents/{agent_id}/groups`

Assign agent to groups.

**Request Body**:
```json
{
  "group_ids": ["uuid"]
}
```

**Endpoint**: `DELETE /api/organizations/{org_id}/agents/{agent_id}`

Unregister an agent.

---

### Agent Configuration

Per-agent configuration managed from the Control Plane.

**Endpoint**: `GET /api/organizations/{org_id}/agents/{agent_id}/config`

Get effective configuration for a specific agent (including overrides).

**Response**:
```json
{
  "polling_interval": "integer",
  "log_level": "debug|info|warn|error|critical",
  "fqdn_default_ttl": "integer",
  "features": {
    "fqdn_resolution": "boolean",
    "nat_support": "boolean",
    "ipv6_support": "boolean"
  }
}
```

**Endpoint**: `PUT /api/organizations/{org_id}/agents/{agent_id}/config`

Set or override configuration for a specific agent.

**Request Body**:
```json
{
  "polling_interval": "integer",
  "log_level": "debug|info|warn|error|critical",
  "fqdn_default_ttl": "integer",
  "features": {
    "fqdn_resolution": "boolean",
    "nat_support": "boolean",
    "ipv6_support": "boolean"
  }
}
```

**Status Codes**:
- `200 OK`: Configuration updated
- `400 Bad Request`: Invalid configuration
- `404 Not Found`: Agent not found

---

### Network Objects

**Endpoint**: `GET /api/organizations/{org_id}/objects/network`

List network objects.

**Endpoint**: `POST /api/organizations/{org_id}/objects/network`

Create network object.

**Request Body**:
```json
{
  "name": "string",
  "type": "host|network|range",
  "values": ["string"],
  "description": "string"
}
```

**Endpoint**: `PUT /api/organizations/{org_id}/objects/network/{object_id}`

Update network object.

**Endpoint**: `DELETE /api/organizations/{org_id}/objects/network/{object_id}`

Delete network object.

---

### Service Objects

**Endpoint**: `GET /api/organizations/{org_id}/objects/service`

List service objects.

**Endpoint**: `POST /api/organizations/{org_id}/objects/service`

Create service object.

**Request Body**:
```json
{
  "name": "string",
  "protocol": "tcp|udp|icmp|all",
  "ports": ["integer|range"],
  "description": "string"
}
```

**Endpoint**: `PUT /api/organizations/{org_id}/objects/service/{object_id}`

Update service object.

**Endpoint**: `DELETE /api/organizations/{org_id}/objects/service/{object_id}`

Delete service object.

---

### Firewall Rules

**Endpoint**: `GET /api/organizations/{org_id}/groups/{group_id}/rules`

List rules for a group.

**Endpoint**: `POST /api/organizations/{org_id}/groups/{group_id}/rules`

Create a new rule.

**Request Body**:
```json
{
  "priority": "integer",
  "table": "inet|ip|ip6",
  "chain": "string",
  "description": "string",
  "source": {
    "type": "object|any|network",
    "value": "string"
  },
  "destination": {
    "type": "object|any|network",
    "value": "string"
  },
  "service": {
    "type": "object|any",
    "value": "string"
  },
  "interface": {
    "in": "string",
    "out": "string"
  },
  "action": "accept|drop|reject|log",
  "log_prefix": "string",
  "nat": {
    "type": "snat|dnat",
    "to": "string"
  }
}
```

**Endpoint**: `PUT /api/organizations/{org_id}/groups/{group_id}/rules/{rule_id}`

Update a rule.

**Endpoint**: `DELETE /api/organizations/{org_id}/groups/{group_id}/rules/{rule_id}`

Delete a rule.

---

### Policy Confirmation

**Endpoint**: `POST /api/organizations/{org_id}/policies/{policy_id}/confirm`

Confirm that a policy is working correctly (for confirmation-required policies).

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

**Endpoint**: `POST /api/organizations/{org_id}/policies/{policy_id}/rollback`

Manually trigger rollback of a policy (before timeout).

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

**Endpoint**: `GET /api/organizations/{org_id}/policies/{policy_id}/confirmation-status`

Get confirmation status for a policy.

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

---

### Policy Diffs

**Endpoint**: `GET /api/organizations/{org_id}/groups/{group_id}/policies/{policy_id}/diff`

Get the diff for a policy showing what changed.

**Query Parameters**:
- `compare_with` (optional): Policy ID to compare with (default: current active policy)

**Response**: See [Policy Diff and Change Tracking](./policy-diff-tracking.md) for structure.

**Endpoint**: `POST /api/organizations/{org_id}/groups/{group_id}/rules/preview`

Preview changes that would be made by a policy update.

**Request Body**:
```json
{
  "rules": [ ... ]
}
```

**Response**: Diff JSON showing what would change.

**Endpoint**: `GET /api/organizations/{org_id}/groups/{group_id}/changes`

Get history of all changes to a group's policies.

**Query Parameters**:
- `limit` (optional): Number of changes to return (default: 50)
- `since` (optional): ISO8601 timestamp to get changes since

**Response**:
```json
{
  "changes": [
    {
      "policy_id": "string",
      "previous_policy_id": "string",
      "created_at": "ISO8601",
      "created_by": { ... },
      "summary": { ... },
      "confirmed": true,
      "confirmed_at": "ISO8601"
    }
  ],
  "total": 150
}
```

---

## Rate Limiting

API requests are rate-limited to prevent abuse:

- **Agent endpoints**: 60 requests per minute per agent
- **Management API**: 100 requests per minute per user
- **Registration**: 5 requests per hour per IP

Rate limit headers are included in responses:
```
X-RateLimit-Limit: 60
X-RateLimit-Remaining: 45
X-RateLimit-Reset: 1640995200
```

## Error Responses

All errors follow this format:

```json
{
  "error": {
    "code": "ERROR_CODE",
    "message": "Human-readable message",
    "details": {}
  },
  "timestamp": "ISO8601",
  "request_id": "uuid"
}
```

## Pagination

List endpoints support pagination:

**Query Parameters**:
- `page`: Page number (default: 1)
- `limit`: Items per page (default: 50, max: 100)

**Response Headers**:
```
X-Total-Count: 150
X-Page: 1
X-Per-Page: 50
```
