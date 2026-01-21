# Agent Configuration Management

This document describes how administrators can configure Edge Agents through configuration files and Control Plane settings.

## Overview

Agent configuration can be managed in two ways:
1. **Local Configuration File**: YAML file on the agent host (for agent-specific settings)
2. **Control Plane Configuration**: Settings pushed from Control Plane (for fleet-wide management)

Settings follow a precedence hierarchy: Control Plane settings override local configuration for most settings, except for agent-specific settings like hostname and Control Plane URL.

## Configuration File Location

### Default Locations

- **Linux**: `/etc/netcontrol/agent.yaml`
- **Systemd service**: Uses config file specified in service unit
- **Docker**: Mounted volume or environment variables

### Custom Location

Specify custom config file path:
```bash
netcontrol-agent -config /path/to/custom/agent.yaml
```

## Configuration File Format

### Complete Example

```yaml
# Agent Configuration File
# Version: 1.0

# Control Plane Connection
control_plane:
  url: "https://api.netcontrol.io"
  activation_token: "act_abc123..."  # Only needed for initial registration
  insecure_skip_verify: false
  timeout: 30  # HTTP request timeout in seconds

# Agent Identity
agent:
  hostname: "web-server-01"  # Auto-detected if not specified
  interface: "eth0"  # Primary network interface
  tags:
    environment: "production"
    role: "web-server"
    datacenter: "us-east-1"

# Polling Configuration
polling:
  interval: 60  # Policy polling interval (seconds, min: 30)
  timeout: 30  # HTTP request timeout (seconds)
  retry_attempts: 3  # Number of retries on failure
  retry_backoff: 2  # Exponential backoff multiplier

# nftables Configuration
nftables:
  table: "netcontrol"  # nftables table name
  chain_prefix: "netcontrol_"  # Prefix for chain names
  config_path: "/etc/nftables/netcontrol.conf"  # Generated config file path
  flush_existing: false  # Whether to flush existing rules on startup
  validate_before_apply: true  # Validate syntax before applying

# FQDN Resolution
fqdn:
  enabled: true  # Enable FQDN resolution
  default_ttl: 300  # Default resolution interval (seconds)
  min_interval: 60  # Minimum resolution interval (seconds)
  max_interval: 3600  # Maximum resolution interval (seconds)
  dns_timeout: 5  # DNS query timeout (seconds)
  max_ips_per_fqdn: 1000  # Maximum IPs per FQDN object
  enable_ipv4: true  # Resolve IPv4 addresses
  enable_ipv6: false  # Resolve IPv6 addresses
  reject_private_ips: false  # Reject private IPs from resolution
  dns_servers: []  # Custom DNS servers (empty = use system resolver)

# Security Settings
security:
  lockout_check: true  # Verify policy won't lock out agent
  ssh_port: 22  # SSH port to protect (for lockout check)
  allow_private_ips: false  # Allow private IPs in rules
  require_root: true  # Require root privileges
  drop_privileges: false  # Drop privileges after initialization

# Logging Configuration
logging:
  level: "info"  # Log level: debug, info, warn, error, critical
  format: "text"  # Log format: text, json
  file: "/var/log/netcontrol/agent.log"  # Log file path
  max_size: 100  # Maximum log file size (MB)
  max_backups: 5  # Number of log file backups
  max_age: 30  # Maximum age of log files (days)
  compress: true  # Compress old log files
  stdout: false  # Also log to stdout
  stderr: false  # Also log to stderr

# Backup Configuration
backup:
  enabled: true  # Enable automatic backups
  path: "/var/lib/netcontrol/backups"  # Backup directory
  retention: 3  # Number of backups to keep
  compress: true  # Compress backup files
  on_policy_change: true  # Backup before each policy change
  on_error: true  # Backup on error before rollback

# Performance Tuning
performance:
  max_concurrent_resolutions: 10  # Max concurrent FQDN resolutions
  policy_cache_ttl: 300  # Cache policy for this many seconds
  metrics_enabled: true  # Enable metrics collection
  metrics_port: 9090  # Metrics HTTP server port
  metrics_path: "/metrics"  # Metrics endpoint path

# Network Configuration
network:
  bind_interface: ""  # Bind to specific interface (empty = all)
  source_ip: ""  # Use specific source IP for connections
  proxy_url: ""  # HTTP proxy URL (optional)
  proxy_username: ""  # Proxy username (optional)
  proxy_password: ""  # Proxy password (optional)

# Feature Flags
features:
  fqdn_resolution: true  # Enable FQDN resolution
  nat_support: true  # Enable NAT rule support
  ipv6_support: true  # Enable IPv6 support
  custom_chains: true  # Allow custom chain names
  rule_logging: true  # Enable rule-level logging

# Advanced Settings
advanced:
  state_file: "/var/lib/netcontrol/state.json"  # Agent state file location
  pid_file: "/var/run/netcontrol-agent.pid"  # PID file location
  graceful_shutdown_timeout: 30  # Graceful shutdown timeout (seconds)
  health_check_interval: 60  # Health check interval (seconds)
  report_interval: 300  # Status report interval (seconds, 0 = on change only)
```

## Configuration Sections

### Control Plane Connection

```yaml
control_plane:
  url: "https://api.netcontrol.io"  # Control Plane URL
  activation_token: "act_..."  # One-time activation token (only for registration)
  insecure_skip_verify: false  # Skip TLS certificate verification (dev only)
  timeout: 30  # HTTP request timeout
```

**Notes**:
- `activation_token` is only needed for initial registration
- After registration, agent uses JWT tokens stored securely
- `insecure_skip_verify` should never be `true` in production

### Agent Identity

```yaml
agent:
  hostname: "web-server-01"  # Override system hostname
  interface: "eth0"  # Primary interface for lockout checks
  tags:  # Custom tags for organization/filtering
    environment: "production"
    role: "web-server"
```

**Notes**:
- `hostname` is auto-detected if not specified
- `tags` are sent to Control Plane for organization/filtering
- `interface` is used for lockout prevention checks

### Polling Configuration

```yaml
polling:
  interval: 60  # Seconds between policy checks (min: 30)
  timeout: 30  # HTTP request timeout
  retry_attempts: 3  # Retries on failure
  retry_backoff: 2  # Exponential backoff multiplier
```

**Notes**:
- Lower intervals = faster policy updates but more load
- Recommended: 60 seconds for production, 30 seconds for critical systems
- Control Plane can override `interval` via registration response

### nftables Configuration

```yaml
nftables:
  table: "netcontrol"  # nftables table name
  chain_prefix: "netcontrol_"  # Chain name prefix
  config_path: "/etc/nftables/netcontrol.conf"  # Generated config file
  flush_existing: false  # Flush existing rules on startup
  validate_before_apply: true  # Validate syntax before applying
```

**Notes**:
- `table` must be unique to avoid conflicts
- `flush_existing: true` clears all rules in table on startup
- `validate_before_apply` uses `nft -c` to check syntax

### FQDN Resolution

```yaml
fqdn:
  enabled: true
  default_ttl: 300  # Default resolution interval (5 minutes)
  min_interval: 60  # Minimum interval (1 minute)
  max_interval: 3600  # Maximum interval (1 hour)
  dns_timeout: 5  # DNS query timeout
  max_ips_per_fqdn: 1000  # Maximum IPs per FQDN object
  enable_ipv4: true
  enable_ipv6: false
  reject_private_ips: false
  dns_servers: []  # Custom DNS servers
```

**Notes**:
- `default_ttl` can be overridden per FQDN object in policy
- `dns_servers` empty = use system resolver (`/etc/resolv.conf`)
- `reject_private_ips` prevents private IPs from being added to sets

### Security Settings

```yaml
security:
  lockout_check: true  # Verify policy won't lock out agent
  ssh_port: 22  # SSH port to protect
  allow_private_ips: false  # Allow private IPs in rules
  require_root: true  # Require root privileges
  drop_privileges: false  # Drop privileges after init
```

**Notes**:
- `lockout_check` prevents applying policies that would block agent access
- `ssh_port` is checked during lockout validation
- `require_root` ensures agent has necessary privileges

### Logging Configuration

```yaml
logging:
  level: "info"  # debug, info, warn, error, critical
  format: "text"  # text or json
  file: "/var/log/netcontrol/agent.log"
  max_size: 100  # MB
  max_backups: 5
  max_age: 30  # days
  compress: true
  stdout: false
  stderr: false
```

**Notes**:
- `level: "debug"` provides verbose logging (use for troubleshooting)
- `format: "json"` enables structured logging for log aggregation
- Log rotation is automatic based on `max_size`, `max_backups`, `max_age`

### Backup Configuration

```yaml
backup:
  enabled: true
  path: "/var/lib/netcontrol/backups"
  retention: 3  # Number of backups to keep
  compress: true
  on_policy_change: true  # Backup before policy change
  on_error: true  # Backup on error before rollback
```

**Notes**:
- Backups are created automatically before policy changes
- Old backups are automatically cleaned up based on `retention`
- Backup files are named: `backup_YYYYMMDD_HHMMSS.nft`

## Control Plane Configuration Override

Some settings can be overridden by the Control Plane:

### Settings Overridden by Control Plane

- `polling.interval` - Can be set per agent or group
- `fqdn.default_ttl` - Can be set per FQDN object
- `logging.level` - Can be set remotely for troubleshooting

### Settings Never Overridden

- `control_plane.url` - Agent must know where to connect
- `agent.hostname` - Agent-specific
- `nftables.table` - Agent-specific
- `security.require_root` - Security setting

## Configuration Management via Control Plane

### Per-Agent Configuration

Admins can set agent-specific configuration via Control Plane API:

```http
PUT /api/organizations/{org_id}/agents/{agent_id}/config
Content-Type: application/json

{
  "polling_interval": 30,
  "log_level": "debug",
  "fqdn_default_ttl": 600
}
```

### Per-Group Configuration

Apply configuration to all agents in a group:

```http
PUT /api/organizations/{org_id}/groups/{group_id}/config
Content-Type: application/json

{
  "polling_interval": 60,
  "log_level": "info",
  "fqdn_default_ttl": 300
}
```

### Configuration Precedence

1. **Control Plane per-agent config** (highest priority)
2. **Control Plane per-group config**
3. **Local configuration file**
4. **Default values** (lowest priority)

## Configuration Examples

### Development/Testing

```yaml
control_plane:
  url: "http://localhost:8080"
  insecure_skip_verify: true

logging:
  level: "debug"
  format: "text"
  stdout: true

polling:
  interval: 30

fqdn:
  enabled: true
  default_ttl: 60
```

### Production (Minimal)

```yaml
control_plane:
  url: "https://api.netcontrol.io"

logging:
  level: "info"
  format: "json"
  file: "/var/log/netcontrol/agent.log"

polling:
  interval: 60

security:
  lockout_check: true
  require_root: true

backup:
  enabled: true
  retention: 7
```

### High-Performance (Many FQDNs)

```yaml
fqdn:
  enabled: true
  default_ttl: 600
  max_ips_per_fqdn: 5000
  dns_timeout: 3

performance:
  max_concurrent_resolutions: 50

polling:
  interval: 120  # Less frequent polling
```

### Security-Focused

```yaml
security:
  lockout_check: true
  allow_private_ips: false
  require_root: true
  drop_privileges: true

fqdn:
  reject_private_ips: true

logging:
  level: "warn"  # Less verbose logging
  format: "json"
```

## Configuration Validation

### On Startup

Agent validates configuration on startup:
- Required fields present
- Value ranges valid (e.g., `polling.interval >= 30`)
- File paths writable
- Network connectivity test

### Validation Errors

Invalid configuration causes agent to:
1. Log error with details
2. Exit with error code
3. Not start service

Example validation error:
```
ERROR: Invalid configuration: polling.interval must be >= 30, got 15
```

## Configuration Reload

### Hot Reload (SIGHUP)

Some settings can be reloaded without restart:

```bash
# Reload configuration
sudo kill -HUP $(cat /var/run/netcontrol-agent.pid)
```

**Reloadable Settings**:
- `logging.level`
- `logging.format`
- `polling.interval`
- `fqdn.default_ttl`

**Non-Reloadable Settings** (require restart):
- `control_plane.url`
- `nftables.table`
- `security.require_root`

### Full Restart

For non-reloadable settings:
```bash
sudo systemctl restart netcontrol-agent
```

## Configuration Templates

### Template Variables

Use environment variables in configuration:

```yaml
control_plane:
  url: "${NETCONTROL_URL}"
  activation_token: "${NETCONTROL_TOKEN}"

agent:
  hostname: "${HOSTNAME}"
```

### Environment Variable Substitution

Agent supports environment variable substitution:
- `${VAR}` - Required, fails if not set
- `${VAR:-default}` - Optional, uses default if not set
- `${VAR:?error}` - Required with custom error message

## Configuration Best Practices

### Security

1. **Never commit secrets**: Use environment variables or secret management
2. **Restrict file permissions**: `chmod 600 /etc/netcontrol/agent.yaml`
3. **Use secure storage**: Store tokens in keyring, not config file
4. **Validate on deployment**: Test configuration before production

### Performance

1. **Tune polling interval**: Balance responsiveness vs. load
2. **Limit FQDN resolution**: Set appropriate TTLs
3. **Configure log rotation**: Prevent disk space issues
4. **Enable metrics**: For monitoring and optimization

### Operations

1. **Use templates**: For consistent deployments
2. **Version control**: Track configuration changes
3. **Document overrides**: Note Control Plane overrides
4. **Monitor logs**: Watch for configuration errors

## Troubleshooting

### Configuration Not Applied

```bash
# Check configuration file syntax
netcontrol-agent -config /etc/netcontrol/agent.yaml -validate

# Check for errors in logs
sudo journalctl -u netcontrol-agent | grep -i config

# Verify file permissions
ls -la /etc/netcontrol/agent.yaml
```

### Configuration Override Issues

```bash
# Check Control Plane configuration
curl -H "Authorization: Bearer $TOKEN" \
  https://api.netcontrol.io/api/organizations/{org_id}/agents/{agent_id}/config

# Verify precedence
# Control Plane > Local Config > Defaults
```

### Common Issues

**Issue**: Agent ignores local config
- **Cause**: Control Plane override
- **Solution**: Check Control Plane agent configuration

**Issue**: Log level not changing
- **Cause**: Configuration not reloaded
- **Solution**: Send SIGHUP or restart service

**Issue**: FQDN resolution too frequent
- **Cause**: Low `fqdn.default_ttl`
- **Solution**: Increase TTL or set per FQDN object

## Configuration Schema

For programmatic validation, the configuration follows this JSON schema:

```json
{
  "$schema": "http://json-schema.org/draft-07/schema#",
  "type": "object",
  "properties": {
    "control_plane": { ... },
    "agent": { ... },
    "polling": { ... },
    "nftables": { ... },
    "fqdn": { ... },
    "security": { ... },
    "logging": { ... },
    "backup": { ... }
  },
  "required": ["control_plane"]
}
```

Full schema available at: `https://schema.netcontrol.io/agent-config-v1.json`
