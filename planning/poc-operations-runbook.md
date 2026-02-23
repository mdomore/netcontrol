# NetControl POC Operations Runbook

This runbook is the quick reference for day-to-day POC testing: startup, reconnect behavior, and common recovery actions.

## 1) Known-good startup sequence

## Control Plane (persistent DB)

```bash
sudo NETCONTROL_DB_PATH=/var/lib/netcontrol/controlplane.db \
NETCONTROL_SSH_ALLOW_CIDRS=192.168.1.0/24 \
NETCONTROL_API_ALLOW_CIDRS=192.168.1.0/24 \
NETCONTROL_SSH_PORT=22 \
NETCONTROL_CONTROL_PLANE_API_PORT=8080 \
NETCONTROL_ACTIVATION_TOKENS=act_client_vm1_20260223,act_client_vm2_20260223 \
NETCONTROL_ACTIVATION_TOKEN_GROUPS=act_client_vm1_20260223=default,act_client_vm2_20260223=elb \
NETCONTROL_MANAGEMENT_API_TOKENS=netcontrol-dev-token \
go run ./cmd/controlplane
```

Health check:

```bash
curl -s http://127.0.0.1:8080/health
```

## Agent (first registration for a host)

Use a token that has not been consumed yet.

```bash
sudo NETCONTROL_CONTROL_PLANE_URL=http://192.168.1.46:8080 \
NETCONTROL_ACTIVATION_TOKEN=act_client_vm2_20260223 \
NETCONTROL_NFT_MODE=apply \
NETCONTROL_STATE_FILE=/var/lib/netcontrol/agent-state.json \
go run ./cmd/agent -once=true
```

Then start normal polling mode:

```bash
sudo NETCONTROL_CONTROL_PLANE_URL=http://192.168.1.46:8080 \
NETCONTROL_ACTIVATION_TOKEN=act_client_vm2_20260223 \
NETCONTROL_NFT_MODE=apply \
NETCONTROL_STATE_FILE=/var/lib/netcontrol/agent-state.json \
go run ./cmd/agent
```

## UI on Control Plane management IP (remote device access)

Run UI on the Control Plane host and bind to all interfaces:

```bash
cd ui
npm install
VITE_NETCONTROL_API_BASE_URL=http://192.168.1.46:8080 \
VITE_NETCONTROL_ORG_ID=00000000-0000-0000-0000-000000000001 \
npm run dev -- --host 0.0.0.0 --port 5173
```

From a distant device on the same reachable network, open:

```text
http://192.168.1.46:5173
```

UI login values:
- API base URL: `http://192.168.1.46:8080`
- Org ID: `00000000-0000-0000-0000-000000000001`
- Token: your management API token (default `netcontrol-dev-token`)

Required open ports:
- TCP/8080 (Control Plane API)
- TCP/5173 (Vite UI dev server)

---

## 2) How registration/reconnect works

1. Agent starts and tries to load `NETCONTROL_STATE_FILE`.
2. If state exists, agent uses saved `access_token` + `refresh_token`.
3. Poll (`/v1/config/pull`) runs continuously.
4. If pull returns `401`, agent tries `/v1/auth/refresh`.
5. If refresh fails (expired/invalid) or agent is unknown, agent tries full re-registration (`/v1/auth/register`) using `NETCONTROL_ACTIVATION_TOKEN`.
6. On success, new tokens are saved back to `NETCONTROL_STATE_FILE`.

Important:
- activation tokens are single-use and stored in SQLite
- activation tokens can optionally bootstrap agent group assignment via `NETCONTROL_ACTIVATION_TOKEN_GROUPS`
- refresh/access JWT lifetime is finite (defaults: access 1h, refresh 24h)
- if host already exists, registration returns `409 CONFLICT`

---

## 3) Recovery matrix

## Error: `refresh token validation failed ... token is expired`

Meaning: saved refresh token is stale.

Fix:
1. Use a new activation token on Control Plane startup.
2. Move old state file on agent.
3. Re-register agent once.

```bash
sudo mv /var/lib/netcontrol/agent-state.json /var/lib/netcontrol/agent-state.json.bak.$(date +%s)
```

Then run agent once with a fresh activation token.

## Error: `invalid or already used activation token`

Meaning: token already consumed or never seeded in current DB.

Fix:
1. Restart Control Plane with a new value in `NETCONTROL_ACTIVATION_TOKENS`.
2. Use that new token in `NETCONTROL_ACTIVATION_TOKEN` on agent.

Check token inventory:

```bash
sudo sqlite3 /var/lib/netcontrol/controlplane.db \
"SELECT token, used, updated_at FROM activation_tokens ORDER BY updated_at DESC;"
```

## Error: `409 CONFLICT agent already registered`

Meaning: agent hostname already exists in `agents` table.

Fix:
1. Delete old row for that hostname.
2. Use a fresh activation token (new string) for next registration.

```bash
sudo sqlite3 /var/lib/netcontrol/controlplane.db \
"DELETE FROM agents WHERE hostname='netcontrol-client';"
```

## Error: `AGENT_NOT_FOUND`

Meaning: token subject agent ID is not in current DB.
Usually caused by:
- wrong/empty/new DB file path
- DB reset

Fix:
1. Verify Control Plane uses expected `NETCONTROL_DB_PATH`.
2. Reset agent state file.
3. Re-register with a fresh activation token.

## Error: management UI/API returns `401` or `403`

- `401`: token missing/invalid
- `403`: read-only token used for write method

Fix:
- use token from `NETCONTROL_MANAGEMENT_API_TOKENS` for writes
- use token from `NETCONTROL_MANAGEMENT_API_READONLY_TOKENS` for read-only calls

---

## 4) Useful DB inspection commands

Show registered agents:

```bash
sudo sqlite3 /var/lib/netcontrol/controlplane.db \
"SELECT id, hostname, organization_id, last_seen_at FROM agents ORDER BY last_seen_at DESC;"
```

Show activation token state:

```bash
sudo sqlite3 /var/lib/netcontrol/controlplane.db \
"SELECT token, used, created_at, updated_at FROM activation_tokens ORDER BY created_at DESC;"
```

Show agent groups:

```bash
sudo sqlite3 /var/lib/netcontrol/controlplane.db \
"SELECT id, organization_id, name, description FROM agent_groups ORDER BY name ASC;"
```

Show agent-group memberships:

```bash
sudo sqlite3 /var/lib/netcontrol/controlplane.db \
"SELECT organization_id, agent_id, group_id FROM agent_group_memberships ORDER BY agent_id, group_id;"
```

---

## 5) Group-targeted rule workflow (quick reference)

Create a group:

```bash
curl -s -X POST "http://127.0.0.1:8080/api/organizations/00000000-0000-0000-0000-000000000001/groups" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer netcontrol-dev-token" \
  -d '{"name":"elb","description":"load balancer agents"}'
```

Assign agent to group:

```bash
curl -s -X POST "http://127.0.0.1:8080/api/organizations/00000000-0000-0000-0000-000000000001/agents/<agent_id>/groups" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer netcontrol-dev-token" \
  -d '{"group_id":"<group_id>"}'
```

Create a group-scoped rule:

```bash
curl -s -X POST "http://127.0.0.1:8080/api/organizations/00000000-0000-0000-0000-000000000001/rules" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer netcontrol-dev-token" \
  -d '{"priority":220,"table":"inet","chain":"input","target_scope":"group","target_ref":"<group_id>","source":{"type":"network","value":"192.168.1.0/24"},"destination":{"type":"any","value":""},"service":{"type":"object","value":"svc_ssh"},"action":"accept","description":"group-scoped rule"}'
```

---

## 6) Behavior note for test planning

Current registration flow consumes activation token before duplicate-hostname conflict check.  
If registration then fails with `409 CONFLICT`, that activation token may already be consumed.  
Use a new token value for the next retry.
