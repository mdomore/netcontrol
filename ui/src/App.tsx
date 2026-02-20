import { useCallback, useEffect, useState, type Dispatch, type SetStateAction } from 'react'
import './App.css'
import { appConfig } from './app/config'
import { ApiRequestError, apiRequest } from './lib/api'
import type {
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

type ActiveView = 'objects' | 'rules' | 'policy' | 'diagnostics' | 'audit'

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
  action: string
  description: string
}

const storageKey = 'netcontrol-ui-session'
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

  const [networkObjects, setNetworkObjects] = useState<NetworkObject[]>([])
  const [serviceObjects, setServiceObjects] = useState<ServiceObject[]>([])
  const [rules, setRules] = useState<Rule[]>([])
  const [diagnostics, setDiagnostics] = useState<PolicyDiagnosticsResponse | null>(null)
  const [dryRun, setDryRun] = useState<PolicyDryRunResponse | null>(null)
  const [isRefreshing, setIsRefreshing] = useState(false)
  const [readOnlyError, setReadOnlyError] = useState<string | null>(null)
  const [lastRefreshAt, setLastRefreshAt] = useState<string | null>(null)
  const [isMutating, setIsMutating] = useState(false)
  const [mutationError, setMutationError] = useState<string | null>(null)
  const [mutationSuccess, setMutationSuccess] = useState<string | null>(null)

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

  const nextMilestones = [
    'Add clear handling for LOCKOUT_RISK_DETECTED and reference conflicts',
    'Add management audit/events view',
  ]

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
    } catch (error) {
      if (error instanceof ApiRequestError) {
        setLoginError(`${error.code}: ${error.message}`)
      } else {
        setLoginError('failed to verify token against control plane')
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
    setDiagnostics(null)
    setDryRun(null)
    setActiveView('objects')
  }

  const refreshReadOnlyData = useCallback(async (): Promise<void> => {
    if (session === null) {
      return
    }

    const orgID = encodeURIComponent(session.organizationId)
    setIsRefreshing(true)
    setReadOnlyError(null)
    try {
      const [networkResp, serviceResp, rulesResp, diagnosticsResp, dryRunResp] =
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
      setDiagnostics(diagnosticsResp)
      setDryRun(dryRunResp)
      setLastRefreshAt(new Date().toISOString())
    } catch (error) {
      if (error instanceof ApiRequestError) {
        setReadOnlyError(`${error.code}: ${error.message}`)
      } else {
        setReadOnlyError('failed to load read-only control-plane data')
      }
    } finally {
      setIsRefreshing(false)
    }
  }, [session])

  useEffect(() => {
    if (session !== null) {
      void refreshReadOnlyData()
    }
  }, [session, refreshReadOnlyData])

  async function submitNetworkObject(): Promise<void> {
    if (session === null) {
      return
    }
    const values = parseListInput(networkForm.valuesText)
    if (networkForm.name.trim() === '' || values.length === 0) {
      setMutationError('Network object requires name and at least one value.')
      setMutationSuccess(null)
      return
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
    try {
      if (networkForm.id === null) {
        await apiRequest({
          session,
          method: 'POST',
          path: `/api/organizations/${encodeURIComponent(session.organizationId)}/objects/network`,
          body: payload,
        })
        setMutationSuccess('Network object created.')
      } else {
        await apiRequest({
          session,
          method: 'PUT',
          path: `/api/organizations/${encodeURIComponent(session.organizationId)}/objects/network/${encodeURIComponent(networkForm.id)}`,
          body: payload,
        })
        setMutationSuccess('Network object updated.')
      }
      resetNetworkForm()
      await refreshReadOnlyData()
    } catch (error) {
      setMutationError(formatMutationError(error))
    } finally {
      setIsMutating(false)
    }
  }

  async function deleteNetworkObject(id: string): Promise<void> {
    if (session === null) {
      return
    }
    if (!window.confirm('Delete this network object?')) {
      return
    }
    setIsMutating(true)
    setMutationError(null)
    setMutationSuccess(null)
    try {
      await apiRequest<void>({
        session,
        method: 'DELETE',
        path: `/api/organizations/${encodeURIComponent(session.organizationId)}/objects/network/${encodeURIComponent(id)}`,
      })
      if (networkForm.id === id) {
        resetNetworkForm()
      }
      setMutationSuccess('Network object deleted.')
      await refreshReadOnlyData()
    } catch (error) {
      setMutationError(formatMutationError(error))
    } finally {
      setIsMutating(false)
    }
  }

  async function submitServiceObject(): Promise<void> {
    if (session === null) {
      return
    }
    const ports = parseListInput(serviceForm.portsText)
    if (serviceForm.name.trim() === '' || ports.length === 0) {
      setMutationError('Service object requires name and at least one port.')
      setMutationSuccess(null)
      return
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
    try {
      if (serviceForm.id === null) {
        await apiRequest({
          session,
          method: 'POST',
          path: `/api/organizations/${encodeURIComponent(session.organizationId)}/objects/service`,
          body: payload,
        })
        setMutationSuccess('Service object created.')
      } else {
        await apiRequest({
          session,
          method: 'PUT',
          path: `/api/organizations/${encodeURIComponent(session.organizationId)}/objects/service/${encodeURIComponent(serviceForm.id)}`,
          body: payload,
        })
        setMutationSuccess('Service object updated.')
      }
      resetServiceForm()
      await refreshReadOnlyData()
    } catch (error) {
      setMutationError(formatMutationError(error))
    } finally {
      setIsMutating(false)
    }
  }

  async function deleteServiceObject(id: string): Promise<void> {
    if (session === null) {
      return
    }
    if (!window.confirm('Delete this service object?')) {
      return
    }
    setIsMutating(true)
    setMutationError(null)
    setMutationSuccess(null)
    try {
      await apiRequest<void>({
        session,
        method: 'DELETE',
        path: `/api/organizations/${encodeURIComponent(session.organizationId)}/objects/service/${encodeURIComponent(id)}`,
      })
      if (serviceForm.id === id) {
        resetServiceForm()
      }
      setMutationSuccess('Service object deleted.')
      await refreshReadOnlyData()
    } catch (error) {
      setMutationError(formatMutationError(error))
    } finally {
      setIsMutating(false)
    }
  }

  async function submitRule(): Promise<void> {
    if (session === null) {
      return
    }

    const priorityValue = Number.parseInt(ruleForm.priority, 10)
    if (Number.isNaN(priorityValue)) {
      setMutationError('Rule priority must be a valid integer.')
      setMutationSuccess(null)
      return
    }

    const payload = {
      id: ruleForm.id ?? undefined,
      priority: priorityValue,
      table: ruleForm.table.trim(),
      chain: ruleForm.chain.trim(),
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
    try {
      if (ruleForm.id === null) {
        await apiRequest({
          session,
          method: 'POST',
          path: `/api/organizations/${encodeURIComponent(session.organizationId)}/rules`,
          body: payload,
        })
        setMutationSuccess('Rule created.')
      } else {
        await apiRequest({
          session,
          method: 'PUT',
          path: `/api/organizations/${encodeURIComponent(session.organizationId)}/rules/${encodeURIComponent(ruleForm.id)}`,
          body: payload,
        })
        setMutationSuccess('Rule updated.')
      }
      resetRuleForm()
      await refreshReadOnlyData()
    } catch (error) {
      setMutationError(formatMutationError(error))
    } finally {
      setIsMutating(false)
    }
  }

  async function deleteRule(id: string): Promise<void> {
    if (session === null) {
      return
    }
    if (!window.confirm('Delete this rule?')) {
      return
    }
    setIsMutating(true)
    setMutationError(null)
    setMutationSuccess(null)
    try {
      await apiRequest<void>({
        session,
        method: 'DELETE',
        path: `/api/organizations/${encodeURIComponent(session.organizationId)}/rules/${encodeURIComponent(id)}`,
      })
      if (ruleForm.id === id) {
        resetRuleForm()
      }
      setMutationSuccess('Rule deleted.')
      await refreshReadOnlyData()
    } catch (error) {
      setMutationError(formatMutationError(error))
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
      action: item.action,
      description: item.description ?? '',
    })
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

  if (session === null) {
    return (
      <main className="app">
        <header className="hero">
          <h1>NetControl UI Login</h1>
          <p>
            Enter a management token to connect this UI to the control plane API.
          </p>
        </header>

        <section className="panel form-panel">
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

          {loginError !== null && <p className="error-text">{loginError}</p>}

          <button type="button" disabled={isLoggingIn} onClick={() => void handleLogin()}>
            {isLoggingIn ? 'Connecting...' : 'Connect'}
          </button>
        </section>
      </main>
    )
  }

  return (
    <main className="app">
      <header className="hero">
        <h1>NetControl UI</h1>
        <p>
          Connected to management API. Read-only operational views are available.
        </p>
      </header>

      <section className="panel">
        <h2>Session</h2>
        <ul>
          <li>
            <strong>API base URL:</strong> <code>{session.apiBaseUrl}</code>
          </li>
          <li>
            <strong>Organization ID:</strong> <code>{session.organizationId}</code>
          </li>
          <li>
            <strong>Token:</strong> connected
          </li>
        </ul>
        <div className="action-row">
          <button type="button" disabled={isRefreshing} onClick={() => void refreshReadOnlyData()}>
            {isRefreshing ? 'Refreshing...' : 'Refresh read-only data'}
          </button>
          <button type="button" onClick={handleLogout}>
            Logout
          </button>
        </div>
        {lastRefreshAt !== null && (
          <p className="meta-text">
            Last refresh: <code>{lastRefreshAt}</code>
          </p>
        )}
      </section>

      {readOnlyError !== null && (
        <section className="panel error-panel">
          <h2>Read-only data load error</h2>
          <p className="error-text">{readOnlyError}</p>
        </section>
      )}

      {mutationError !== null && (
        <section className="panel error-panel">
          <h2>Write operation failed</h2>
          <p className="error-text">{mutationError}</p>
        </section>
      )}

      {mutationSuccess !== null && (
        <section className="panel success-panel">
          <h2>Write operation completed</h2>
          <p className="success-text">{mutationSuccess}</p>
        </section>
      )}

      <nav className="tab-nav">
        <button
          type="button"
          className={activeView === 'objects' ? 'tab active' : 'tab'}
          onClick={() => setActiveView('objects')}
        >
          Objects
        </button>
        <button
          type="button"
          className={activeView === 'rules' ? 'tab active' : 'tab'}
          onClick={() => setActiveView('rules')}
        >
          Rules
        </button>
        <button
          type="button"
          className={activeView === 'policy' ? 'tab active' : 'tab'}
          onClick={() => setActiveView('policy')}
        >
          Generated policy
        </button>
        <button
          type="button"
          className={activeView === 'diagnostics' ? 'tab active' : 'tab'}
          onClick={() => setActiveView('diagnostics')}
        >
          Diagnostics
        </button>
        <button
          type="button"
          className={activeView === 'audit' ? 'tab active' : 'tab'}
          onClick={() => setActiveView('audit')}
        >
          Audit/events
        </button>
      </nav>

      {activeView === 'objects' && (
        <section className="panel">
          <h2>{networkForm.id === null ? 'Create network object' : 'Edit network object'}</h2>
          <div className="crud-form-grid">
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
          <div className="action-row">
            <button type="button" disabled={isMutating} onClick={() => void submitNetworkObject()}>
              {isMutating ? 'Saving...' : networkForm.id === null ? 'Create network object' : 'Update network object'}
            </button>
            {networkForm.id !== null && (
              <button type="button" onClick={resetNetworkForm}>
                Cancel edit
              </button>
            )}
          </div>

          <h2>Network objects ({networkObjects.length})</h2>
          <table className="data-table">
            <thead>
              <tr>
                <th>Name</th>
                <th>Type</th>
                <th>Values</th>
                <th>Actions</th>
              </tr>
            </thead>
            <tbody>
              {networkObjects.map((item) => (
                <tr key={item.id}>
                  <td>{item.name}</td>
                  <td>{item.type}</td>
                  <td>{item.values.join(', ')}</td>
                  <td>
                    <div className="action-row compact">
                      <button type="button" onClick={() => startEditNetworkObject(item)}>
                        Edit
                      </button>
                      <button type="button" onClick={() => void deleteNetworkObject(item.id)}>
                        Delete
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
              {networkObjects.length === 0 && (
                <tr>
                  <td colSpan={4} className="empty-cell">
                    No network objects found.
                  </td>
                </tr>
              )}
            </tbody>
          </table>

          <h2>{serviceForm.id === null ? 'Create service object' : 'Edit service object'}</h2>
          <div className="crud-form-grid">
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
          <div className="action-row">
            <button type="button" disabled={isMutating} onClick={() => void submitServiceObject()}>
              {isMutating ? 'Saving...' : serviceForm.id === null ? 'Create service object' : 'Update service object'}
            </button>
            {serviceForm.id !== null && (
              <button type="button" onClick={resetServiceForm}>
                Cancel edit
              </button>
            )}
          </div>

          <h2>Service objects ({serviceObjects.length})</h2>
          <table className="data-table">
            <thead>
              <tr>
                <th>Name</th>
                <th>Protocol</th>
                <th>Ports</th>
                <th>Actions</th>
              </tr>
            </thead>
            <tbody>
              {serviceObjects.map((item) => (
                <tr key={item.id}>
                  <td>{item.name}</td>
                  <td>{item.protocol}</td>
                  <td>{item.ports.join(', ')}</td>
                  <td>
                    <div className="action-row compact">
                      <button type="button" onClick={() => startEditServiceObject(item)}>
                        Edit
                      </button>
                      <button type="button" onClick={() => void deleteServiceObject(item.id)}>
                        Delete
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
              {serviceObjects.length === 0 && (
                <tr>
                  <td colSpan={4} className="empty-cell">
                    No service objects found.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </section>
      )}

      {activeView === 'rules' && (
        <section className="panel">
          <h2>{ruleForm.id === null ? 'Create rule' : 'Edit rule'}</h2>
          <div className="crud-form-grid">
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
          <div className="action-row">
            <button type="button" disabled={isMutating} onClick={() => void submitRule()}>
              {isMutating ? 'Saving...' : ruleForm.id === null ? 'Create rule' : 'Update rule'}
            </button>
            {ruleForm.id !== null && (
              <button type="button" onClick={resetRuleForm}>
                Cancel edit
              </button>
            )}
          </div>

          <h2>Rules ({rules.length})</h2>
          <table className="data-table">
            <thead>
              <tr>
                <th>Priority</th>
                <th>Chain</th>
                <th>Source</th>
                <th>Destination</th>
                <th>Service</th>
                <th>Action</th>
                <th>Actions</th>
              </tr>
            </thead>
            <tbody>
              {rules.map((rule) => (
                <tr key={rule.id}>
                  <td>{rule.priority}</td>
                  <td>{rule.chain}</td>
                  <td>{formatObjectRef(rule.source)}</td>
                  <td>{formatObjectRef(rule.destination)}</td>
                  <td>{formatObjectRef(rule.service)}</td>
                  <td>{rule.action}</td>
                  <td>
                    <div className="action-row compact">
                      <button type="button" onClick={() => startEditRule(rule)}>
                        Edit
                      </button>
                      <button type="button" onClick={() => void deleteRule(rule.id)}>
                        Delete
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
              {rules.length === 0 && (
                <tr>
                  <td colSpan={7} className="empty-cell">
                    No rules found.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </section>
      )}

      {activeView === 'policy' && (
        <section className="panel">
          <h2>Generated policy (dry-run)</h2>
          {dryRun?.policy !== undefined ? (
            <pre className="json-block">{JSON.stringify(dryRun.policy, null, 2)}</pre>
          ) : (
            <p className="meta-text">No policy payload available.</p>
          )}
        </section>
      )}

      {activeView === 'diagnostics' && (
        <section className="panel">
          <h2>Policy diagnostics</h2>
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
      )}

      {activeView === 'audit' && (
        <section className="panel">
          <h2>Audit/events</h2>
          <p className="meta-text">
            Basic audit/event timeline will be implemented in the next UI item.
          </p>
        </section>
      )}

      <section className="panel">
        <h2>Remaining UI milestones</h2>
        <ol>
          {nextMilestones.map((item) => (
            <li key={item}>{item}</li>
          ))}
        </ol>
      </section>
    </main>
  )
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

function formatMutationError(error: unknown): string {
  if (error instanceof ApiRequestError) {
    return `${error.code}: ${error.message}`
  }
  return 'write request failed'
}

function formatObjectRef(ref: { type: string; value: string }): string {
  if (ref.value.trim() === '') {
    return ref.type
  }
  return `${ref.type}:${ref.value}`
}

export default App
