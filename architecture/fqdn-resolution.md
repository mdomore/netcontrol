# FQDN Resolution and Dynamic Sets

This document defines how NetControl handles Fully Qualified Domain Names (FQDNs) for dynamic firewall rules.

## Overview

NetControl supports FQDN-based firewall rules by periodically resolving domain names and updating nftables sets dynamically. This allows firewall rules to adapt automatically when DNS records change, without requiring manual intervention or policy updates.

## Architecture

### Control Plane Role

The Control Plane defines FQDN objects in the policy configuration. These objects are sent to agents as part of the standard policy payload. The Control Plane does **not** perform DNS resolution; this is handled entirely by the agent.

### Agent Role

The agent is responsible for:
1. Receiving FQDN object definitions from the Control Plane
2. Periodically resolving FQDNs to IP addresses
3. Detecting changes in resolved IPs
4. Updating nftables sets with new IP addresses
5. Logging changes and reporting to the Control Plane

## FQDN Object Definition

FQDN objects are defined in the policy payload under `objects.fqdn`:

```json
{
  "objects": {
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
  }
}
```

### Field Definitions

- **id**: Unique identifier (e.g., "cdn_servers")
- **name**: Human-readable name
- **domains**: Array of FQDNs to resolve (e.g., ["cdn.example.com", "api.example.com"])
- **resolve_ipv4**: Whether to resolve IPv4 addresses (default: true)
- **resolve_ipv6**: Whether to resolve IPv6 addresses (default: false)
- **ttl_seconds**: Minimum time between resolution attempts (default: 300)
- **description**: Optional description

## Resolution Process

### Initial Resolution

When an agent receives a policy containing FQDN objects:

1. Extract all FQDN objects from the policy
2. For each FQDN object:
   - Perform DNS resolution (A records for IPv4, AAAA for IPv6)
   - Store resolved IPs in memory
   - Create or update corresponding nftables set
3. Apply resolved IPs to nftables sets referenced in rules

### Periodic Resolution

Agents maintain a background resolution loop:

1. **Resolution Interval**: Check each FQDN object every `ttl_seconds` (minimum 60 seconds)
2. **DNS Query**: Perform DNS lookup for all domains in the FQDN object
3. **Change Detection**: Compare resolved IPs with previously stored IPs
4. **Update Logic**:
   - If IPs changed: Update nftables set, log change, report to Control Plane
   - If resolution failed: Keep existing IPs, log warning, retry with exponential backoff
   - If no change: Skip update (no nftables operation needed)

### Resolution Failure Handling

**Temporary Failures** (DNS timeout, network error):
- Keep existing IPs in nftables set
- Log warning
- Retry with exponential backoff (60s, 120s, 240s, 300s max)
- Report failure to Control Plane in status report

**Permanent Failures** (NXDOMAIN, invalid domain):
- Log error
- Report to Control Plane
- Keep existing IPs (don't clear the set)
- Continue periodic retries (with longer intervals)

**DNS Server Unavailable**:
- Use system DNS resolver fallback
- Log warning
- Continue with existing IPs

## nftables Set Integration

FQDN objects map to nftables sets for efficient matching:

### Set Naming Convention

Sets are named using the pattern: `netcontrol_fqdn_<object_id>`

Example: FQDN object with `id: "cdn_servers"` creates set `netcontrol_fqdn_cdn_servers`

### Set Structure

```nft
table inet netcontrol {
    set netcontrol_fqdn_cdn_servers {
        type ipv4_addr
        flags interval
        elements = { 192.0.2.10, 192.0.2.11, 198.51.100.5 }
    }
}
```

### Rule Usage

FQDN objects are referenced in rules like regular network objects:

```json
{
  "source": {
    "type": "object",
    "value": "cdn_servers"
  }
}
```

The agent resolves the object reference:
- If object type is `fqdn`: Use the dynamically updated set
- If object type is `network`: Use static IP addresses

## State Management

### Agent State

The agent maintains FQDN resolution state:

```go
type FQDNState struct {
    ObjectID      string
    Domains       []string
    ResolvedIPs   []string
    LastResolved  time.Time
    NextResolve   time.Time
    FailureCount  int
    LastError     error
}
```

### State Transitions

1. **Initial**: FQDN object received → Start resolution loop
2. **Resolving**: DNS query in progress
3. **Resolved**: IPs obtained, set updated
4. **Failed**: Resolution failed, retry scheduled
5. **Stale**: No resolution for > 24 hours (alert condition)

## Change Detection and Reporting

### Change Detection Algorithm

```go
func detectChanges(oldIPs, newIPs []string) (added, removed []string) {
    oldSet := make(map[string]bool)
    for _, ip := range oldIPs {
        oldSet[ip] = true
    }
    
    for _, ip := range newIPs {
        if !oldSet[ip] {
            added = append(added, ip)
        }
        delete(oldSet, ip)
    }
    
    for ip := range oldSet {
        removed = append(removed, ip)
    }
    
    return added, removed
}
```

### Change Reporting

When IPs change, the agent:

1. **Logs locally**:
   ```
   INFO: FQDN object 'cdn_servers' updated: +192.0.2.12, -192.0.2.10
   ```

2. **Reports to Control Plane** (in status report):
   ```json
   {
     "fqdn_updates": [
       {
         "object_id": "cdn_servers",
         "timestamp": "2024-01-15T10:30:00Z",
         "added": ["192.0.2.12"],
         "removed": ["192.0.2.10"],
         "current_count": 3
       }
     ]
   }
   ```

3. **Updates nftables set**:
   ```bash
   nft add element inet netcontrol netcontrol_fqdn_cdn_servers { 192.0.2.12 }
   nft delete element inet netcontrol netcontrol_fqdn_cdn_servers { 192.0.2.10 }
   ```

## Performance Considerations

### Resolution Frequency

- **Minimum interval**: 60 seconds (to avoid DNS abuse)
- **Default TTL**: 300 seconds (5 minutes)
- **Maximum interval**: 3600 seconds (1 hour) for failed resolutions

### Concurrent Resolution

- Agents resolve multiple FQDNs concurrently (goroutine per FQDN object)
- DNS queries use system resolver with timeout (5 seconds default)
- Failed queries don't block other FQDN resolutions

### nftables Set Updates

- Set updates are atomic operations
- Multiple IP changes are batched into single `nft` command when possible
- Set size limits: Maximum 65536 elements per set (nftables limit)

## Security Considerations

### DNS Spoofing Protection

- Agents use system DNS resolver (respects `/etc/resolv.conf`)
- DNS over TLS (DoT) or DNS over HTTPS (DoH) can be configured at OS level
- Agents don't perform DNSSEC validation (relies on system resolver)

### IP Validation

Before adding IPs to nftables sets:
- Validate IP format (IPv4/IPv6)
- Reject private/internal IPs if configured (security policy)
- Limit maximum IPs per FQDN object (configurable, default: 1000)

### Rate Limiting

- Maximum 10 DNS queries per second per agent
- Exponential backoff on failures
- Circuit breaker pattern for persistent failures

## Configuration

### Agent Configuration

```yaml
fqdn:
  default_ttl_seconds: 300
  min_resolution_interval: 60
  max_resolution_interval: 3600
  dns_timeout_seconds: 5
  max_ips_per_fqdn: 1000
  enable_ipv6: false
  reject_private_ips: false
```

### Control Plane Policy

FQDN objects are defined per organization and can be:
- Created via Management API
- Referenced in firewall rules
- Viewed in dashboard with current resolved IPs

## Monitoring and Observability

### Metrics

Agents expose metrics for FQDN resolution:
- `fqdn_resolutions_total`: Total DNS queries
- `fqdn_resolutions_success`: Successful resolutions
- `fqdn_resolutions_failed`: Failed resolutions
- `fqdn_ip_changes_total`: Number of IP changes detected
- `fqdn_set_size`: Current number of IPs per FQDN object

### Logging

Log levels for FQDN operations:
- **DEBUG**: Individual DNS queries, set updates
- **INFO**: IP changes, successful resolutions
- **WARN**: Resolution failures, retries
- **ERROR**: Persistent failures, invalid configurations

## Example Workflow

1. **Policy Received**:
   ```json
   {
     "objects": {
       "fqdn": [{
         "id": "api_servers",
         "domains": ["api.example.com"],
         "ttl_seconds": 300
       }]
     },
     "rules": [{
       "source": {"type": "object", "value": "api_servers"},
       "action": "accept"
     }]
   }
   ```

2. **Initial Resolution**:
   - Agent resolves `api.example.com` → `192.0.2.10, 192.0.2.11`
   - Creates nftables set: `netcontrol_fqdn_api_servers`
   - Applies rule referencing the set

3. **Periodic Check** (5 minutes later):
   - Resolves again → `192.0.2.10, 192.0.2.12` (IP changed)
   - Detects change: removed `192.0.2.11`, added `192.0.2.12`
   - Updates nftables set
   - Logs: `INFO: FQDN 'api_servers' updated: +192.0.2.12, -192.0.2.11`
   - Reports to Control Plane

4. **Control Plane Dashboard**:
   - Shows current resolved IPs for `api_servers`
   - Displays change history
   - Alerts if resolution fails for > 1 hour
