// Typed client for the AkaneBot REST API. The token is held in memory only
// (never localStorage), so a reload asks for it again.
export type Session = {
  id: string
  state: string
  jid?: string
  since?: string
}

export type Pairing = { code?: string; done: boolean }

export type Plugin = {
  id: string
  name?: string
  version?: string
  state: string
  reason?: string
}

export type Metrics = {
  uptime_seconds: number
  go_version: string
  goroutines: number
  sessions: Record<string, number>
  dispatcher: Record<string, number>
  jobs: Record<string, number>
  plugins: Record<string, number>
  websocket_clients: number
  heap_alloc_bytes: number
}

export type ApiKey = {
  id: string
  prefix: string
  scopes: string[]
  created_at: string
  expires_at?: string
  last_used_at?: string
  revoked_at?: string
}

export type CreatedKey = { key: ApiKey; secret: string }

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

// The API base URL: overridable at build time, loopback by default.
const base = (import.meta.env.VITE_API_BASE as string | undefined) ?? 'http://127.0.0.1:8090'

export const apiBase = base.replace(/\/$/, '')

async function request<T>(token: string, path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers)
  headers.set('Authorization', `Bearer ${token}`)
  if (init.body) headers.set('Content-Type', 'application/json')
  const resp = await fetch(`${apiBase}${path}`, { ...init, headers })
  if (resp.status === 204) return undefined as T
  const body = await resp.json().catch(() => ({}))
  if (!resp.ok) {
    const message = body?.error?.message ?? resp.statusText
    throw new ApiError(resp.status, message)
  }
  return body as T
}

export const api = {
  sessions: (t: string) => request<{ sessions: Session[] }>(t, '/api/v1/sessions'),
  createSession: (t: string) =>
    request<Session>(t, '/api/v1/sessions', { method: 'POST' }),
  deleteSession: (t: string, id: string) =>
    request<void>(t, `/api/v1/sessions/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  connectSession: (t: string, id: string) =>
    request<Session>(t, `/api/v1/sessions/${encodeURIComponent(id)}/connect`, { method: 'POST' }),
  disconnectSession: (t: string, id: string) =>
    request<Session>(t, `/api/v1/sessions/${encodeURIComponent(id)}/disconnect`, { method: 'POST' }),
  pairing: (t: string, id: string) =>
    request<Pairing>(t, `/api/v1/sessions/${encodeURIComponent(id)}/pairing`),
  sendMessage: (t: string, id: string, chat: string, text: string) =>
    request<{ message_id: string; sent_at: string }>(
      t,
      `/api/v1/sessions/${encodeURIComponent(id)}/messages`,
      { method: 'POST', body: JSON.stringify({ chat, text }) },
    ),
  plugins: (t: string) => request<{ plugins: Plugin[] }>(t, '/api/v1/plugins'),
  pluginAction: (t: string, id: string, action: 'enable' | 'disable' | 'reload') =>
    request<void>(t, `/api/v1/plugins/${encodeURIComponent(id)}/${action}`, { method: 'POST' }),
  settings: (t: string) => request<{ settings: Record<string, unknown> }>(t, '/api/v1/settings'),
  patchSettings: (t: string, patch: Record<string, unknown>) =>
    request<{ settings: Record<string, unknown> }>(t, '/api/v1/settings', {
      method: 'PATCH',
      body: JSON.stringify({ settings: patch }),
    }),
  keys: (t: string) => request<{ keys: ApiKey[] }>(t, '/api/v1/keys'),
  createKey: (t: string, scopes: string[], expiresAt?: string) =>
    request<CreatedKey>(t, '/api/v1/keys', {
      method: 'POST',
      body: JSON.stringify({ scopes, expires_at: expiresAt ?? '' }),
    }),
  revokeKey: (t: string, id: string) =>
    request<void>(t, `/api/v1/keys/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  metrics: async (): Promise<Metrics> => {
    const resp = await fetch(`${apiBase}/metrics`)
    if (!resp.ok) throw new ApiError(resp.status, resp.statusText)
    return (await resp.json()) as Metrics
  },
  version: async (): Promise<{ version: string }> => {
    const resp = await fetch(`${apiBase}/version`)
    if (!resp.ok) throw new ApiError(resp.status, resp.statusText)
    return (await resp.json()) as { version: string }
  },
  ticket: (t: string, topics: string[]) =>
    request<{ ticket: string; expires_at: string; topics: string[] }>(t, '/api/v1/events/ticket', {
      method: 'POST',
      body: JSON.stringify({ topics }),
    }),
}

// eventsSocket opens the authenticated WebSocket. Browsers cannot set headers
// on WebSocket, so the one-time ticket goes in the bearer-compatible handshake:
// the server reads it from the Authorization header, which the browser sends
// only for subprotocols -- so the ticket is passed as a subprotocol token.
export function eventsSocket(token: string, topics: string[]): Promise<WebSocket> {
  return api.ticket(token, topics).then(({ ticket }) => {
    const url = apiBase.replace(/^http/, 'ws') + '/api/v1/events'
    const ws = new WebSocket(url, [`ticket.${ticket}`])
    return ws
  })
}
