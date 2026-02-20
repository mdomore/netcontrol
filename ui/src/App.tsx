import { useState, type Dispatch, type SetStateAction } from 'react'
import './App.css'
import { appConfig } from './app/config'
import { ApiRequestError, apiRequest } from './lib/api'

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

  const nextMilestones = [
    'Build read-only pages: objects, rules, generated policy, diagnostics',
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
        <h1>NetControl UI Foundation</h1>
        <p>
          Authenticated session active. Next priority items are listed below.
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
        <button type="button" onClick={handleLogout}>
          Logout
        </button>
      </section>

      <section className="panel">
        <h2>Planned next UI milestones</h2>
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

export default App
