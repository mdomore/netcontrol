export interface APIError {
  error: {
    code: string
    message: string
    details?: Record<string, unknown>
  }
  timestamp: string
  request_id: string
}

export interface PagelessListResponse<T> {
  items: T[]
}

export interface ObjectRef {
  type: string
  value: string
}

export interface NetworkObject {
  id: string
  name: string
  type: string
  values: string[]
  description?: string
}

export interface ServiceObject {
  id: string
  name: string
  protocol: string
  ports: string[]
  description?: string
}

export interface Rule {
  id: string
  priority: number
  table: string
  chain: string
  description?: string
  source: ObjectRef
  destination: ObjectRef
  service: ObjectRef
  action: string
}

export interface ValidationIssue {
  code: string
  message: string
  severity: string
  field?: string
}

export interface ValidationSummary {
  valid: boolean
  errors: ValidationIssue[]
  warnings: ValidationIssue[]
  timestamp: string
}

export interface Policy {
  policy_id: string
  organization_id: string
  agent_id: string
  version: string
  timestamp: string
  objects: {
    network: NetworkObject[]
    service: ServiceObject[]
    fqdn: unknown[]
  }
  rules: Rule[]
}

export interface PolicyDryRunResponse {
  dry_run: boolean
  organization_id: string
  agent_id: string
  policy_id: string
  policy_checksum: string
  would_apply: boolean
  validation: ValidationSummary
  report: {
    status: string
    metrics: {
      rules_applied: number
      rules_failed: number
      execution_time_ms: number
    }
  }
  policy?: Policy
  timestamp: string
}

export interface PolicyDiagnosticsResponse {
  timestamp: string
  organization_id: string
  agent_id: string
  inputs: {
    network_objects: NetworkObject[]
    service_objects: ServiceObject[]
    rules: Rule[]
  }
  inline: {
    service_objects: ServiceObject[]
    rules: Rule[]
  }
  merge: {
    skipped_service_object_ids: string[]
    final_service_objects: ServiceObject[]
    final_rules: Rule[]
  }
  policy: Policy
  validation: ValidationSummary
  load_warnings?: string[]
}
