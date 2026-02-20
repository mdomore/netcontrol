# NetControl UI Foundation Plan (Priority 4)

## Selected stack

- React 19
- TypeScript
- Vite 7

Why:
- Fast local iteration for POC (`npm run dev`)
- Strong typing for API payload/error handling
- Simple build output for VM-based deployment tests

## Initial project structure

```
ui/
  src/
    app/           # runtime config and app bootstrap
    features/
      objects/     # network/service object views & forms
      rules/       # firewall rule views & forms
      policy/      # generated policy views
      diagnostics/ # diagnostics + dry-run views
      audit/       # management audit/event views
    lib/           # shared HTTP and utilities
    types/         # shared frontend types for API payloads
```

## Environment variables

- `VITE_NETCONTROL_API_BASE_URL` (default: `http://127.0.0.1:8080`)
- `VITE_NETCONTROL_ORG_ID` (default: `00000000-0000-0000-0000-000000000001`)

## Next UI implementation sequence

1. Token login/session storage and request auth injection
2. Read-only pages for objects/rules/policy/diagnostics
3. CRUD forms and optimistic refresh flows
4. Conflict/lockout error UX (`CONFLICT`, `LOCKOUT_RISK_DETECTED`)
5. Audit/event timeline page
