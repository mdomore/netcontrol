# Deployment Guide

This document provides deployment instructions for NetControl Control Plane and Edge Agents.

## Overview

NetControl can be deployed in multiple configurations:
- **SaaS Mode**: Control Plane hosted in cloud, agents connect from client infrastructure
- **Hybrid Mode**: Control Plane in cloud, agents on-premise
- **On-Premise Mode**: Both Control Plane and agents in client infrastructure

## Prerequisites

### Control Plane

- **OS**: Linux (Ubuntu 20.04+, RHEL 8+, Debian 11+)
- **CPU**: 2+ cores
- **RAM**: 4GB minimum (8GB recommended)
- **Storage**: 50GB+ for database
- **Network**: HTTPS (port 443) accessible from agents
- **Database**: PostgreSQL 14+
- **Go**: 1.21+ (for building from source)

### Agent

- **OS**: Linux with nftables support (kernel 3.13+)
- **CPU**: 1+ core
- **RAM**: 512MB minimum
- **Storage**: 1GB for agent binary and configs
- **Network**: Outbound HTTPS (port 443) to Control Plane
- **Privileges**: Root or CAP_NET_ADMIN capability
- **nftables**: Version 0.9.0+

## Control Plane Deployment

### Option 1: Docker Deployment

```bash
# Pull image
docker pull netcontrol/controlplane:latest

# Run container
docker run -d \
  --name netcontrol-controlplane \
  -p 8080:8080 \
  -e NETCONTROL_DB_HOST=postgres \
  -e NETCONTROL_DB_NAME=netcontrol \
  -e NETCONTROL_DB_USER=netcontrol \
  -e NETCONTROL_DB_PASSWORD=secret \
  -e NETCONTROL_JWT_SECRET=your-secret-key \
  -v /etc/ssl/certs:/etc/ssl/certs:ro \
  netcontrol/controlplane:latest
```

### Option 2: Binary Deployment

```bash
# Download binary
wget https://github.com/netcontrol/controlplane/releases/latest/netcontrol-controlplane-linux-amd64
chmod +x netcontrol-controlplane-linux-amd64

# Create systemd service
sudo tee /etc/systemd/system/netcontrol-controlplane.service <<EOF
[Unit]
Description=NetControl Control Plane
After=network.target postgresql.service

[Service]
Type=simple
User=netcontrol
ExecStart=/usr/local/bin/netcontrol-controlplane
Environment=NETCONTROL_DB_HOST=localhost
Environment=NETCONTROL_DB_NAME=netcontrol
Environment=NETCONTROL_DB_USER=netcontrol
Environment=NETCONTROL_DB_PASSWORD=secret
Environment=NETCONTROL_JWT_SECRET=your-secret-key
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF

# Start service
sudo systemctl daemon-reload
sudo systemctl enable netcontrol-controlplane
sudo systemctl start netcontrol-controlplane
```

### Option 3: Kubernetes Deployment

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: netcontrol-controlplane
spec:
  replicas: 2
  selector:
    matchLabels:
      app: netcontrol-controlplane
  template:
    metadata:
      labels:
        app: netcontrol-controlplane
    spec:
      containers:
      - name: controlplane
        image: netcontrol/controlplane:latest
        ports:
        - containerPort: 8080
        env:
        - name: NETCONTROL_DB_HOST
          value: "postgres"
        - name: NETCONTROL_DB_NAME
          value: "netcontrol"
        - name: NETCONTROL_JWT_SECRET
          valueFrom:
            secretKeyRef:
              name: netcontrol-secrets
              key: jwt-secret
---
apiVersion: v1
kind: Service
metadata:
  name: netcontrol-controlplane
spec:
  selector:
    app: netcontrol-controlplane
  ports:
  - port: 443
    targetPort: 8080
  type: LoadBalancer
```

### Database Setup

```bash
# Create database
sudo -u postgres psql <<EOF
CREATE DATABASE netcontrol;
CREATE USER netcontrol WITH PASSWORD 'secret';
GRANT ALL PRIVILEGES ON DATABASE netcontrol TO netcontrol;
EOF

# Run migrations
netcontrol-controlplane migrate up
```

### TLS Configuration

```bash
# Generate self-signed certificate (development)
openssl req -x509 -newkey rsa:4096 -keyout key.pem -out cert.pem -days 365 -nodes

# Use Let's Encrypt (production)
certbot certonly --standalone -d api.netcontrol.io
```

## Agent Deployment

### Option 1: Binary Installation

```bash
# Download agent binary
wget https://github.com/netcontrol/agent/releases/latest/netcontrol-agent-linux-amd64
chmod +x netcontrol-agent-linux-amd64
sudo mv netcontrol-agent-linux-amd64 /usr/local/bin/netcontrol-agent

# Create configuration
sudo mkdir -p /etc/netcontrol
sudo tee /etc/netcontrol/agent.yaml <<EOF
control_plane:
  url: "https://api.netcontrol.io"
  activation_token: "act_abc123..."
agent:
  hostname: "$(hostname)"
logging:
  level: "info"
  file: "/var/log/netcontrol/agent.log"
EOF

# Create systemd service
sudo tee /etc/systemd/system/netcontrol-agent.service <<EOF
[Unit]
Description=NetControl Edge Agent
After=network.target

[Service]
Type=simple
ExecStart=/usr/local/bin/netcontrol-agent -config /etc/netcontrol/agent.yaml
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF

# Start service
sudo systemctl daemon-reload
sudo systemctl enable netcontrol-agent
sudo systemctl start netcontrol-agent
```

### Option 2: Package Installation (Future)

```bash
# Debian/Ubuntu
wget https://github.com/netcontrol/agent/releases/latest/netcontrol-agent_1.0.0_amd64.deb
sudo dpkg -i netcontrol-agent_1.0.0_amd64.deb
sudo systemctl start netcontrol-agent

# RHEL/CentOS
wget https://github.com/netcontrol/agent/releases/latest/netcontrol-agent-1.0.0-1.x86_64.rpm
sudo rpm -i netcontrol-agent-1.0.0-1.x86_64.rpm
sudo systemctl start netcontrol-agent
```

### Option 3: Docker Deployment

```bash
docker run -d \
  --name netcontrol-agent \
  --cap-add=NET_ADMIN \
  --network=host \
  -e NETCONTROL_CONTROL_PLANE_URL=https://api.netcontrol.io \
  -e NETCONTROL_ACTIVATION_TOKEN=act_abc123... \
  netcontrol/agent:latest
```

## Post-Deployment Verification

### Control Plane

```bash
# Check health
curl https://api.netcontrol.io/v1/health

# Expected response:
# {"status":"healthy","version":"1.0.0","timestamp":"2024-01-15T10:30:00Z"}
```

### Agent

```bash
# Check agent status
sudo systemctl status netcontrol-agent

# Check logs
sudo journalctl -u netcontrol-agent -f

# Verify registration
# Look for: "Agent registered successfully"
```

## Network Requirements

### Control Plane

**Inbound**:
- Port 443 (HTTPS) - API access
- Port 80 (HTTP) - Optional, for Let's Encrypt

**Outbound**:
- Port 5432 (PostgreSQL) - Database connection

### Agent

**Inbound**:
- None required (pull-based architecture)

**Outbound**:
- Port 443 (HTTPS) - Control Plane communication
- Port 53 (DNS) - FQDN resolution (if using FQDN objects)

## Firewall Rules

### Control Plane Firewall

```bash
# Allow HTTPS
sudo ufw allow 443/tcp

# Allow HTTP (for Let's Encrypt)
sudo ufw allow 80/tcp

# Allow PostgreSQL (if database on different host)
sudo ufw allow from <db-host> to any port 5432
```

### Agent Firewall

No inbound rules needed. Ensure outbound HTTPS is allowed:

```bash
# Verify outbound connectivity
curl -I https://api.netcontrol.io/v1/health
```

## High Availability

### Control Plane HA

**Load Balancer**:
- Deploy multiple Control Plane instances
- Use load balancer (nginx, HAProxy, cloud LB)
- Configure health checks

**Database HA**:
- Use PostgreSQL replication (streaming replication)
- Or managed database service (AWS RDS, Google Cloud SQL)

**Session Affinity**:
- Not required (stateless API)
- JWT tokens work across instances

### Agent HA

Agents are stateless and can be deployed on multiple servers:
- Each agent registers independently
- Agents can belong to same group
- Policies applied to all agents in group

## Monitoring

### Control Plane Metrics

Expose Prometheus metrics endpoint:
```
GET /metrics
```

Key metrics:
- `http_requests_total`
- `agent_registrations_total`
- `policy_applications_total`
- `database_connections_active`
- `api_errors_total`

### Agent Metrics

Agent logs include metrics:
- Policy application success/failure
- FQDN resolution statistics
- nftables operation timing

## Backup and Recovery

### Control Plane Backup

```bash
# Database backup
pg_dump -U netcontrol netcontrol > backup_$(date +%Y%m%d).sql

# Configuration backup
tar -czf config_backup_$(date +%Y%m%d).tar.gz /etc/netcontrol/
```

### Agent Backup

Agents automatically backup nftables configurations:
- Location: `/var/lib/netcontrol/backups/`
- Retention: Configurable (default: 3 backups)

## Troubleshooting

### Control Plane Issues

**Cannot connect to database**:
```bash
# Check database status
sudo systemctl status postgresql

# Test connection
psql -h localhost -U netcontrol -d netcontrol
```

**High memory usage**:
- Check connection pool size
- Review query performance
- Check for memory leaks

### Agent Issues

**Cannot reach Control Plane**:
```bash
# Test connectivity
curl -v https://api.netcontrol.io/v1/health

# Check DNS
nslookup api.netcontrol.io

# Check firewall
sudo iptables -L -n | grep 443
```

**Policy application fails**:
```bash
# Check nftables
sudo nft list ruleset

# Check agent logs
sudo journalctl -u netcontrol-agent -n 100

# Verify permissions
sudo -u root nft list ruleset
```

## Security Hardening

### Control Plane

1. **TLS**: Always use TLS in production
2. **Secrets**: Store secrets in environment variables or secret manager
3. **Database**: Use SSL connections, strong passwords
4. **Firewall**: Restrict database access
5. **Updates**: Keep software updated

### Agent

1. **Permissions**: Run with minimal privileges (CAP_NET_ADMIN only)
2. **Secrets**: Store tokens securely (keyring)
3. **Network**: Restrict outbound to Control Plane only
4. **Logs**: Secure log file permissions (0600)
5. **Updates**: Keep agent updated

## Upgrade Procedure

### Control Plane Upgrade

1. Backup database
2. Stop service
3. Deploy new binary
4. Run migrations (if needed)
5. Start service
6. Verify health

### Agent Upgrade

1. Stop agent
2. Backup configuration
3. Deploy new binary
4. Start agent
5. Verify registration

## Rollback Procedure

### Control Plane Rollback

1. Stop service
2. Restore previous binary
3. Restore database backup (if schema changed)
4. Start service
5. Verify functionality

### Agent Rollback

1. Stop agent
2. Restore previous binary
3. Start agent
4. Agent will use last known good policy
