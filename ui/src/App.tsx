import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  type Dispatch,
  type ReactNode,
  type SetStateAction,
} from 'react'
import './App.css'
import { appConfig } from './app/config'
import { ApiRequestError, apiRequest } from './lib/api'
import type {
  AgentGroup,
  ManagedAgent,
  NetworkObject,
  PagelessListResponse,
  PolicyDiagnosticsResponse,
  PolicyDryRunResponse,
  Rule,
  ServiceObject,
} from './types/netcontrol'

interface UIAuthSession {
  apiBaseUrl: string
  organizationId: string
  token: string
}

interface LoginFormState {
  apiBaseUrl: string
  organizationId: string
  token: string
}

type ActiveView = 'objects' | 'rules' | 'groups' | 'policy' | 'diagnostics' | 'audit'
type ObjectsScope = 'network' | 'service'

interface NetworkFormState {
  id: string | null
  name: string
  type: 'host' | 'network' | 'range'
  valuesText: string
  description: string
}

interface ServiceFormState {
  id: string | null
  name: string
  protocol: 'tcp' | 'udp' | 'icmp' | 'all'
  portsText: string
  description: string
}

interface RuleFormState {
  id: string | null
  priority: string
  table: string
  chain: string
  sourceType: string
  sourceValue: string
  destinationType: string
  destinationValue: string
  serviceType: string
  serviceValue: string
  targetScope: 'all' | 'group' | 'agent'
  targetRef: string
  action: string
  description: string
}

interface GroupFormState {
  id: string | null
  name: string
  description: string
}

interface UIErrorState {
  code: string
  message: string
  details?: Record<string, unknown>
}

interface AuditEvent {
  id: string
  timestamp: string
  category: 'auth' | 'read' | 'write'
  action: string
  status: 'success' | 'error' | 'info'
  message: string
  code?: string
}

type ModalState =
  | { kind: 'network-form'; mode: 'create' | 'edit' }
  | { kind: 'service-form'; mode: 'create' | 'edit' }
  | { kind: 'rule-form'; mode: 'create' | 'edit' }
  | { kind: 'group-form'; mode: 'create' | 'edit' }
  | { kind: 'assign-agent-groups' }
  | { kind: 'confirm-delete'; entity: 'network' | 'service' | 'rule' | 'group'; id: string; label: string }
  | null

const storageKey = 'netcontrol-ui-session'
const auditStorageKey = 'netcontrol-ui-audit-events'
const defaultRuleFormState: RuleFormState = {
  id: null,
  priority: '200',
  table: 'inet',
  chain: 'input',
  sourceType: 'any',
  sourceValue: '',
  destinationType: 'any',
  destinationValue: '',
  serviceType: 'object',
  serviceValue: 'svc_ssh',
  targetScope: 'all',
  targetRef: '',
  action: 'accept',
  description: '',
}

function App() {
  const [session, setSession] = useStateStoredSession()
  const [loginForm, setLoginForm] = useState<LoginFormState>({
    apiBaseUrl: session?.apiBaseUrl ?? appConfig.apiBaseUrl,
    organizationId: session?.organizationId ?? appConfig.organizationId,
    token: session?.token ?? '',
  })
  const [isLoggingIn, setIsLoggingIn] = useState(false)
  const [loginError, setLoginError] = useState<string | null>(null)

  const [activeView, setActiveView] = useState<ActiveView>('objects')
  const [objectsScope, setObjectsScope] = useState<ObjectsScope>('network')
  const [modalState, setModalState] = useState<ModalState>(null)
  const [viewFilter, setViewFilter] = useState('')

  const [networkObjects, setNetworkObjects] = useState<NetworkObject[]>([])
  const [serviceObjects, setServiceObjects] = useState<ServiceObject[]>([])
  const [rules, setRules] = useState<Rule[]>([])
  const [groups, setGroups] = useState<AgentGroup[]>([])
  const [agents, setAgents] = useState<ManagedAgent[]>([])
  const [diagnostics, setDiagnostics] = useState<PolicyDiagnosticsResponse | null>(null)
  const [dryRun, setDryRun] = useState<PolicyDryRunResponse | null>(null)
  const [isRefreshing, setIsRefreshing] = useState(false)
  const [readOnlyError, setReadOnlyError] = useState<string | null>(null)
  const [lastRefreshAt, setLastRefreshAt] = useState<string | null>(null)

  const [isMutating, setIsMutating] = useState(false)
  const [mutationError, setMutationError] = useState<UIErrorState | null>(null)
  const [mutationSuccess, setMutationSuccess] = useState<string | null>(null)
  const [auditEvents, setAuditEvents] = useState<AuditEvent[]>(() => readAuditEvents())

  const [selectedNetworkID, setSelectedNetworkID] = useState<string | null>(null)
  const [selectedServiceID, setSelectedServiceID] = useState<string | null>(null)
  const [selectedRuleID, setSelectedRuleID] = useState<string | null>(null)
  const [selectedGroupID, setSelectedGroupID] = useState<string | null>(null)
  const [selectedAgentID, setSelectedAgentID] = useState<string | null>(null)

  const [networkForm, setNetworkForm] = useState<NetworkFormState>({
    id: null,
    name: '',
    type: 'network',
    valuesText: '',
    description: '',
  })
  const [serviceForm, setServiceForm] = useState<ServiceFormState>({
    id: null,
    name: '',
    protocol: 'tcp',
    portsText: '',
    description: '',
  })
  const [ruleForm, setRuleForm] = useState<RuleFormState>(defaultRuleFormState)
  const [groupForm, setGroupForm] = useState<GroupFormState>({
    id: null,
    name: '',
    description: '',
  })
  const [agentGroupDraft, setAgentGroupDraft] = useState<string[]>([])

  const selectedNetwork = useMemo(
    () => networkObjects.find((item) => item.id === selectedNetworkID) ?? null,
    [networkObjects, selectedNetworkID],
  )
  const selectedService = useMemo(
    () => serviceObjects.find((item) => item.id === selectedServiceID) ?? null,
    [serviceObjects, selectedServiceID],
  )
  const selectedRule = useMemo(
    () => rules.find((item) => item.id === selectedRuleID) ?? null,
    [rules, selectedRuleID],
  )
  const selectedGroup = useMemo(
    () => groups.find((item) => item.id === selectedGroupID) ?? null,
    [groups, selectedGroupID],
  )
  const selectedAgent = useMemo(
    () => agents.find((item) => item.id === selectedAgentID) ?? null,
    [agents, selectedAgentID],
  )

  const normalizedFilter = useMemo(
    () => viewFilter.trim().toLowerCase(),
    [viewFilter],
  )

  const filteredNetworkObjects = useMemo(() => {
    if (normalizedFilter === '') {
      return networkObjects
    }
    return networkObjects.filter((item) =>
      matchesFilter(
        `${item.name} ${item.type} ${item.values.join(' ')} ${item.description ?? ''}`,
        normalizedFilter,
      ),
    )
  }, [networkObjects, normalizedFilter])

  const filteredServiceObjects = useMemo(() => {
    if (normalizedFilter === '') {
      return serviceObjects
    }
    return serviceObjects.filter((item) =>
      matchesFilter(
        `${item.name} ${item.protocol} ${item.ports.join(' ')} ${item.description ?? ''}`,
        normalizedFilter,
      ),
    )
  }, [serviceObjects, normalizedFilter])

  const filteredRules = useMemo(() => {
    if (normalizedFilter === '') {
      return rules
    }
    return rules.filter((item) =>
      matchesFilter(
        `${item.priority} ${item.table} ${item.chain} ${item.target_scope ?? 'all'} ${item.target_ref ?? ''} ${formatObjectRef(item.source)} ${formatObjectRef(item.destination)} ${formatObjectRef(item.service)} ${item.action} ${item.description ?? ''}`,
        normalizedFilter,
      ),
    )
  }, [rules, normalizedFilter])

  const filteredGroups = useMemo(() => {
    if (normalizedFilter === '') {
      return groups
    }
    return groups.filter((item) =>
      matchesFilter(`${item.name} ${item.description ?? ''} ${item.id}`, normalizedFilter),
    )
  }, [groups, normalizedFilter])

  const filteredAgents = useMemo(() => {
    if (normalizedFilter === '') {
      return agents
    }
    return agents.filter((item) =>
      matchesFilter(
        `${item.hostname} ${item.id} ${item.group_ids.join(' ')} ${item.last_seen_at}`,
        normalizedFilter,
      ),
    )
  }, [agents, normalizedFilter])

  const filteredAuditEvents = useMemo(() => {
    if (normalizedFilter === '') {
      return auditEvents
    }
    return auditEvents.filter((event) =>
      matchesFilter(
        `${event.timestamp} ${event.category} ${event.action} ${event.status} ${event.code ?? ''} ${event.message}`,
        normalizedFilter,
      ),
    )
  }, [auditEvents, normalizedFilter])

  const hasSelection = useMemo(() => {
    if (activeView === 'objects') {
      return objectsScope === 'network' ? selectedNetwork !== null : selectedService !== null
    }
    if (activeView === 'rules') {
      return selectedRule !== null
    }
    if (activeView === 'groups') {
      return selectedGroup !== null
    }
    return false
  }, [activeView, objectsScope, selectedNetwork, selectedService, selectedRule, selectedGroup])

  const addAuditEvent = useCallback((event: Omit<AuditEvent, 'id' | 'timestamp'>): void => {
    setAuditEvents((current) =>
      [
        {
          id: `${Date.now()}-${Math.random().toString(16).slice(2)}`,
          timestamp: new Date().toISOString(),
          ...event,
        },
        ...current,
      ].slice(0, 250),
    )
  }, [])

  async function handleLogin(): Promise<void> {
    setLoginError(null)
    const trimmedToken = loginForm.token.trim()
    const trimmedApiBase = loginForm.apiBaseUrl.trim()
    const trimmedOrg = loginForm.organizationId.trim()

    if (trimmedToken === '' || trimmedApiBase === '' || trimmedOrg === '') {
      setLoginError('API URL, organization ID, and token are required.')
      return
    }

    const candidateSession: UIAuthSession = {
      apiBaseUrl: trimmedApiBase,
      organizationId: trimmedOrg,
      token: trimmedToken,
    }

    setIsLoggingIn(true)
    try {
      await apiRequest({
        session: candidateSession,
        method: 'GET',
        path: `/v1/config/diagnostics?org_id=${encodeURIComponent(trimmedOrg)}&agent_id=ui-login-check`,
      })
      setSession(candidateSession)
      writeStoredSession(candidateSession)
      addAuditEvent({
        category: 'auth',
        action: 'login',
        status: 'success',
        message: 'Token verified and UI session started.',
      })
    } catch (error) {
      if (error instanceof ApiRequestError) {
        setLoginError(`${error.code}: ${error.message}`)
        addAuditEvent({
          category: 'auth',
          action: 'login',
          status: 'error',
          code: error.code,
          message: error.message,
        })
      } else {
        setLoginError('failed to verify token against control plane')
        addAuditEvent({
          category: 'auth',
          action: 'login',
          status: 'error',
          message: 'Failed to verify token against control plane.',
        })
      }
    } finally {
      setIsLoggingIn(false)
    }
  }

  function handleLogout(): void {
    setSession(null)
    clearStoredSession()
    setLoginForm({
      apiBaseUrl: appConfig.apiBaseUrl,
      organizationId: appConfig.organizationId,
      token: '',
    })
    setLoginError(null)
    setReadOnlyError(null)
    setLastRefreshAt(null)
    setNetworkObjects([])
    setServiceObjects([])
    setRules([])
    setGroups([])
    setAgents([])
    setDiagnostics(null)
    setDryRun(null)
    setSelectedNetworkID(null)
    setSelectedServiceID(null)
    setSelectedRuleID(null)
    setSelectedGroupID(null)
    setSelectedAgentID(null)
    setModalState(null)
    setActiveView('objects')
    setObjectsScope('network')
    addAuditEvent({
      category: 'auth',
      action: 'logout',
      status: 'info',
      message: 'UI session cleared.',
    })
  }

  const refreshReadOnlyData = useCallback(async (): Promise<void> => {
    if (session === null) {
      return
    }

    const orgID = encodeURIComponent(session.organizationId)
    setIsRefreshing(true)
    setReadOnlyError(null)
    try {
      const [networkResp, serviceResp, rulesResp, groupsResp, agentsResp, diagnosticsResp, dryRunResp] =
        await Promise.all([
          apiRequest<PagelessListResponse<NetworkObject>>({
            session,
            method: 'GET',
            path: `/api/organizations/${orgID}/objects/network`,
          }),
          apiRequest<PagelessListResponse<ServiceObject>>({
            session,
            method: 'GET',
            path: `/api/organizations/${orgID}/objects/service`,
          }),
          apiRequest<PagelessListResponse<Rule>>({
            session,
            method: 'GET',
            path: `/api/organizations/${orgID}/rules`,
          }),
          apiRequest<PagelessListResponse<AgentGroup>>({
            session,
            method: 'GET',
            path: `/api/organizations/${orgID}/groups`,
          }),
          apiRequest<PagelessListResponse<ManagedAgent>>({
            session,
            method: 'GET',
            path: `/api/organizations/${orgID}/agents`,
          }),
          apiRequest<PolicyDiagnosticsResponse>({
            session,
            method: 'GET',
            path: `/v1/config/diagnostics?org_id=${orgID}&agent_id=ui-read-only`,
          }),
          apiRequest<PolicyDryRunResponse>({
            session,
            method: 'POST',
            path: '/v1/config/dry-run',
            body: {
              organization_id: session.organizationId,
              agent_id: 'ui-read-only',
              include_policy: true,
            },
          }),
        ])

      setNetworkObjects(networkResp.items)
      setServiceObjects(serviceResp.items)
      setRules(rulesResp.items)
      setGroups(groupsResp.items)
      setAgents(agentsResp.items)
      setDiagnostics(diagnosticsResp)
      setDryRun(dryRunResp)
      setLastRefreshAt(new Date().toISOString())
      addAuditEvent({
        category: 'read',
        action: 'refresh_read_only',
        status: 'success',
        message: `Loaded ${networkResp.items.length} network objects, ${serviceResp.items.length} service objects, ${rulesResp.items.length} rules, ${groupsResp.items.length} groups, and ${agentsResp.items.length} agents.`,
      })
    } catch (error) {
      if (error instanceof ApiRequestError) {
        setReadOnlyError(`${error.code}: ${error.message}`)
        addAuditEvent({
          category: 'read',
          action: 'refresh_read_only',
          status: 'error',
          code: error.code,
          message: error.message,
        })
      } else {
        setReadOnlyError('failed to load read-only control-plane data')
        addAuditEvent({
          category: 'read',
          action: 'refresh_read_only',
          status: 'error',
          message: 'Failed to load read-only control-plane data.',
        })
      }
    } finally {
      setIsRefreshing(false)
    }
  }, [session, addAuditEvent])

  useEffect(() => {
    if (session !== null) {
      void refreshReadOnlyData()
    }
  }, [session, refreshReadOnlyData])

  useEffect(() => {
    writeAuditEvents(auditEvents)
  }, [auditEvents])

  useEffect(() => {
    if (modalState === null) {
      return
    }
    const onKeyDown = (event: KeyboardEvent): void => {
      if (event.key === 'Escape') {
        setModalState(null)
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => {
      window.removeEventListener('keydown', onKeyDown)
    }
  }, [modalState])

  useEffect(() => {
    if (selectedNetworkID !== null && !networkObjects.some((item) => item.id === selectedNetworkID)) {
      setSelectedNetworkID(null)
    }
  }, [networkObjects, selectedNetworkID])

  useEffect(() => {
    if (selectedServiceID !== null && !serviceObjects.some((item) => item.id === selectedServiceID)) {
      setSelectedServiceID(null)
    }
  }, [serviceObjects, selectedServiceID])

  useEffect(() => {
    if (selectedRuleID !== null && !rules.some((item) => item.id === selectedRuleID)) {
      setSelectedRuleID(null)
    }
  }, [rules, selectedRuleID])

  useEffect(() => {
    if (selectedGroupID !== null && !groups.some((item) => item.id === selectedGroupID)) {
      setSelectedGroupID(null)
    }
  }, [groups, selectedGroupID])

  useEffect(() => {
    if (selectedAgentID !== null && !agents.some((item) => item.id === selectedAgentID)) {
      setSelectedAgentID(null)
    }
  }, [agents, selectedAgentID])

  async function submitNetworkObject(): Promise<boolean> {
    if (session === null) {
      return false
    }
    const values = parseListInput(networkForm.valuesText)
    if (networkForm.name.trim() === '' || values.length === 0) {
      setMutationError({
        code: 'VALIDATION_ERROR',
        message: 'Network object requires name and at least one value.',
      })
      setMutationSuccess(null)
      return false
    }

    const payload = {
      id: networkForm.id ?? undefined,
      name: networkForm.name.trim(),
      type: networkForm.type,
      values,
      description: networkForm.description.trim(),
    }

    setIsMutating(true)
    setMutationError(null)
    setMutationSuccess(null)
    const method = networkForm.id === null ? 'POST' : 'PUT'
    const path =
      networkForm.id === null
        ? `/api/organizations/${encodeURIComponent(session.organizationId)}/objects/network`
        : `/api/organizations/${encodeURIComponent(session.organizationId)}/objects/network/${encodeURIComponent(networkForm.id)}`
    try {
      await apiRequest({
        session,
        method,
        path,
        body: payload,
      })
      setMutationSuccess(networkForm.id === null ? 'Network object created.' : 'Network object updated.')
      addAuditEvent({
        category: 'write',
        action: networkForm.id === null ? 'create_network_object' : 'update_network_object',
        status: 'success',
        message: `${method} ${path}`,
      })
      resetNetworkForm()
      await refreshReadOnlyData()
      return true
    } catch (error) {
      const uiError = toUIErrorState(error)
      setMutationError(uiError)
      addAuditEvent({
        category: 'write',
        action: networkForm.id === null ? 'create_network_object' : 'update_network_object',
        status: 'error',
        code: uiError.code,
        message: `${method} ${path}: ${uiError.message}`,
      })
      return false
    } finally {
      setIsMutating(false)
    }
  }

  async function deleteNetworkObject(id: string): Promise<boolean> {
    if (session === null) {
      return false
    }

    setIsMutating(true)
    setMutationError(null)
    setMutationSuccess(null)
    const path = `/api/organizations/${encodeURIComponent(session.organizationId)}/objects/network/${encodeURIComponent(id)}`
    try {
      await apiRequest<void>({
        session,
        method: 'DELETE',
        path,
      })
      setMutationSuccess('Network object deleted.')
      addAuditEvent({
        category: 'write',
        action: 'delete_network_object',
        status: 'success',
        message: `DELETE ${path}`,
      })
      await refreshReadOnlyData()
      return true
    } catch (error) {
      const uiError = toUIErrorState(error)
      setMutationError(uiError)
      addAuditEvent({
        category: 'write',
        action: 'delete_network_object',
        status: 'error',
        code: uiError.code,
        message: `DELETE ${path}: ${uiError.message}`,
      })
      return false
    } finally {
      setIsMutating(false)
    }
  }

  async function submitServiceObject(): Promise<boolean> {
    if (session === null) {
      return false
    }
    const ports = parseListInput(serviceForm.portsText)
    if (serviceForm.name.trim() === '' || ports.length === 0) {
      setMutationError({
        code: 'VALIDATION_ERROR',
        message: 'Service object requires name and at least one port.',
      })
      setMutationSuccess(null)
      return false
    }

    const payload = {
      id: serviceForm.id ?? undefined,
      name: serviceForm.name.trim(),
      protocol: serviceForm.protocol,
      ports,
      description: serviceForm.description.trim(),
    }

    setIsMutating(true)
    setMutationError(null)
    setMutationSuccess(null)
    const method = serviceForm.id === null ? 'POST' : 'PUT'
    const path =
      serviceForm.id === null
        ? `/api/organizations/${encodeURIComponent(session.organizationId)}/objects/service`
        : `/api/organizations/${encodeURIComponent(session.organizationId)}/objects/service/${encodeURIComponent(serviceForm.id)}`
    try {
      await apiRequest({
        session,
        method,
        path,
        body: payload,
      })
      setMutationSuccess(serviceForm.id === null ? 'Service object created.' : 'Service object updated.')
      addAuditEvent({
        category: 'write',
        action: serviceForm.id === null ? 'create_service_object' : 'update_service_object',
        status: 'success',
        message: `${method} ${path}`,
      })
      resetServiceForm()
      await refreshReadOnlyData()
      return true
    } catch (error) {
      const uiError = toUIErrorState(error)
      setMutationError(uiError)
      addAuditEvent({
        category: 'write',
        action: serviceForm.id === null ? 'create_service_object' : 'update_service_object',
        status: 'error',
        code: uiError.code,
        message: `${method} ${path}: ${uiError.message}`,
      })
      return false
    } finally {
      setIsMutating(false)
    }
  }

  async function deleteServiceObject(id: string): Promise<boolean> {
    if (session === null) {
      return false
    }

    setIsMutating(true)
    setMutationError(null)
    setMutationSuccess(null)
    const path = `/api/organizations/${encodeURIComponent(session.organizationId)}/objects/service/${encodeURIComponent(id)}`
    try {
      await apiRequest<void>({
        session,
        method: 'DELETE',
        path,
      })
      setMutationSuccess('Service object deleted.')
      addAuditEvent({
        category: 'write',
        action: 'delete_service_object',
        status: 'success',
        message: `DELETE ${path}`,
      })
      await refreshReadOnlyData()
      return true
    } catch (error) {
      const uiError = toUIErrorState(error)
      setMutationError(uiError)
      addAuditEvent({
        category: 'write',
        action: 'delete_service_object',
        status: 'error',
        code: uiError.code,
        message: `DELETE ${path}: ${uiError.message}`,
      })
      return false
    } finally {
      setIsMutating(false)
    }
  }

  async function submitRule(): Promise<boolean> {
    if (session === null) {
      return false
    }

    const priorityValue = Number.parseInt(ruleForm.priority, 10)
    if (Number.isNaN(priorityValue)) {
      setMutationError({
        code: 'VALIDATION_ERROR',
        message: 'Rule priority must be a valid integer.',
      })
      setMutationSuccess(null)
      return false
    }
    if (ruleForm.targetScope !== 'all' && ruleForm.targetRef.trim() === '') {
      setMutationError({
        code: 'VALIDATION_ERROR',
        message: 'Target reference is required when target scope is group or agent.',
      })
      setMutationSuccess(null)
      return false
    }

    const payload = {
      id: ruleForm.id ?? undefined,
      priority: priorityValue,
      table: ruleForm.table.trim(),
      chain: ruleForm.chain.trim(),
      target_scope: ruleForm.targetScope,
      target_ref: ruleForm.targetScope === 'all' ? '' : ruleForm.targetRef.trim(),
      source: {
        type: ruleForm.sourceType.trim(),
        value: ruleForm.sourceValue.trim(),
      },
      destination: {
        type: ruleForm.destinationType.trim(),
        value: ruleForm.destinationValue.trim(),
      },
      service: {
        type: ruleForm.serviceType.trim(),
        value: ruleForm.serviceValue.trim(),
      },
      action: ruleForm.action.trim(),
      description: ruleForm.description.trim(),
    }

    setIsMutating(true)
    setMutationError(null)
    setMutationSuccess(null)
    const method = ruleForm.id === null ? 'POST' : 'PUT'
    const path =
      ruleForm.id === null
        ? `/api/organizations/${encodeURIComponent(session.organizationId)}/rules`
        : `/api/organizations/${encodeURIComponent(session.organizationId)}/rules/${encodeURIComponent(ruleForm.id)}`
    try {
      await apiRequest({
        session,
        method,
        path,
        body: payload,
      })
      setMutationSuccess(ruleForm.id === null ? 'Rule created.' : 'Rule updated.')
      addAuditEvent({
        category: 'write',
        action: ruleForm.id === null ? 'create_rule' : 'update_rule',
        status: 'success',
        message: `${method} ${path}`,
      })
      resetRuleForm()
      await refreshReadOnlyData()
      return true
    } catch (error) {
      const uiError = toUIErrorState(error)
      setMutationError(uiError)
      addAuditEvent({
        category: 'write',
        action: ruleForm.id === null ? 'create_rule' : 'update_rule',
        status: 'error',
        code: uiError.code,
        message: `${method} ${path}: ${uiError.message}`,
      })
      return false
    } finally {
      setIsMutating(false)
    }
  }

  async function deleteRule(id: string): Promise<boolean> {
    if (session === null) {
      return false
    }

    setIsMutating(true)
    setMutationError(null)
    setMutationSuccess(null)
    const path = `/api/organizations/${encodeURIComponent(session.organizationId)}/rules/${encodeURIComponent(id)}`
    try {
      await apiRequest<void>({
        session,
        method: 'DELETE',
        path,
      })
      setMutationSuccess('Rule deleted.')
      addAuditEvent({
        category: 'write',
        action: 'delete_rule',
        status: 'success',
        message: `DELETE ${path}`,
      })
      await refreshReadOnlyData()
      return true
    } catch (error) {
      const uiError = toUIErrorState(error)
      setMutationError(uiError)
      addAuditEvent({
        category: 'write',
        action: 'delete_rule',
        status: 'error',
        code: uiError.code,
        message: `DELETE ${path}: ${uiError.message}`,
      })
      return false
    } finally {
      setIsMutating(false)
    }
  }

  async function submitGroup(): Promise<boolean> {
    if (session === null) {
      return false
    }
    if (groupForm.name.trim() === '') {
      setMutationError({
        code: 'VALIDATION_ERROR',
        message: 'Group name is required.',
      })
      setMutationSuccess(null)
      return false
    }

    const payload = {
      id: groupForm.id ?? undefined,
      name: groupForm.name.trim(),
      description: groupForm.description.trim(),
    }

    setIsMutating(true)
    setMutationError(null)
    setMutationSuccess(null)
    const method = groupForm.id === null ? 'POST' : 'PUT'
    const path =
      groupForm.id === null
        ? `/api/organizations/${encodeURIComponent(session.organizationId)}/groups`
        : `/api/organizations/${encodeURIComponent(session.organizationId)}/groups/${encodeURIComponent(groupForm.id)}`
    try {
      await apiRequest({
        session,
        method,
        path,
        body: payload,
      })
      setMutationSuccess(groupForm.id === null ? 'Group created.' : 'Group updated.')
      addAuditEvent({
        category: 'write',
        action: groupForm.id === null ? 'create_group' : 'update_group',
        status: 'success',
        message: `${method} ${path}`,
      })
      resetGroupForm()
      await refreshReadOnlyData()
      return true
    } catch (error) {
      const uiError = toUIErrorState(error)
      setMutationError(uiError)
      addAuditEvent({
        category: 'write',
        action: groupForm.id === null ? 'create_group' : 'update_group',
        status: 'error',
        code: uiError.code,
        message: `${method} ${path}: ${uiError.message}`,
      })
      return false
    } finally {
      setIsMutating(false)
    }
  }

  async function deleteGroup(id: string): Promise<boolean> {
    if (session === null) {
      return false
    }
    setIsMutating(true)
    setMutationError(null)
    setMutationSuccess(null)
    const path = `/api/organizations/${encodeURIComponent(session.organizationId)}/groups/${encodeURIComponent(id)}`
    try {
      await apiRequest<void>({
        session,
        method: 'DELETE',
        path,
      })
      setMutationSuccess('Group deleted.')
      addAuditEvent({
        category: 'write',
        action: 'delete_group',
        status: 'success',
        message: `DELETE ${path}`,
      })
      await refreshReadOnlyData()
      return true
    } catch (error) {
      const uiError = toUIErrorState(error)
      setMutationError(uiError)
      addAuditEvent({
        category: 'write',
        action: 'delete_group',
        status: 'error',
        code: uiError.code,
        message: `DELETE ${path}: ${uiError.message}`,
      })
      return false
    } finally {
      setIsMutating(false)
    }
  }

  async function submitAgentGroupAssignments(): Promise<boolean> {
    if (session === null || selectedAgent === null) {
      return false
    }

    const desired = new Set(agentGroupDraft)
    const current = new Set(selectedAgent.group_ids ?? [])
    const toAdd = [...desired].filter((id) => !current.has(id))
    const toRemove = [...current].filter((id) => !desired.has(id))

    setIsMutating(true)
    setMutationError(null)
    setMutationSuccess(null)
    try {
      for (const groupID of toAdd) {
        await apiRequest({
          session,
          method: 'POST',
          path: `/api/organizations/${encodeURIComponent(session.organizationId)}/agents/${encodeURIComponent(selectedAgent.id)}/groups`,
          body: { group_id: groupID },
        })
      }
      for (const groupID of toRemove) {
        await apiRequest<void>({
          session,
          method: 'DELETE',
          path: `/api/organizations/${encodeURIComponent(session.organizationId)}/agents/${encodeURIComponent(selectedAgent.id)}/groups/${encodeURIComponent(groupID)}`,
        })
      }
      setMutationSuccess('Agent group memberships updated.')
      addAuditEvent({
        category: 'write',
        action: 'update_agent_groups',
        status: 'success',
        message: `agent=${selectedAgent.id} added=${toAdd.length} removed=${toRemove.length}`,
      })
      await refreshReadOnlyData()
      return true
    } catch (error) {
      const uiError = toUIErrorState(error)
      setMutationError(uiError)
      addAuditEvent({
        category: 'write',
        action: 'update_agent_groups',
        status: 'error',
        code: uiError.code,
        message: uiError.message,
      })
      return false
    } finally {
      setIsMutating(false)
    }
  }

  function startEditNetworkObject(item: NetworkObject): void {
    setNetworkForm({
      id: item.id,
      name: item.name,
      type: normalizeNetworkType(item.type),
      valuesText: item.values.join('\n'),
      description: item.description ?? '',
    })
    setSelectedNetworkID(item.id)
    setMutationError(null)
    setMutationSuccess(null)
  }

  function startEditServiceObject(item: ServiceObject): void {
    setServiceForm({
      id: item.id,
      name: item.name,
      protocol: normalizeServiceProtocol(item.protocol),
      portsText: item.ports.join('\n'),
      description: item.description ?? '',
    })
    setSelectedServiceID(item.id)
    setMutationError(null)
    setMutationSuccess(null)
  }

  function startEditRule(item: Rule): void {
    setRuleForm({
      id: item.id,
      priority: String(item.priority),
      table: item.table,
      chain: item.chain,
      sourceType: item.source.type,
      sourceValue: item.source.value,
      destinationType: item.destination.type,
      destinationValue: item.destination.value,
      serviceType: item.service.type,
      serviceValue: item.service.value,
      targetScope: normalizeRuleTargetScope(item.target_scope),
      targetRef: item.target_ref ?? '',
      action: item.action,
      description: item.description ?? '',
    })
    setSelectedRuleID(item.id)
    setMutationError(null)
    setMutationSuccess(null)
  }

  function startEditGroup(item: AgentGroup): void {
    setGroupForm({
      id: item.id,
      name: item.name,
      description: item.description ?? '',
    })
    setSelectedGroupID(item.id)
    setMutationError(null)
    setMutationSuccess(null)
  }

  function resetNetworkForm(): void {
    setNetworkForm({
      id: null,
      name: '',
      type: 'network',
      valuesText: '',
      description: '',
    })
  }

  function resetServiceForm(): void {
    setServiceForm({
      id: null,
      name: '',
      protocol: 'tcp',
      portsText: '',
      description: '',
    })
  }

  function resetRuleForm(): void {
    setRuleForm(defaultRuleFormState)
  }

  function resetGroupForm(): void {
    setGroupForm({
      id: null,
      name: '',
      description: '',
    })
  }

  function closeModal(): void {
    setModalState(null)
  }

  function openCreateModal(): void {
    setMutationError(null)
    setMutationSuccess(null)
    if (activeView === 'objects') {
      if (objectsScope === 'network') {
        resetNetworkForm()
        setModalState({ kind: 'network-form', mode: 'create' })
      } else {
        resetServiceForm()
        setModalState({ kind: 'service-form', mode: 'create' })
      }
      return
    }
    if (activeView === 'rules') {
      resetRuleForm()
      setModalState({ kind: 'rule-form', mode: 'create' })
      return
    }
    if (activeView === 'groups') {
      resetGroupForm()
      setModalState({ kind: 'group-form', mode: 'create' })
    }
  }

  function clearSelection(): void {
    setSelectedNetworkID(null)
    setSelectedServiceID(null)
    setSelectedRuleID(null)
    setSelectedGroupID(null)
    setSelectedAgentID(null)
  }

  function openEditModal(): void {
    setMutationError(null)
    setMutationSuccess(null)
    if (activeView === 'objects') {
      if (objectsScope === 'network') {
        if (selectedNetwork === null) {
          setMutationError({
            code: 'VALIDATION_ERROR',
            message: 'Select a network object first.',
          })
          return
        }
        startEditNetworkObject(selectedNetwork)
        setModalState({ kind: 'network-form', mode: 'edit' })
      } else {
        if (selectedService === null) {
          setMutationError({
            code: 'VALIDATION_ERROR',
            message: 'Select a service object first.',
          })
          return
        }
        startEditServiceObject(selectedService)
        setModalState({ kind: 'service-form', mode: 'edit' })
      }
      return
    }
    if (activeView === 'rules') {
      if (selectedRule === null) {
        setMutationError({
          code: 'VALIDATION_ERROR',
          message: 'Select a rule first.',
        })
        return
      }
      startEditRule(selectedRule)
      setModalState({ kind: 'rule-form', mode: 'edit' })
      return
    }
    if (activeView === 'groups') {
      if (selectedGroup === null) {
        setMutationError({
          code: 'VALIDATION_ERROR',
          message: 'Select a group first.',
        })
        return
      }
      startEditGroup(selectedGroup)
      setModalState({ kind: 'group-form', mode: 'edit' })
    }
  }

  function openDeleteModal(): void {
    setMutationError(null)
    setMutationSuccess(null)
    if (activeView === 'objects') {
      if (objectsScope === 'network') {
        if (selectedNetwork === null) {
          setMutationError({
            code: 'VALIDATION_ERROR',
            message: 'Select a network object first.',
          })
          return
        }
        setModalState({
          kind: 'confirm-delete',
          entity: 'network',
          id: selectedNetwork.id,
          label: selectedNetwork.name,
        })
      } else {
        if (selectedService === null) {
          setMutationError({
            code: 'VALIDATION_ERROR',
            message: 'Select a service object first.',
          })
          return
        }
        setModalState({
          kind: 'confirm-delete',
          entity: 'service',
          id: selectedService.id,
          label: selectedService.name,
        })
      }
      return
    }
    if (activeView === 'rules') {
      if (selectedRule === null) {
        setMutationError({
          code: 'VALIDATION_ERROR',
          message: 'Select a rule first.',
        })
        return
      }
      const ruleLabel = selectedRule.description?.trim() ?? ''
      setModalState({
        kind: 'confirm-delete',
        entity: 'rule',
        id: selectedRule.id,
        label: ruleLabel !== '' ? ruleLabel : selectedRule.id,
      })
      return
    }
    if (activeView === 'groups') {
      if (selectedGroup === null) {
        setMutationError({
          code: 'VALIDATION_ERROR',
          message: 'Select a group first.',
        })
        return
      }
      setModalState({
        kind: 'confirm-delete',
        entity: 'group',
        id: selectedGroup.id,
        label: selectedGroup.name,
      })
    }
  }

  async function handleModalSave(): Promise<void> {
    if (modalState === null) {
      return
    }
    let ok = false
    if (modalState.kind === 'network-form') {
      ok = await submitNetworkObject()
    } else if (modalState.kind === 'service-form') {
      ok = await submitServiceObject()
    } else if (modalState.kind === 'rule-form') {
      ok = await submitRule()
    } else if (modalState.kind === 'group-form') {
      ok = await submitGroup()
    } else if (modalState.kind === 'assign-agent-groups') {
      ok = await submitAgentGroupAssignments()
    }
    if (ok) {
      closeModal()
    }
  }

  async function handleModalDelete(): Promise<void> {
    if (modalState === null || modalState.kind !== 'confirm-delete') {
      return
    }
    let ok = false
    if (modalState.entity === 'network') {
      ok = await deleteNetworkObject(modalState.id)
    } else if (modalState.entity === 'service') {
      ok = await deleteServiceObject(modalState.id)
    } else if (modalState.entity === 'rule') {
      ok = await deleteRule(modalState.id)
    } else {
      ok = await deleteGroup(modalState.id)
    }
    if (ok) {
      closeModal()
    }
  }

  function renderViewActions(): ReactNode {
    if (activeView === 'objects' || activeView === 'rules' || activeView === 'groups') {
      return (
        <>
          <button type="button" disabled={isMutating} onClick={openCreateModal}>
            Create
          </button>
          <button type="button" disabled={isMutating || !hasSelection} onClick={openEditModal}>
            Edit selected
          </button>
          <button type="button" disabled={isMutating || !hasSelection} onClick={openDeleteModal}>
            Delete selected
          </button>
          <button type="button" disabled={!hasSelection} onClick={clearSelection}>
            Clear selection
          </button>
          {activeView === 'groups' && (
            <button
              type="button"
              disabled={selectedAgent === null}
              onClick={() => {
                if (selectedAgent === null) {
                  return
                }
                setAgentGroupDraft(selectedAgent.group_ids ?? [])
                setModalState({ kind: 'assign-agent-groups' })
              }}
            >
              Assign selected agent groups
            </button>
          )}
        </>
      )
    }
    if (activeView === 'audit') {
      return (
        <button type="button" onClick={() => setAuditEvents([])}>
          Clear events
        </button>
      )
    }
    return (
      <button type="button" disabled={isRefreshing} onClick={() => void refreshReadOnlyData()}>
        {isRefreshing ? 'Refreshing...' : 'Refresh view'}
      </button>
    )
  }

  function renderObjectsContent(): ReactNode {
    if (objectsScope === 'network') {
      return (
        <table className="data-table">
          <thead>
            <tr>
              <th>Name</th>
              <th>Type</th>
              <th>Values</th>
              <th>Description</th>
            </tr>
          </thead>
          <tbody>
            {filteredNetworkObjects.map((item) => (
              <tr
                key={item.id}
                className={selectedNetworkID === item.id ? 'row-selected' : ''}
                onClick={() => setSelectedNetworkID(item.id)}
                onDoubleClick={() => {
                  startEditNetworkObject(item)
                  setModalState({ kind: 'network-form', mode: 'edit' })
                }}
              >
                <td>{item.name}</td>
                <td>{item.type}</td>
                <td>{item.values.join(', ')}</td>
                <td>{item.description ?? ''}</td>
              </tr>
            ))}
            {filteredNetworkObjects.length === 0 && (
              <tr>
                <td colSpan={4} className="empty-cell">
                  {normalizedFilter === '' ? 'No network objects found.' : 'No network objects match current filter.'}
                </td>
              </tr>
            )}
          </tbody>
        </table>
      )
    }
    return (
      <table className="data-table">
        <thead>
          <tr>
            <th>Name</th>
            <th>Protocol</th>
            <th>Ports</th>
            <th>Description</th>
          </tr>
        </thead>
        <tbody>
          {filteredServiceObjects.map((item) => (
            <tr
              key={item.id}
              className={selectedServiceID === item.id ? 'row-selected' : ''}
              onClick={() => setSelectedServiceID(item.id)}
              onDoubleClick={() => {
                startEditServiceObject(item)
                setModalState({ kind: 'service-form', mode: 'edit' })
              }}
            >
              <td>{item.name}</td>
              <td>{item.protocol}</td>
              <td>{item.ports.join(', ')}</td>
              <td>{item.description ?? ''}</td>
            </tr>
          ))}
          {filteredServiceObjects.length === 0 && (
            <tr>
              <td colSpan={4} className="empty-cell">
                {normalizedFilter === '' ? 'No service objects found.' : 'No service objects match current filter.'}
              </td>
            </tr>
          )}
        </tbody>
      </table>
    )
  }

  function renderMainContent(): ReactNode {
    if (activeView === 'objects') {
      return (
        <section className="content-panel">
          <div className="inline-tabs">
            <button
              type="button"
              className={objectsScope === 'network' ? 'inline-tab active' : 'inline-tab'}
              onClick={() => setObjectsScope('network')}
            >
              Network objects ({filteredNetworkObjects.length}/{networkObjects.length})
            </button>
            <button
              type="button"
              className={objectsScope === 'service' ? 'inline-tab active' : 'inline-tab'}
              onClick={() => setObjectsScope('service')}
            >
              Service objects ({filteredServiceObjects.length}/{serviceObjects.length})
            </button>
          </div>
          {renderObjectsContent()}
        </section>
      )
    }
    if (activeView === 'rules') {
      return (
        <section className="content-panel">
          <p className="meta-text">
            Showing {filteredRules.length} of {rules.length} rules.
          </p>
          <table className="data-table">
            <thead>
              <tr>
                <th>Priority</th>
                <th>Chain</th>
                <th>Target</th>
                <th>Source</th>
                <th>Destination</th>
                <th>Service</th>
                <th>Action</th>
              </tr>
            </thead>
            <tbody>
              {filteredRules.map((item) => (
                <tr
                  key={item.id}
                  className={selectedRuleID === item.id ? 'row-selected' : ''}
                  onClick={() => setSelectedRuleID(item.id)}
                  onDoubleClick={() => {
                    startEditRule(item)
                    setModalState({ kind: 'rule-form', mode: 'edit' })
                  }}
                >
                  <td>{item.priority}</td>
                  <td>{item.chain}</td>
                  <td>{formatRuleTarget(item, groups)}</td>
                  <td>{formatObjectRef(item.source)}</td>
                  <td>{formatObjectRef(item.destination)}</td>
                  <td>{formatObjectRef(item.service)}</td>
                  <td>{item.action}</td>
                </tr>
              ))}
              {filteredRules.length === 0 && (
                <tr>
                  <td colSpan={7} className="empty-cell">
                    {normalizedFilter === '' ? 'No rules found.' : 'No rules match current filter.'}
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </section>
      )
    }
    if (activeView === 'groups') {
      return (
        <section className="content-panel groups-grid">
          <section>
            <p className="meta-text">
              Showing {filteredGroups.length} of {groups.length} groups.
            </p>
            <table className="data-table">
              <thead>
                <tr>
                  <th>Name</th>
                  <th>Description</th>
                  <th>ID</th>
                </tr>
              </thead>
              <tbody>
                {filteredGroups.map((item) => (
                  <tr
                    key={item.id}
                    className={selectedGroupID === item.id ? 'row-selected' : ''}
                    onClick={() => setSelectedGroupID(item.id)}
                    onDoubleClick={() => {
                      startEditGroup(item)
                      setModalState({ kind: 'group-form', mode: 'edit' })
                    }}
                  >
                    <td>{item.name}</td>
                    <td>{item.description ?? ''}</td>
                    <td>{item.id}</td>
                  </tr>
                ))}
                {filteredGroups.length === 0 && (
                  <tr>
                    <td colSpan={3} className="empty-cell">
                      {normalizedFilter === '' ? 'No groups found.' : 'No groups match current filter.'}
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </section>

          <section>
            <p className="meta-text">
              Showing {filteredAgents.length} of {agents.length} agents.
            </p>
            <table className="data-table">
              <thead>
                <tr>
                  <th>Hostname</th>
                  <th>Groups</th>
                  <th>Last seen</th>
                </tr>
              </thead>
              <tbody>
                {filteredAgents.map((item) => (
                  <tr
                    key={item.id}
                    className={selectedAgentID === item.id ? 'row-selected' : ''}
                    onClick={() => setSelectedAgentID(item.id)}
                    onDoubleClick={() => {
                      setSelectedAgentID(item.id)
                      setAgentGroupDraft(item.group_ids ?? [])
                      setModalState({ kind: 'assign-agent-groups' })
                    }}
                  >
                    <td>{item.hostname}</td>
                    <td>{formatGroupNamesFromIDs(item.group_ids ?? [], groups)}</td>
                    <td>{item.last_seen_at}</td>
                  </tr>
                ))}
                {filteredAgents.length === 0 && (
                  <tr>
                    <td colSpan={3} className="empty-cell">
                      {normalizedFilter === '' ? 'No agents found.' : 'No agents match current filter.'}
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </section>
        </section>
      )
    }
    if (activeView === 'policy') {
      return (
        <section className="content-panel">
          <p className="meta-text">
            Showing generated policy from dry-run endpoint.
          </p>
          {dryRun?.policy !== undefined ? (
            <pre className="json-block">{JSON.stringify(dryRun.policy, null, 2)}</pre>
          ) : (
            <p className="meta-text">No policy payload available.</p>
          )}
        </section>
      )
    }
    if (activeView === 'diagnostics') {
      return (
        <section className="content-panel">
          {diagnostics !== null ? (
            <>
              <p className="meta-text">
                Validation: <strong>{diagnostics.validation.valid ? 'valid' : 'invalid'}</strong>
              </p>
              <pre className="json-block">{JSON.stringify(diagnostics, null, 2)}</pre>
            </>
          ) : (
            <p className="meta-text">Diagnostics not loaded yet.</p>
          )}
        </section>
      )
    }
    return (
      <section className="content-panel">
        <p className="meta-text">
          Showing {filteredAuditEvents.length} of {auditEvents.length} events.
        </p>
        <table className="data-table">
          <thead>
            <tr>
              <th>Timestamp</th>
              <th>Category</th>
              <th>Action</th>
              <th>Status</th>
              <th>Message</th>
            </tr>
          </thead>
          <tbody>
            {filteredAuditEvents.map((event) => (
              <tr key={event.id}>
                <td>{event.timestamp}</td>
                <td>{event.category}</td>
                <td>{event.action}</td>
                <td>{event.status}</td>
                <td>
                  {event.code !== undefined ? `${event.code}: ` : ''}
                  {event.message}
                </td>
              </tr>
            ))}
            {filteredAuditEvents.length === 0 && (
              <tr>
                <td colSpan={5} className="empty-cell">
                  {normalizedFilter === '' ? 'No events recorded yet.' : 'No events match current filter.'}
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </section>
    )
  }

  function renderModal(): ReactNode {
    if (modalState === null) {
      return null
    }

    if (modalState.kind === 'network-form') {
      return (
        <ModalShell
          title={modalState.mode === 'create' ? 'Create network object' : 'Edit network object'}
          onClose={closeModal}
          footer={
            <>
              <button type="button" onClick={closeModal}>
                Cancel
              </button>
              <button type="button" disabled={isMutating} onClick={() => void handleModalSave()}>
                {isMutating ? 'Saving...' : 'Save'}
              </button>
            </>
          }
        >
          <div className="modal-form-grid">
            <label>
              Name
              <input
                value={networkForm.name}
                onChange={(event) =>
                  setNetworkForm((current) => ({
                    ...current,
                    name: event.target.value,
                  }))
                }
              />
            </label>
            <label>
              Type
              <select
                value={networkForm.type}
                onChange={(event) =>
                  setNetworkForm((current) => ({
                    ...current,
                    type: normalizeNetworkType(event.target.value),
                  }))
                }
              >
                <option value="host">host</option>
                <option value="network">network</option>
                <option value="range">range</option>
              </select>
            </label>
            <label className="full-span">
              Values (one per line or comma-separated)
              <textarea
                rows={4}
                value={networkForm.valuesText}
                onChange={(event) =>
                  setNetworkForm((current) => ({
                    ...current,
                    valuesText: event.target.value,
                  }))
                }
              />
            </label>
            <label className="full-span">
              Description
              <input
                value={networkForm.description}
                onChange={(event) =>
                  setNetworkForm((current) => ({
                    ...current,
                    description: event.target.value,
                  }))
                }
              />
            </label>
          </div>
        </ModalShell>
      )
    }

    if (modalState.kind === 'service-form') {
      return (
        <ModalShell
          title={modalState.mode === 'create' ? 'Create service object' : 'Edit service object'}
          onClose={closeModal}
          footer={
            <>
              <button type="button" onClick={closeModal}>
                Cancel
              </button>
              <button type="button" disabled={isMutating} onClick={() => void handleModalSave()}>
                {isMutating ? 'Saving...' : 'Save'}
              </button>
            </>
          }
        >
          <div className="modal-form-grid">
            <label>
              Name
              <input
                value={serviceForm.name}
                onChange={(event) =>
                  setServiceForm((current) => ({
                    ...current,
                    name: event.target.value,
                  }))
                }
              />
            </label>
            <label>
              Protocol
              <select
                value={serviceForm.protocol}
                onChange={(event) =>
                  setServiceForm((current) => ({
                    ...current,
                    protocol: normalizeServiceProtocol(event.target.value),
                  }))
                }
              >
                <option value="tcp">tcp</option>
                <option value="udp">udp</option>
                <option value="icmp">icmp</option>
                <option value="all">all</option>
              </select>
            </label>
            <label className="full-span">
              Ports (one per line or comma-separated)
              <textarea
                rows={4}
                value={serviceForm.portsText}
                onChange={(event) =>
                  setServiceForm((current) => ({
                    ...current,
                    portsText: event.target.value,
                  }))
                }
              />
            </label>
            <label className="full-span">
              Description
              <input
                value={serviceForm.description}
                onChange={(event) =>
                  setServiceForm((current) => ({
                    ...current,
                    description: event.target.value,
                  }))
                }
              />
            </label>
          </div>
        </ModalShell>
      )
    }

    if (modalState.kind === 'rule-form') {
      return (
        <ModalShell
          title={modalState.mode === 'create' ? 'Create rule' : 'Edit rule'}
          onClose={closeModal}
          footer={
            <>
              <button type="button" onClick={closeModal}>
                Cancel
              </button>
              <button type="button" disabled={isMutating} onClick={() => void handleModalSave()}>
                {isMutating ? 'Saving...' : 'Save'}
              </button>
            </>
          }
        >
          <div className="modal-form-grid">
            <label>
              Priority
              <input
                value={ruleForm.priority}
                onChange={(event) =>
                  setRuleForm((current) => ({
                    ...current,
                    priority: event.target.value,
                  }))
                }
              />
            </label>
            <label>
              Table
              <input
                value={ruleForm.table}
                onChange={(event) =>
                  setRuleForm((current) => ({
                    ...current,
                    table: event.target.value,
                  }))
                }
              />
            </label>
            <label>
              Chain
              <input
                value={ruleForm.chain}
                onChange={(event) =>
                  setRuleForm((current) => ({
                    ...current,
                    chain: event.target.value,
                  }))
                }
              />
            </label>
            <label>
              Action
              <input
                value={ruleForm.action}
                onChange={(event) =>
                  setRuleForm((current) => ({
                    ...current,
                    action: event.target.value,
                  }))
                }
              />
            </label>
            <label>
              Target scope
              <select
                value={ruleForm.targetScope}
                onChange={(event) =>
                  setRuleForm((current) => {
                    const nextScope = normalizeRuleTargetScope(event.target.value)
                    return {
                      ...current,
                      targetScope: nextScope,
                      targetRef: nextScope === 'all' ? '' : current.targetRef,
                    }
                  })
                }
              >
                <option value="all">all</option>
                <option value="group">group</option>
                <option value="agent">agent</option>
              </select>
            </label>
            <label>
              Target reference
              {ruleForm.targetScope === 'group' ? (
                <select
                  value={ruleForm.targetRef}
                  onChange={(event) =>
                    setRuleForm((current) => ({
                      ...current,
                      targetRef: event.target.value,
                    }))
                  }
                >
                  <option value="">select group</option>
                  {groups.map((group) => (
                    <option key={group.id} value={group.id}>
                      {group.name} ({group.id})
                    </option>
                  ))}
                </select>
              ) : ruleForm.targetScope === 'agent' ? (
                <select
                  value={ruleForm.targetRef}
                  onChange={(event) =>
                    setRuleForm((current) => ({
                      ...current,
                      targetRef: event.target.value,
                    }))
                  }
                >
                  <option value="">select agent</option>
                  {agents.map((agent) => (
                    <option key={agent.id} value={agent.id}>
                      {agent.hostname} ({agent.id})
                    </option>
                  ))}
                </select>
              ) : (
                <input value="not required for scope=all" disabled />
              )}
            </label>
            <label>
              Source type
              <input
                value={ruleForm.sourceType}
                onChange={(event) =>
                  setRuleForm((current) => ({
                    ...current,
                    sourceType: event.target.value,
                  }))
                }
              />
            </label>
            <label>
              Source value
              <input
                value={ruleForm.sourceValue}
                onChange={(event) =>
                  setRuleForm((current) => ({
                    ...current,
                    sourceValue: event.target.value,
                  }))
                }
              />
            </label>
            <label>
              Destination type
              <input
                value={ruleForm.destinationType}
                onChange={(event) =>
                  setRuleForm((current) => ({
                    ...current,
                    destinationType: event.target.value,
                  }))
                }
              />
            </label>
            <label>
              Destination value
              <input
                value={ruleForm.destinationValue}
                onChange={(event) =>
                  setRuleForm((current) => ({
                    ...current,
                    destinationValue: event.target.value,
                  }))
                }
              />
            </label>
            <label>
              Service type
              <input
                value={ruleForm.serviceType}
                onChange={(event) =>
                  setRuleForm((current) => ({
                    ...current,
                    serviceType: event.target.value,
                  }))
                }
              />
            </label>
            <label>
              Service value
              <input
                value={ruleForm.serviceValue}
                onChange={(event) =>
                  setRuleForm((current) => ({
                    ...current,
                    serviceValue: event.target.value,
                  }))
                }
              />
            </label>
            <label className="full-span">
              Description
              <input
                value={ruleForm.description}
                onChange={(event) =>
                  setRuleForm((current) => ({
                    ...current,
                    description: event.target.value,
                  }))
                }
              />
            </label>
          </div>
        </ModalShell>
      )
    }

    if (modalState.kind === 'group-form') {
      return (
        <ModalShell
          title={modalState.mode === 'create' ? 'Create group' : 'Edit group'}
          onClose={closeModal}
          footer={
            <>
              <button type="button" onClick={closeModal}>
                Cancel
              </button>
              <button type="button" disabled={isMutating} onClick={() => void handleModalSave()}>
                {isMutating ? 'Saving...' : 'Save'}
              </button>
            </>
          }
        >
          <div className="modal-form-grid">
            <label>
              Name
              <input
                value={groupForm.name}
                onChange={(event) =>
                  setGroupForm((current) => ({
                    ...current,
                    name: event.target.value,
                  }))
                }
              />
            </label>
            <label className="full-span">
              Description
              <input
                value={groupForm.description}
                onChange={(event) =>
                  setGroupForm((current) => ({
                    ...current,
                    description: event.target.value,
                  }))
                }
              />
            </label>
          </div>
        </ModalShell>
      )
    }

    if (modalState.kind === 'assign-agent-groups') {
      return (
        <ModalShell
          title={`Assign groups to ${selectedAgent?.hostname ?? 'agent'}`}
          onClose={closeModal}
          footer={
            <>
              <button type="button" onClick={closeModal}>
                Cancel
              </button>
              <button type="button" disabled={isMutating} onClick={() => void handleModalSave()}>
                {isMutating ? 'Saving...' : 'Save assignments'}
              </button>
            </>
          }
        >
          {selectedAgent === null ? (
            <p className="meta-text">Select an agent first.</p>
          ) : (
            <div className="checklist-block">
              {groups.map((group) => (
                <label key={group.id} className="check-row">
                  <input
                    type="checkbox"
                    checked={agentGroupDraft.includes(group.id)}
                    onChange={(event) =>
                      setAgentGroupDraft((current) =>
                        event.target.checked
                          ? [...new Set([...current, group.id])]
                          : current.filter((value) => value !== group.id),
                      )
                    }
                  />
                  <span>
                    <strong>{group.name}</strong> <code>{group.id}</code>
                  </span>
                </label>
              ))}
              {groups.length === 0 && <p className="meta-text">No groups available yet.</p>}
            </div>
          )}
        </ModalShell>
      )
    }

    return (
      <ModalShell
        title="Confirm deletion"
        onClose={closeModal}
        footer={
          <>
            <button type="button" onClick={closeModal}>
              Cancel
            </button>
            <button type="button" className="danger-button" disabled={isMutating} onClick={() => void handleModalDelete()}>
              {isMutating ? 'Deleting...' : 'Delete'}
            </button>
          </>
        }
      >
        <p>
          Delete {modalState.entity} <strong>{modalState.label}</strong> ?
        </p>
      </ModalShell>
    )
  }

  if (session === null) {
    return (
      <main className="login-shell">
        <section className="login-card">
          <h1>NetControl UI Login</h1>
          <p>Enter a management token to connect this UI to the control plane API.</p>

          <div className="form-panel">
            <label>
              API base URL
              <input
                value={loginForm.apiBaseUrl}
                onChange={(event) =>
                  setLoginForm((current) => ({
                    ...current,
                    apiBaseUrl: event.target.value,
                  }))
                }
                placeholder="http://127.0.0.1:8080"
              />
            </label>

            <label>
              Organization ID
              <input
                value={loginForm.organizationId}
                onChange={(event) =>
                  setLoginForm((current) => ({
                    ...current,
                    organizationId: event.target.value,
                  }))
                }
                placeholder="00000000-0000-0000-0000-000000000001"
              />
            </label>

            <label>
              Management API token
              <input
                type="password"
                value={loginForm.token}
                onChange={(event) =>
                  setLoginForm((current) => ({
                    ...current,
                    token: event.target.value,
                  }))
                }
                placeholder="netcontrol-dev-token"
              />
            </label>
          </div>

          {loginError !== null && <p className="error-text">{loginError}</p>}

          <button type="button" disabled={isLoggingIn} onClick={() => void handleLogin()}>
            {isLoggingIn ? 'Connecting...' : 'Connect'}
          </button>
        </section>
      </main>
    )
  }

  return (
    <main className="workspace-shell">
      <header className="top-menu">
        <div className="brand-block">
          <h1>NetControl</h1>
          <p>Management workspace</p>
        </div>
        <div className="session-strip">
          <span>
            API: <code>{session.apiBaseUrl}</code>
          </span>
          <span>
            Org: <code>{session.organizationId}</code>
          </span>
          <span>Token: connected</span>
          {lastRefreshAt !== null && (
            <span>
              Last refresh: <code>{lastRefreshAt}</code>
            </span>
          )}
        </div>
        <div className="top-actions">
          <button type="button" disabled={isRefreshing} onClick={() => void refreshReadOnlyData()}>
            {isRefreshing ? 'Refreshing...' : 'Refresh all'}
          </button>
          <button type="button" onClick={handleLogout}>
            Logout
          </button>
        </div>
      </header>

      <div className="workspace-body">
        <aside className="left-menu">
          <button
            type="button"
            className={activeView === 'objects' ? 'menu-item active' : 'menu-item'}
            onClick={() => setActiveView('objects')}
          >
            Objects
          </button>
          <button
            type="button"
            className={activeView === 'rules' ? 'menu-item active' : 'menu-item'}
            onClick={() => setActiveView('rules')}
          >
            Rules
          </button>
          <button
            type="button"
            className={activeView === 'groups' ? 'menu-item active' : 'menu-item'}
            onClick={() => setActiveView('groups')}
          >
            Groups
          </button>
          <button
            type="button"
            className={activeView === 'policy' ? 'menu-item active' : 'menu-item'}
            onClick={() => setActiveView('policy')}
          >
            Policy
          </button>
          <button
            type="button"
            className={activeView === 'diagnostics' ? 'menu-item active' : 'menu-item'}
            onClick={() => setActiveView('diagnostics')}
          >
            Diagnostics
          </button>
          <button
            type="button"
            className={activeView === 'audit' ? 'menu-item active' : 'menu-item'}
            onClick={() => setActiveView('audit')}
          >
            Audit / Events
          </button>
        </aside>

        <section className="main-window">
          <div className="main-header">
            <div>
              <h2>{viewTitle(activeView)}</h2>
              <p>{viewSubtitle(activeView, objectsScope)}</p>
            </div>
            <div className="main-toolbar">
              {isFilterEnabled(activeView) && (
                <input
                  className="toolbar-filter"
                  value={viewFilter}
                  onChange={(event) => setViewFilter(event.target.value)}
                  placeholder={viewFilterPlaceholder(activeView, objectsScope)}
                />
              )}
              {renderViewActions()}
            </div>
          </div>

          {readOnlyError !== null && (
            <section className="notice error-panel">
              <p className="error-text">{readOnlyError}</p>
            </section>
          )}

          {mutationError !== null && (
            <section className="notice error-panel">
              <p className="error-text">
                {mutationError.code}: {mutationError.message}
              </p>
              {renderErrorDetails(mutationError)}
            </section>
          )}

          {mutationSuccess !== null && (
            <section className="notice success-panel">
              <p className="success-text">{mutationSuccess}</p>
            </section>
          )}

          {renderMainContent()}
        </section>
      </div>
      {renderModal()}
    </main>
  )
}

interface ModalShellProps {
  title: string
  children: ReactNode
  footer: ReactNode
  onClose: () => void
}

function ModalShell({ title, children, footer, onClose }: ModalShellProps): ReactNode {
  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal-card" onClick={(event) => event.stopPropagation()}>
        <header className="modal-header">
          <h3>{title}</h3>
          <button type="button" className="icon-button" onClick={onClose}>
            x
          </button>
        </header>
        <div className="modal-content">{children}</div>
        <footer className="modal-footer">{footer}</footer>
      </div>
    </div>
  )
}

function viewTitle(activeView: ActiveView): string {
  if (activeView === 'objects') {
    return 'Objects'
  }
  if (activeView === 'rules') {
    return 'Rules'
  }
  if (activeView === 'groups') {
    return 'Groups'
  }
  if (activeView === 'policy') {
    return 'Generated Policy'
  }
  if (activeView === 'diagnostics') {
    return 'Diagnostics'
  }
  return 'Audit / Events'
}

function viewSubtitle(activeView: ActiveView, objectsScope: ObjectsScope): string {
  if (activeView === 'objects') {
    return objectsScope === 'network'
      ? 'Read objects in table format. Use toolbar actions to create, edit, or delete.'
      : 'Read services in table format. Use toolbar actions to create, edit, or delete.'
  }
  if (activeView === 'rules') {
    return 'Read rules in table format. Use toolbar actions to create, edit, or delete.'
  }
  if (activeView === 'groups') {
    return 'Manage groups and assign selected agents to groups.'
  }
  if (activeView === 'policy') {
    return 'Latest generated policy from dry-run response.'
  }
  if (activeView === 'diagnostics') {
    return 'Diagnostics payload from policy generation endpoint.'
  }
  return 'Client-side timeline of auth, read, and write operations.'
}

function isFilterEnabled(activeView: ActiveView): boolean {
  return activeView === 'objects' || activeView === 'rules' || activeView === 'groups' || activeView === 'audit'
}

function viewFilterPlaceholder(activeView: ActiveView, objectsScope: ObjectsScope): string {
  if (activeView === 'objects') {
    return objectsScope === 'network'
      ? 'Filter network objects...'
      : 'Filter service objects...'
  }
  if (activeView === 'rules') {
    return 'Filter rules...'
  }
  if (activeView === 'groups') {
    return 'Filter groups or agents...'
  }
  return 'Filter events...'
}

function useStateStoredSession(): [
  UIAuthSession | null,
  Dispatch<SetStateAction<UIAuthSession | null>>,
] {
  return useState<UIAuthSession | null>(() => readStoredSession())
}

function readStoredSession(): UIAuthSession | null {
  const raw = localStorage.getItem(storageKey)
  if (raw === null) {
    return null
  }
  try {
    const parsed = JSON.parse(raw) as Partial<UIAuthSession>
    if (
      typeof parsed.apiBaseUrl !== 'string' ||
      typeof parsed.organizationId !== 'string' ||
      typeof parsed.token !== 'string'
    ) {
      return null
    }
    if (
      parsed.apiBaseUrl.trim() === '' ||
      parsed.organizationId.trim() === '' ||
      parsed.token.trim() === ''
    ) {
      return null
    }
    return {
      apiBaseUrl: parsed.apiBaseUrl,
      organizationId: parsed.organizationId,
      token: parsed.token,
    }
  } catch {
    return null
  }
}

function writeStoredSession(session: UIAuthSession): void {
  localStorage.setItem(storageKey, JSON.stringify(session))
}

function clearStoredSession(): void {
  localStorage.removeItem(storageKey)
}

function parseListInput(raw: string): string[] {
  return raw
    .split(/[\n,]/g)
    .map((item) => item.trim())
    .filter((item) => item !== '')
}

function normalizeNetworkType(raw: string): 'host' | 'network' | 'range' {
  if (raw === 'host' || raw === 'range') {
    return raw
  }
  return 'network'
}

function normalizeServiceProtocol(raw: string): 'tcp' | 'udp' | 'icmp' | 'all' {
  if (raw === 'udp' || raw === 'icmp' || raw === 'all') {
    return raw
  }
  return 'tcp'
}

function normalizeRuleTargetScope(raw: string | undefined): 'all' | 'group' | 'agent' {
  const clean = (raw ?? '').trim().toLowerCase()
  if (clean === 'group' || clean === 'agent') {
    return clean
  }
  return 'all'
}

function matchesFilter(value: string, filter: string): boolean {
  if (filter === '') {
    return true
  }
  return value.toLowerCase().includes(filter)
}

function formatObjectRef(ref: { type: string; value: string }): string {
  if (ref.value.trim() === '') {
    return ref.type
  }
  return `${ref.type}:${ref.value}`
}

function formatGroupNamesFromIDs(groupIDs: string[], groups: AgentGroup[]): string {
  if (groupIDs.length === 0) {
    return '-'
  }
  const byID = new Map(groups.map((group) => [group.id, group.name]))
  return groupIDs
    .map((groupID) => byID.get(groupID) ?? groupID)
    .join(', ')
}

function formatRuleTarget(rule: Rule, groups: AgentGroup[]): string {
  const scope = normalizeRuleTargetScope(rule.target_scope)
  const ref = (rule.target_ref ?? '').trim()
  if (scope === 'all') {
    return 'all'
  }
  if (scope === 'group') {
    if (ref === '') {
      return 'group:?'
    }
    const name = groups.find((group) => group.id === ref)?.name
    if (name !== undefined) {
      return `group:${name}`
    }
    return `group:${ref}`
  }
  if (ref === '') {
    return 'agent:?'
  }
  return `agent:${ref}`
}

function toUIErrorState(error: unknown): UIErrorState {
  if (error instanceof ApiRequestError) {
    return {
      code: error.code,
      message: error.message,
      details: error.details,
    }
  }
  return {
    code: 'REQUEST_FAILED',
    message: 'write request failed',
  }
}

function renderErrorDetails(error: UIErrorState): ReactNode {
  const details = error.details
  if (details === undefined) {
    return null
  }

  if (error.code === 'LOCKOUT_RISK_DETECTED') {
    const issuesRaw = details.issues
    if (Array.isArray(issuesRaw) && issuesRaw.length > 0) {
      return (
        <div className="details-block">
          <strong>Lockout prevention issues:</strong>
          <ul>
            {issuesRaw.map((issue, index) => {
              if (typeof issue === 'object' && issue !== null) {
                const message = 'message' in issue ? String(issue.message) : 'Unknown issue'
                const field = 'field' in issue ? String(issue.field) : ''
                return (
                  <li key={`${message}-${index}`}>
                    {message}
                    {field !== '' ? ` (${field})` : ''}
                  </li>
                )
              }
              return <li key={index}>{String(issue)}</li>
            })}
          </ul>
        </div>
      )
    }
  }

  if (error.code === 'CONFLICT') {
    const refs = details.referencing_rule_ids
    if (Array.isArray(refs) && refs.length > 0) {
      return (
        <div className="details-block">
          <strong>Blocking references:</strong>
          <ul>
            {refs.map((ruleID, index) => (
              <li key={`${String(ruleID)}-${index}`}>{String(ruleID)}</li>
            ))}
          </ul>
        </div>
      )
    }
  }

  return (
    <details className="details-block">
      <summary>Raw error details</summary>
      <pre className="json-block">{JSON.stringify(details, null, 2)}</pre>
    </details>
  )
}

function readAuditEvents(): AuditEvent[] {
  const raw = localStorage.getItem(auditStorageKey)
  if (raw === null) {
    return []
  }
  try {
    const parsed = JSON.parse(raw) as unknown
    if (!Array.isArray(parsed)) {
      return []
    }
    return parsed
      .map((item) => normalizeAuditEvent(item))
      .filter((item): item is AuditEvent => item !== null)
      .slice(0, 250)
  } catch {
    return []
  }
}

function writeAuditEvents(events: AuditEvent[]): void {
  localStorage.setItem(auditStorageKey, JSON.stringify(events.slice(0, 250)))
}

function normalizeAuditEvent(input: unknown): AuditEvent | null {
  if (typeof input !== 'object' || input === null) {
    return null
  }
  const item = input as Partial<AuditEvent>
  if (
    typeof item.id !== 'string' ||
    typeof item.timestamp !== 'string' ||
    typeof item.category !== 'string' ||
    typeof item.action !== 'string' ||
    typeof item.status !== 'string' ||
    typeof item.message !== 'string'
  ) {
    return null
  }
  if (
    item.category !== 'auth' &&
    item.category !== 'read' &&
    item.category !== 'write'
  ) {
    return null
  }
  if (item.status !== 'success' && item.status !== 'error' && item.status !== 'info') {
    return null
  }
  if (item.code !== undefined && typeof item.code !== 'string') {
    return null
  }
  return {
    id: item.id,
    timestamp: item.timestamp,
    category: item.category,
    action: item.action,
    status: item.status,
    message: item.message,
    code: item.code,
  }
}

export default App
