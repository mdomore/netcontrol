# NetControl UI (Foundation)

This directory contains the initial UI foundation for NetControl, built with:

- React 19
- TypeScript
- Vite 7

## Quick start

```bash
cd ui
npm install
npm run dev
```

Remote access from another device (Control Plane host IP):

```bash
cd ui
VITE_NETCONTROL_API_BASE_URL=http://<control-plane-mgmt-ip>:8080 \
npm run dev -- --host 0.0.0.0 --port 5173
```

Build check:

```bash
npm run build
```

## Runtime environment

Create a `.env` file from `.env.example` when needed:

```bash
cp .env.example .env
```

Supported variables:

- `VITE_NETCONTROL_API_BASE_URL` (default: `http://127.0.0.1:8080`)
- `VITE_NETCONTROL_ORG_ID` (default: `00000000-0000-0000-0000-000000000001`)

## Current scope

The UI currently provides a working management interface:

- token login/session flow
- read-only pages (objects, rules, groups/agents, generated policy, diagnostics)
- CRUD flows for network objects, service objects, rules, and groups
- agent-to-group assignment workflow
- clear surfacing for lockout/conflict errors (`LOCKOUT_RISK_DETECTED`, reference conflicts)
- client-side audit/events timeline for auth/read/write actions
