# Policy Diff and Change Tracking

This document describes how NetControl tracks and visualizes changes between policy versions, enabling administrators to review what will change before deploying new rules.

## Overview

When administrators create or modify firewall rules, NetControl automatically generates a diff showing:
- What rules were added
- What rules were modified
- What rules were deleted
- What objects were changed

This diff is displayed in the UI before deployment and stored in the audit log for historical tracking.

## Diff Generation

### When Diffs Are Created

Diffs are automatically generated when:
1. **Creating new rules** for a group
2. **Modifying existing rules** (priority, source, destination, action, etc.)
3. **Deleting rules**
4. **Updating objects** (network objects, service objects, FQDN objects)
5. **Changing group membership** (agents added/removed from groups)

### Diff Structure

```json
{
  "policy_id": "pol-abc123",
  "previous_policy_id": "pol-xyz789",
  "organization_id": "uuid",
  "group_id": "uuid",
  "created_at": "ISO8601",
  "created_by": "user-uuid",
  "changes": {
    "rules": {
      "added": [
        {
          "id": "rule-new-1",
          "priority": 100,
          "description": "Allow SSH from admin network",
          "source": { "type": "object", "value": "admin_net" },
          "destination": { "type": "any", "value": "" },
          "service": { "type": "object", "value": "ssh" },
          "action": "accept"
        }
      ],
      "modified": [
        {
          "id": "rule-123",
          "changes": {
            "priority": { "old": 200, "new": 150 },
            "action": { "old": "drop", "new": "reject" }
          }
        }
      ],
      "deleted": [
        {
          "id": "rule-old-1",
          "priority": 50,
          "description": "Old rule description"
        }
      ]
    },
    "objects": {
      "network": {
        "added": [
          {
            "id": "new_network",
            "name": "New Network",
            "type": "network",
            "values": ["10.1.0.0/24"]
          }
        ],
        "modified": [
          {
            "id": "web_servers",
            "changes": {
              "values": {
                "old": ["10.0.1.10", "10.0.1.11"],
                "new": ["10.0.1.10", "10.0.1.11", "10.0.1.12"]
              }
            }
          }
        ],
        "deleted": [
          {
            "id": "old_network",
            "name": "Old Network"
          }
        ]
      },
      "service": {
        "added": [],
        "modified": [],
        "deleted": []
      },
      "fqdn": {
        "added": [],
        "modified": [],
        "deleted": []
      }
    },
    "groups": {
      "agents_added": ["agent-uuid-1", "agent-uuid-2"],
      "agents_removed": ["agent-uuid-3"]
    }
  },
  "summary": {
    "rules_added": 1,
    "rules_modified": 1,
    "rules_deleted": 1,
    "objects_changed": 2,
    "agents_affected": 3
  }
}
```

## API Endpoints

### Get Policy Diff

Get the diff for a policy before deployment.

**Endpoint**: `GET /api/organizations/{org_id}/groups/{group_id}/policies/{policy_id}/diff`

**Query Parameters**:
- `compare_with` (optional): Policy ID to compare with (default: current active policy)

**Response**: Diff JSON structure (see above)

**Status Codes**:
- `200 OK`: Diff returned
- `404 Not Found`: Policy or group not found

### Preview Policy Changes

Preview changes that would be made by a policy update.

**Endpoint**: `POST /api/organizations/{org_id}/groups/{group_id}/rules/preview`

**Request Body**:
```json
{
  "rules": [
    {
      "priority": 100,
      "description": "New rule",
      "source": { "type": "object", "value": "admin_net" },
      "action": "accept"
    }
  ]
}
```

**Response**: Diff JSON showing what would change

**Status Codes**:
- `200 OK`: Preview diff returned
- `400 Bad Request`: Invalid policy data

### Get Change History

Get history of all changes to a group's policies.

**Endpoint**: `GET /api/organizations/{org_id}/groups/{group_id}/changes`

**Query Parameters**:
- `limit` (optional): Number of changes to return (default: 50)
- `since` (optional): ISO8601 timestamp to get changes since

**Response**:
```json
{
  "changes": [
    {
      "policy_id": "pol-abc123",
      "previous_policy_id": "pol-xyz789",
      "created_at": "ISO8601",
      "created_by": {
        "id": "user-uuid",
        "name": "John Doe",
        "email": "john@example.com"
      },
      "summary": {
        "rules_added": 2,
        "rules_modified": 1,
        "rules_deleted": 0
      },
      "confirmed": true,
      "confirmed_at": "ISO8601"
    }
  ],
  "total": 150
}
```

## UI Display

### Diff Visualization

The UI displays diffs in a clear, readable format:

#### Rules Section

```
Rules Changes:
  + Added: Allow SSH from admin network (priority: 100)
    Source: admin_net
    Destination: any
    Service: ssh
    Action: accept
    
  ~ Modified: Web server access rule (priority: 150)
    Priority: 200 → 150
    Action: drop → reject
    
  - Deleted: Old firewall rule (priority: 50)
```

#### Objects Section

```
Network Objects:
  + Added: New Network (10.1.0.0/24)
  
  ~ Modified: Web Servers
    IPs: +10.0.1.12 (now: 10.0.1.10, 10.0.1.11, 10.0.1.12)
    
  - Deleted: Old Network
```

#### Summary

```
Summary:
  • 1 rule added
  • 1 rule modified
  • 1 rule deleted
  • 2 objects changed
  • 3 agents affected
```

### Color Coding

- **Green (+ Added)**: New rules/objects being added
- **Yellow (~ Modified)**: Existing rules/objects being changed
- **Red (- Deleted)**: Rules/objects being removed
- **Blue (Info)**: Metadata changes (descriptions, priorities)

### Interactive Features

1. **Expand/Collapse**: Show full details or summary
2. **Side-by-Side**: Compare old vs new values
3. **Highlight Changes**: Visual highlighting of modified fields
4. **Impact Analysis**: Show which agents will be affected
5. **Validation Warnings**: Highlight potential issues (lockout risks, conflicts)

## Integration with Deployment

### Pre-Deployment

1. Admin creates/modifies rules
2. System generates diff automatically
3. UI displays diff for review
4. Admin reviews changes
5. Admin confirms deployment (with optional confirmation requirement)

### Post-Deployment

1. Diff is stored in audit log
2. UI shows "Recently Deployed" with diff
3. If confirmation required, diff shows "Awaiting Confirmation"
4. On confirmation, diff is marked as confirmed
5. On rollback, diff shows what was rolled back

## Database Schema

### Policy Diffs Table

```sql
CREATE TABLE policy_diffs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    policy_id TEXT NOT NULL,
    previous_policy_id TEXT,
    group_id UUID NOT NULL REFERENCES agent_groups(id) ON DELETE CASCADE,
    diff_data JSONB NOT NULL, -- Full diff structure
    summary JSONB NOT NULL, -- Summary statistics
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    created_by UUID REFERENCES users(id),
    confirmed BOOLEAN DEFAULT false,
    confirmed_at TIMESTAMP,
    confirmed_by UUID REFERENCES users(id),
    rolled_back BOOLEAN DEFAULT false,
    rolled_back_at TIMESTAMP,
    rolled_back_by UUID REFERENCES users(id),
    
    INDEX idx_policy_diffs_org ON policy_diffs(organization_id);
    INDEX idx_policy_diffs_group ON policy_diffs(group_id);
    INDEX idx_policy_diffs_policy ON policy_diffs(policy_id);
    INDEX idx_policy_diffs_created ON policy_diffs(created_at);
);
```

## Change Tracking

### What Gets Tracked

- **Rule Changes**: All rule modifications (priority, source, destination, service, action, etc.)
- **Object Changes**: Network/service/FQDN object modifications
- **Group Changes**: Agent membership changes
- **Metadata**: Who made the change, when, why (comments)

### Change History

Change history is preserved for:
- **Audit compliance**: 7 years retention
- **Rollback reference**: Previous policies available
- **Troubleshooting**: See what changed and when
- **Reporting**: Track policy evolution over time

### Change Attribution

Each change is attributed to:
- **User**: Who made the change
- **Timestamp**: When the change was made
- **IP Address**: Where the change came from
- **User Agent**: What client was used
- **Comment**: Optional reason for the change

## Best Practices

### Review Before Deploy

1. Always review diff before deploying
2. Check impact analysis (which agents affected)
3. Verify no unintended changes
4. Look for validation warnings
5. Consider using confirmation for major changes

### Use Comments

When creating changes, add comments explaining:
- Why the change is needed
- What problem it solves
- Any special considerations

### Regular Audits

1. Review change history regularly
2. Identify patterns or issues
3. Verify changes match intentions
4. Check for unauthorized modifications

## Export and Reporting

### Export Diff

Diffs can be exported as:
- **JSON**: Machine-readable format
- **Markdown**: Human-readable format
- **PDF**: For documentation/audit

### Reporting

Generate reports on:
- Changes per time period
- Most active administrators
- Most changed rules/objects
- Rollback frequency
- Confirmation vs immediate deployments
