import { useEffect, useState } from 'react'
import {
  api,
  apiBase,
  eventsSocket,
  type ApiKey,
  type CreatedKey,
  type Metrics,
  type Plugin,
  type Session,
} from './api'
import { MaskedKey, Metric, Panel, StateBadge } from './ui'

const TOKEN_KEY = 'akane.token'

// The token is kept in sessionStorage (per tab, cleared on close) so a reload
// does not force re-entry, but it never persists like a long-lived credential.
function loadToken(): string {
  return sessionStorage.getItem(TOKEN_KEY) ?? ''
}

export default function App() {
  const [token, setToken] = useState(loadToken)
  const [draft, setDraft] = useState('')
  const [error, setError] = useState('')

  if (!token) {
    return (
      <main className="center">
        <form
          className="login"
          onSubmit={(e) => {
            e.preventDefault()
            if (!draft.trim()) return
            sessionStorage.setItem(TOKEN_KEY, draft.trim())
            setToken(draft.trim())
          }}
        >
          <h1>AkaneBot</h1>
          <p>
            API: <code>{apiBase}</code>
          </p>
          <input
            type="password"
            placeholder="API key"
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            autoFocus
          />
          <button type="submit">Connect</button>
          {error && <p className="error">{error}</p>}
        </form>
      </main>
    )
  }

  return (
    <Dashboard
      token={token}
      onLogout={() => {
        sessionStorage.removeItem(TOKEN_KEY)
        setToken('')
      }}
      onAuthError={(msg) => setError(msg)}
    />
  )
}

function Dashboard(props: { token: string; onLogout: () => void; onAuthError: (m: string) => void }) {
  const { token } = props
  const [sessions, setSessions] = useState<Session[]>([])
  const [plugins, setPlugins] = useState<Plugin[]>([])
  const [keys, setKeys] = useState<ApiKey[]>([])
  const [metrics, setMetrics] = useState<Metrics | null>(null)
  const [version, setVersion] = useState('')
  const [pairing, setPairing] = useState<Record<string, string>>({})
  const [events, setEvents] = useState<string[]>([])
  const [newKey, setNewKey] = useState<CreatedKey | null>(null)
  const [lastError, setLastError] = useState('')

  const fail = (e: unknown) => {
    const msg = e instanceof Error ? e.message : String(e)
    setLastError(msg)
    if (msg.toLowerCase().includes('unauthorized')) props.onAuthError(msg)
  }

  const refreshSessions = () =>
    api.sessions(token).then((r) => setSessions(r.sessions)).catch(fail)
  const refreshPlugins = () =>
    api.plugins(token).then((r) => setPlugins(r.plugins)).catch(fail)
  const refreshKeys = () => api.keys(token).then((r) => setKeys(r.keys)).catch(fail)
  const refreshMetrics = () => api.metrics().then(setMetrics).catch(fail)

  useEffect(() => {
    void refreshSessions()
    void refreshPlugins()
    void refreshKeys()
    void refreshMetrics()
    api.version().then((v) => setVersion(v.version)).catch(() => {})
    const timer = setInterval(refreshMetrics, 5000)
    return () => clearInterval(timer)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useEffect(() => {
    let ws: WebSocket | null = null
    let stopped = false
    eventsSocket(token, ['message', 'connection', 'group', 'receipt'])
      .then((socket) => {
        if (stopped) {
          socket.close()
          return
        }
        ws = socket
        socket.onmessage = (msg) => {
          try {
            const env = JSON.parse(msg.data as string) as { type?: string }
            setEvents((prev) => [`${new Date().toLocaleTimeString()} ${env.type ?? 'event'}`, ...prev].slice(0, 20))
          } catch {
            /* ignore malformed frames */
          }
        }
      })
      .catch(() => {})
    return () => {
      stopped = true
      ws?.close()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [token])

  const fetchPairing = (id: string) =>
    api
      .pairing(token, id)
      .then((p) => setPairing((prev) => ({ ...prev, [id]: p.code ?? '' })))
      .catch(fail)

  return (
    <div className="app">
      <header>
        <h1>AkaneBot</h1>
        <span className="muted">{version || apiBase}</span>
        <button className="ghost" onClick={props.onLogout}>
          Logout
        </button>
      </header>
      {lastError && <p className="error">{lastError}</p>}

      <section className="grid">
        <Panel title="Runtime" actions={<button onClick={refreshMetrics}>Refresh</button>}>
          {metrics ? (
            <div className="metrics">
              <Metric label="Uptime" value={`${Math.floor(metrics.uptime_seconds / 60)}m`} />
              <Metric label="Sessions" value={`${metrics.sessions.connected ?? 0}/${metrics.sessions.total ?? 0}`} />
              <Metric label="Processed" value={metrics.dispatcher.processed ?? 0} />
              <Metric label="Failed" value={metrics.dispatcher.failed ?? 0} />
              <Metric label="Jobs running" value={metrics.jobs.running ?? 0} />
              <Metric label="WS clients" value={metrics.websocket_clients} />
              <Metric label="Goroutines" value={metrics.goroutines} />
              <Metric label="Heap" value={`${Math.round(metrics.heap_alloc_bytes / 1024 / 1024)} MiB`} />
            </div>
          ) : (
            <p className="muted">No metrics yet.</p>
          )}
        </Panel>

        <Panel
          title="Sessions"
          actions={
            <button
              onClick={() =>
                api.createSession(token).then(refreshSessions).catch(fail)
              }
            >
              New session
            </button>
          }
        >
          {sessions.length === 0 && <p className="muted">No sessions.</p>}
          {sessions.map((s) => (
            <div className="row" key={s.id}>
              <div>
                <div className="mono">{s.jid ?? s.id}</div>
                <StateBadge state={s.state} />
                {pairing[s.id] && <pre className="qr">{pairing[s.id]}</pre>}
              </div>
              <div className="actions">
                <button onClick={() => fetchPairing(s.id)}>QR</button>
                <button onClick={() => api.connectSession(token, s.id).then(refreshSessions).catch(fail)}>
                  Connect
                </button>
                <button onClick={() => api.disconnectSession(token, s.id).then(refreshSessions).catch(fail)}>
                  Disconnect
                </button>
                <button
                  className="danger"
                  onClick={() =>
                    api
                      .deleteSession(token, s.id)
                      .then(refreshSessions)
                      .catch(fail)
                  }
                >
                  Delete
                </button>
              </div>
            </div>
          ))}
        </Panel>

        <Panel
          title="API keys"
          actions={
            <button
              onClick={() =>
                api
                  .createKey(token, [])
                  .then((created) => {
                    setNewKey(created)
                    return refreshKeys()
                  })
                  .catch(fail)
              }
            >
              Create key
            </button>
          }
        >
          {newKey && (
            <div className="secret">
              <p>Copy the secret now. It is shown once.</p>
              <MaskedKey value={newKey.secret} />
              <button className="ghost" onClick={() => setNewKey(null)}>
                Dismiss
              </button>
            </div>
          )}
          {keys.map((k) => (
            <div className="row" key={k.id}>
              <div>
                <span className="mono">{k.prefix}…</span>
                <span className="muted"> {k.scopes.join(', ')}</span>
                {k.revoked_at && <span className="muted"> (revoked)</span>}
              </div>
              {!k.revoked_at && (
                <button className="danger" onClick={() => api.revokeKey(token, k.id).then(refreshKeys).catch(fail)}>
                  Revoke
                </button>
              )}
            </div>
          ))}
        </Panel>

        <Panel title="Plugins">
          {plugins.length === 0 && <p className="muted">No plugins registered.</p>}
          {plugins.map((p) => (
            <div className="row" key={p.id}>
              <div>
                <span className="mono">{p.id}</span> <span className="muted">{p.version}</span>
                <StateBadge state={p.state} />
              </div>
              <div className="actions">
                {p.state === 'enabled' ? (
                  <button onClick={() => api.pluginAction(token, p.id, 'disable').then(refreshPlugins).catch(fail)}>
                    Disable
                  </button>
                ) : (
                  <button onClick={() => api.pluginAction(token, p.id, 'enable').then(refreshPlugins).catch(fail)}>
                    Enable
                  </button>
                )}
                <button onClick={() => api.pluginAction(token, p.id, 'reload').then(refreshPlugins).catch(fail)}>
                  Reload
                </button>
              </div>
            </div>
          ))}
        </Panel>

        <Panel title="Live events">
          {events.length === 0 && <p className="muted">Waiting for events…</p>}
          <ul className="events">
            {events.map((e, i) => (
              <li key={i} className="mono">
                {e}
              </li>
            ))}
          </ul>
        </Panel>
      </section>
    </div>
  )
}
