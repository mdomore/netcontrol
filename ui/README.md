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

The UI currently provides a foundation screen and project structure for upcoming implementation steps:

- token login/session flow
- read-only pages (objects, rules, policy, diagnostics)
- CRUD pages for objects/rules
- lockout/conflict error surfacing
- audit/events view
