# Configuration Reference

This document defines all configuration options for NetControl components.

## Control Plane Configuration

### Environment Variables

```bash
# Server Configuration
NETCONTROL_LISTEN_ADDR=0.0.0.0:8080
NETCONTROL_TLS_ENABLED=true
NETCONTROL_TLS_CERT_PATH=/etc/ssl/certs/netcontrol.crt
NETCONTROL_TLS_KEY_PATH=/etc/ssl/private/netcontrol.key

# Database
NETCONTROL_DB_HOST=localhost
NETCONTROL_DB_PORT=5432
NETCONTROL_DB_NAME=netcontrol
NETCONTROL_DB_USER=netcontrol
NETCONTROL_DB_PASSWORD=secret
NETCONTROL_DB_SSL_MODE=require
NETCONTROL_DB_MAX_CONNECTIONS=100
NETCONTROL_DB_MAX_IDLE_CONNECTIONS=10

# JWT Authentication
NETCONTROL_JWT_SECRET=your-secret-key-here
NETCONTROL_JWT_ACCESS_EXPIRY=1h
NETCONTROL_JWT_REFRESH_EXPIRY=720h

# Rate Limiting
NETCONTROL_RATE_LIMIT_AGENT=60
NETCONTROL_RATE_LIMIT_API=100
NETCONTROL_RATE_LIMIT_REGISTRATION=5

# Logging
NETCONTROL_LOG_LEVEL=info
NETCONTROL_LOG_FORMAT=json
NETCONTROL_LOG_FILE=/var/log/netcontrol/controlplane.log

# Multi-Tenant
NETCONTROL_DEFAULT_MAX_AGENTS=10
NETCONTROL_DEFAULT_MAX_GROUPS=5

# Feature Flags
NETCONTROL_FEATURE_FQDN=true
NETCONTROL_FEATURE_NAT=true
```

### Configuration File (YAML)

```yaml
server:
  listen_addr: "0.0.0.0:8080"
  tls:
    enabled: true
    cert_path: "/etc/ssl/certs/netcontrol.crt"
    key_path: "/etc/ssl/private/netcontrol.key"
  
database:
  host: "localhost"
  port: 5432
  name: "netcontrol"
  user: "netcontrol"
  password: "secret"
  ssl_mode: "require"
  max_connections: 100
  max_idle_connections: 10
  
auth:
  jwt:
    secret: "your-secret-key-here"
    access_expiry: "1h"
    refresh_expiry: "720h"
  
rate_limiting:
  agent: 60
  api: 100
  registration: 5
  
logging:
  level: "info"
  format: "json"
  file: "/var/log/netcontrol/controlplane.log"
  
multi_tenant:
  default_max_agents: 10
  default_max_groups: 5
  
features:
  fqdn: true
  nat: true
```

## Agent Configuration

### Environment Variables

```bash
# Control Plane Connection
NETCONTROL_CONTROL_PLANE_URL=https://api.netcontrol.io
NETCONTROL_ACTIVATION_TOKEN=act_abc123...
NETCONTROL_INSECURE_SKIP_VERIFY=false

# Agent Identity
NETCONTROL_AGENT_HOSTNAME=web-server-01
NETCONTROL_AGENT_INTERFACE=eth0

# Polling
NETCONTROL_POLL_INTERVAL=60
NETCONTROL_POLL_TIMEOUT=30

# nftables
NETCONTROL_NFTABLES_TABLE=netcontrol
NETCONTROL_NFTABLES_CHAIN_PREFIX=netcontrol_
NETCONTROL_NFTABLES_CONFIG_PATH=/etc/nftables/netcontrol.conf

# FQDN Resolution
NETCONTROL_FQDN_ENABLED=true
NETCONTROL_FQDN_DEFAULT_TTL=300
NETCONTROL_FQDN_MIN_INTERVAL=60
NETCONTROL_FQDN_MAX_INTERVAL=3600
NETCONTROL_FQDN_DNS_TIMEOUT=5
NETCONTROL_FQDN_MAX_IPS=1000

# Security
NETCONTROL_ALLOW_PRIVATE_IPS=false
NETCONTROL_LOCKOUT_CHECK=true
NETCONTROL_SSH_PORT=22

# Logging
NETCONTROL_LOG_LEVEL=info
NETCONTROL_LOG_FORMAT=text
NETCONTROL_LOG_FILE=/var/log/netcontrol/agent.log

# Backup
NETCONTROL_BACKUP_ENABLED=true
NETCONTROL_BACKUP_RETENTION=3
NETCONTROL_BACKUP_PATH=/var/lib/netcontrol/backups
```

### Configuration File (YAML)

```yaml
control_plane:
  url: "https://api.netcontrol.io"
  activation_token: "act_abc123..."
  insecure_skip_verify: false
  
agent:
  hostname: "web-server-01"
  interface: "eth0"
  
polling:
  interval: 60
  timeout: 30
  
nftables:
  table: "netcontrol"
  chain_prefix: "netcontrol_"
  config_path: "/etc/nftables/netcontrol.conf"
  
fqdn:
  enabled: true
  default_ttl: 300
  min_interval: 60
  max_interval: 3600
  dns_timeout: 5
  max_ips: 1000
  
security:
  allow_private_ips: false
  lockout_check: true
  ssh_port: 22
  
logging:
  level: "info"
  format: "text"
  file: "/var/log/netcontrol/agent.log"
  
backup:
  enabled: true
  retention: 3
  path: "/var/lib/netcontrol/backups"
```

## Configuration Precedence

1. **Command-line flags** (highest priority)
2. **Environment variables**
3. **Configuration file**
4. **Default values** (lowest priority)

## Configuration Validation

### Control Plane

- Database connection tested on startup
- JWT secret must be at least 32 characters
- TLS certificates must be valid
- Rate limits must be positive integers

### Agent

- Control Plane URL must be valid HTTPS
- Activation token must be provided (or existing tokens)
- Poll interval must be >= 30 seconds
- nftables must be available on system
- Backup path must be writable

## Runtime Configuration Changes

### Control Plane

Most configuration requires restart:
- Database settings
- TLS certificates
- JWT secrets

Some settings can be reloaded:
- Rate limits (via API)
- Feature flags (via API)
- Log level (via signal)

### Agent

Most configuration requires restart:
- Control Plane URL
- Activation token
- nftables settings

Some settings can be reloaded:
- Poll interval (via signal SIGHUP)
- Log level (via signal SIGHUP)

## Secure Configuration Storage

### Secrets Management

**Control Plane**:
- JWT secrets: Environment variables or secret manager
- Database passwords: Environment variables or secret manager
- TLS private keys: File system with restricted permissions (0600)

**Agent**:
- Activation tokens: Environment variables or config file (0600)
- Access tokens: Encrypted keyring (libsecret/keychain)
- Refresh tokens: Encrypted keyring

### Configuration File Permissions

```bash
# Control Plane
chmod 600 /etc/netcontrol/controlplane.yaml
chown netcontrol:netcontrol /etc/netcontrol/controlplane.yaml

# Agent
chmod 600 /etc/netcontrol/agent.yaml
chown root:root /etc/netcontrol/agent.yaml
```

## Default Values

### Control Plane Defaults

| Setting | Default | Description |
|---------|---------|-------------|
| `listen_addr` | `0.0.0.0:8080` | HTTP server address |
| `tls_enabled` | `false` | Enable TLS |
| `db_max_connections` | `100` | Database connection pool size |
| `jwt_access_expiry` | `1h` | Access token lifetime |
| `jwt_refresh_expiry` | `720h` | Refresh token lifetime |
| `rate_limit_agent` | `60` | Requests per minute per agent |
| `rate_limit_api` | `100` | Requests per minute per user |
| `log_level` | `info` | Logging level |

### Agent Defaults

| Setting | Default | Description |
|---------|---------|-------------|
| `poll_interval` | `60` | Policy polling interval (seconds) |
| `poll_timeout` | `30` | HTTP request timeout (seconds) |
| `nftables_table` | `netcontrol` | nftables table name |
| `fqdn_default_ttl` | `300` | FQDN resolution interval (seconds) |
| `fqdn_min_interval` | `60` | Minimum resolution interval |
| `fqdn_max_interval` | `3600` | Maximum resolution interval |
| `fqdn_dns_timeout` | `5` | DNS query timeout (seconds) |
| `fqdn_max_ips` | `1000` | Maximum IPs per FQDN object |
| `backup_retention` | `3` | Number of backups to keep |
| `log_level` | `info` | Logging level |

## Configuration Examples

### Development

```yaml
# Control Plane (dev)
server:
  listen_addr: "127.0.0.1:8080"
  tls:
    enabled: false
database:
  ssl_mode: "disable"
logging:
  level: "debug"
```

```yaml
# Agent (dev)
control_plane:
  url: "http://localhost:8080"
  insecure_skip_verify: true
logging:
  level: "debug"
  format: "text"
```

### Production

```yaml
# Control Plane (prod)
server:
  listen_addr: "0.0.0.0:443"
  tls:
    enabled: true
    cert_path: "/etc/ssl/certs/netcontrol.crt"
    key_path: "/etc/ssl/private/netcontrol.key"
database:
  ssl_mode: "require"
logging:
  level: "info"
  format: "json"
```

```yaml
# Agent (prod)
control_plane:
  url: "https://api.netcontrol.io"
  insecure_skip_verify: false
logging:
  level: "info"
  format: "json"
security:
  lockout_check: true
backup:
  enabled: true
  retention: 7
```

## Configuration Migration

When upgrading:
1. Backup existing configuration
2. Review new configuration options
3. Update configuration file
4. Validate configuration
5. Test in staging
6. Deploy to production

## Troubleshooting

### Common Issues

**Agent cannot connect to Control Plane**:
- Check `NETCONTROL_CONTROL_PLANE_URL`
- Verify network connectivity
- Check TLS certificate validity

**Agent fails to apply policies**:
- Check nftables availability: `nft --version`
- Verify permissions: agent needs root or CAP_NET_ADMIN
- Check nftables table doesn't conflict

**FQDN resolution not working**:
- Check DNS resolver: `cat /etc/resolv.conf`
- Verify network connectivity
- Check FQDN object configuration

**High memory usage**:
- Reduce `fqdn_max_ips` for large FQDN objects
- Reduce `backup_retention`
- Check for memory leaks in logs
