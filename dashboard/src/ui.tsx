import { useState, type ReactNode } from 'react'

// Small presentational building blocks; no design-system dependency.

export function Panel(props: { title: string; actions?: ReactNode; children: ReactNode }) {
  return (
    <section className="panel">
      <header className="panel-head">
        <h2>{props.title}</h2>
        {props.actions}
      </header>
      {props.children}
    </section>
  )
}

export function Metric(props: { label: string; value: ReactNode }) {
  return (
    <div className="metric">
      <span className="muted">{props.label}</span>
      <strong>{props.value}</strong>
    </div>
  )
}

// StateBadge maps the closed API state set to a color class.
export function StateBadge(props: { state: string }) {
  const tone =
    props.state === 'connected' || props.state === 'enabled'
      ? 'ok'
      : props.state === 'pairing' || props.state === 'connecting'
        ? 'warn'
        : props.state === 'logged_out' || props.state === 'disabled'
          ? 'bad'
          : 'idle'
  return <span className={`badge ${tone}`}>{props.state}</span>
}

// MaskedKey reveals a secret only on demand, so it does not sit on screen.
export function MaskedKey(props: { value: string }) {
  const [shown, setShown] = useState(false)
  return (
    <div className="masked">
      <code>{shown ? props.value : '••••••••••••••••'}</code>
      <button className="ghost" onClick={() => setShown(!shown)}>
        {shown ? 'Hide' : 'Reveal'}
      </button>
    </div>
  )
}
