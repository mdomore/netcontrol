import './App.css'
import { appConfig } from './app/config'

function App() {
  const nextMilestones = [
    'Add token-based login/session flow for management API usage',
    'Build read-only pages: objects, rules, generated policy, diagnostics',
    'Implement CRUD forms for network/service objects and rules',
    'Add clear handling for LOCKOUT_RISK_DETECTED and reference conflicts',
    'Add management audit/events view',
  ]

  return (
    <main className="app">
      <header className="hero">
        <h1>NetControl UI Foundation</h1>
        <p>
          React + TypeScript + Vite scaffold ready for management UI
          implementation.
        </p>
      </header>

      <section className="panel">
        <h2>Runtime config</h2>
        <ul>
          <li>
            <strong>API base URL:</strong> <code>{appConfig.apiBaseUrl}</code>
          </li>
          <li>
            <strong>Organization ID:</strong> <code>{appConfig.organizationId}</code>
          </li>
        </ul>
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

export default App
