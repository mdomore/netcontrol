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

const storageKey = 'netcontrol-ui-session'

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

  const nextMilestones = [
    'Implement CRUD forms for network/service objects and rules',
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
          <h2>Network objects ({networkObjects.length})</h2>
          <table className="data-table">
            <thead>
              <tr>
                <th>Name</th>
                <th>Type</th>
                <th>Values</th>
              </tr>
            </thead>
            <tbody>
              {networkObjects.map((item) => (
                <tr key={item.id}>
                  <td>{item.name}</td>
                  <td>{item.type}</td>
                  <td>{item.values.join(', ')}</td>
                </tr>
              ))}
              {networkObjects.length === 0 && (
                <tr>
                  <td colSpan={3} className="empty-cell">
                    No network objects found.
                  </td>
                </tr>
              )}
            </tbody>
          </table>

          <h2>Service objects ({serviceObjects.length})</h2>
          <table className="data-table">
            <thead>
              <tr>
                <th>Name</th>
                <th>Protocol</th>
                <th>Ports</th>
              </tr>
            </thead>
            <tbody>
              {serviceObjects.map((item) => (
                <tr key={item.id}>
                  <td>{item.name}</td>
                  <td>{item.protocol}</td>
                  <td>{item.ports.join(', ')}</td>
                </tr>
              ))}
              {serviceObjects.length === 0 && (
                <tr>
                  <td colSpan={3} className="empty-cell">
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
                </tr>
              ))}
              {rules.length === 0 && (
                <tr>
                  <td colSpan={6} className="empty-cell">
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

function formatObjectRef(ref: { type: string; value: string }): string {
  if (ref.value.trim() === '') {
    return ref.type
  }
  return `${ref.type}:${ref.value}`
}

export default App
