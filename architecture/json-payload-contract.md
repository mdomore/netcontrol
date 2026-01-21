# JSON Payload Contract

This document defines the structure of JSON payloads exchanged between the Control Plane and Edge Agents.

## Version

**Current Version**: `1.0`

## Configuration Payload

The main payload sent from Control Plane to Agent containing the complete firewall policy.

### Structure

```json
{
  "policy_id": "string",
  "version": "string",
  "timestamp": "ISO8601",
  "organization_id": "uuid",
  "agent_id": "uuid",
  "agent_groups": ["string"],
  "confirmation_required": "boolean",
  "confirmation_timeout_seconds": "integer",
  "default_policy": {
    "input": "accept|drop|reject",
    "forward": "accept|drop|reject",
    "output": "accept|drop|reject"
  },
  "objects": {
    "network": [
      {
        "id": "string",
        "name": "string",
        "type": "host|network|range",
        "values": ["string"],
        "description": "string"
      }
    ],
    "service": [
      {
        "id": "string",
        "name": "string",
        "protocol": "tcp|udp|icmp|all",
        "ports": ["integer|range"],
        "description": "string"
      }
    ],
    "fqdn": [
      {
        "id": "string",
        "name": "string",
        "domains": ["string"],
        "resolve_ipv4": "boolean",
        "resolve_ipv6": "boolean",
        "ttl_seconds": "integer",
        "description": "string"
      }
    ]
  },
  "rules": [
    {
      "id": "string",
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
  ],
  "sets": [
    {
      "name": "string",
      "type": "ipv4_addr|ipv6_addr|inet_proto|inet_service",
      "elements": ["string"]
    }
  ]
}
```

### Field Definitions

#### Top-Level Fields

- **policy_id**: Unique identifier for this policy version (UUID or semantic version)
- **version**: Policy schema version (e.g., "1.0")
- **timestamp**: ISO8601 timestamp of policy generation
- **organization_id**: UUID of the organization (multi-tenant isolation)
- **agent_id**: UUID of the requesting agent
- **agent_groups**: Array of group names this agent belongs to
- **confirmation_required**: Whether this policy requires administrator confirmation (default: false)
- **confirmation_timeout_seconds**: Time in seconds to wait for confirmation before auto-rollback (default: 300, min: 60, max: 3600)
- **default_policy**: Default action for each chain when no rule matches

#### Network Objects

- **id**: Unique identifier (e.g., "web_servers")
- **name**: Human-readable name
- **type**: 
  - `host`: Single IP address
  - `network`: CIDR notation (e.g., "10.0.0.0/24")
  - `range`: IP range (e.g., "10.0.0.10-10.0.0.20")
- **values**: Array of IP addresses, CIDRs, or ranges
- **description**: Optional description

#### Service Objects

- **id**: Unique identifier (e.g., "http_https")
- **name**: Human-readable name
- **protocol**: Network protocol
- **ports**: Array of port numbers or ranges (e.g., [80, 443] or ["8080-8090"])
- **description**: Optional description

#### FQDN Objects

- **id**: Unique identifier (e.g., "cdn_servers")
- **name**: Human-readable name
- **domains**: Array of FQDNs to resolve (e.g., ["cdn.example.com", "api.example.com"])
- **resolve_ipv4**: Whether to resolve IPv4 addresses (default: true)
- **resolve_ipv6**: Whether to resolve IPv6 addresses (default: false)
- **ttl_seconds**: Minimum time between resolution attempts in seconds (default: 300)
- **description**: Optional description

**Note**: FQDN objects are resolved dynamically by agents. See [FQDN Resolution](./fqdn-resolution.md) for details.

#### Rules

- **id**: Unique rule identifier
- **priority**: Order of rule evaluation (lower = higher priority)
- **table**: nftables table (inet for IPv4+IPv6, ip for IPv4 only, ip6 for IPv6 only)
- **chain**: Chain name (input, forward, output, or custom)
- **description**: Human-readable description
- **source/destination**: 
  - `type: "object"`: Reference to a network object ID
  - `type: "any"`: Match any address
  - `type: "network"`: Direct CIDR notation
  - `value`: Object ID or network string
- **service**: Similar structure to source/destination
- **interface**: Optional interface matching (in/out)
- **action**: Rule action
- **log_prefix**: Optional prefix for log entries
- **nat**: Optional NAT configuration

#### Sets

nftables sets for efficient matching of multiple values.

- **name**: Set name
- **type**: nftables set type
- **elements**: Array of set elements

## Status Report Payload

Payload sent from Agent to Control Plane reporting execution status.

### Structure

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
  },
  "confirmation": {
    "required": "boolean",
    "status": "awaiting_confirmation|confirmed|rolled_back|none",
    "timeout_at": "ISO8601",
    "time_remaining_seconds": "integer"
  },
  "fqdn_updates": [
    {
      "object_id": "string",
      "timestamp": "ISO8601",
      "added": ["string"],
      "removed": ["string"],
      "current_count": "integer"
    }
  ]
}
```

### Field Definitions

- **agent_id**: UUID of the reporting agent
- **policy_id**: Policy version that was applied
- **status**: Overall application status
- **applied_at**: When the policy was successfully applied
- **checksum**: SHA256 hash of the generated nftables configuration
- **nftables_version**: Version of nftables binary on the system
- **kernel_version**: Linux kernel version
- **errors**: Array of errors/warnings encountered
- **metrics**: Performance and statistics
- **confirmation**: Confirmation status (if policy requires confirmation)
  - **required**: Whether confirmation is required
  - **status**: Current confirmation status
  - **timeout_at**: When confirmation timeout expires
  - **time_remaining_seconds**: Seconds remaining before auto-rollback
- **fqdn_updates**: Array of FQDN resolution changes (if any occurred since last report)

## Registration Payload

Initial payload sent by Agent during first-time registration.

### Structure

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

### Field Definitions

- **hostname**: System hostname
- **os**: Operating system information
- **network**: Network interface information
- **nftables**: nftables availability check
- **activation_token**: Token provided during agent installation

## Error Response Payload

Standard error response format.

### Structure

```json
{
  "error": {
    "code": "string",
    "message": "string",
    "details": "object"
  },
  "timestamp": "ISO8601",
  "request_id": "string"
}
```

### Error Codes

- `INVALID_TOKEN`: Authentication token is invalid or expired
- `AGENT_NOT_FOUND`: Agent ID not registered
- `POLICY_NOT_FOUND`: No policy available for this agent
- `INVALID_PAYLOAD`: Request payload is malformed
- `RATE_LIMITED`: Too many requests
- `INTERNAL_ERROR`: Server-side error

## Examples

### Minimal Policy Example

```json
{
  "policy_id": "pol-abc123",
  "version": "1.0",
  "timestamp": "2024-01-15T10:30:00Z",
  "organization_id": "org-123",
  "agent_id": "agent-456",
  "agent_groups": ["web-servers"],
  "default_policy": {
    "input": "drop",
    "forward": "drop",
    "output": "accept"
  },
  "objects": {
    "network": [
      {
        "id": "admin_net",
        "name": "Admin Network",
        "type": "network",
        "values": ["10.0.0.0/24"]
      }
    ],
    "service": [
      {
        "id": "ssh",
        "name": "SSH",
        "protocol": "tcp",
        "ports": [22]
      }
    ]
  },
  "rules": [
    {
      "id": "rule-1",
      "priority": 100,
      "table": "inet",
      "chain": "input",
      "description": "Allow SSH from admin network",
      "source": {
        "type": "object",
        "value": "admin_net"
      },
      "destination": {
        "type": "any",
        "value": ""
      },
      "service": {
        "type": "object",
        "value": "ssh"
      },
      "action": "accept"
    }
  ],
  "sets": []
}
```
