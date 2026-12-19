# ADR 0003 — External plugin transport

Status: accepted (Phase 00)

## Context
Plugins must be portable across Linux/Windows without the Go `plugin` package, and must not get direct DB or filesystem access.

## Decision
External plugins are separate processes speaking **HTTP/JSON over loopback (TCP or Unix socket on Linux)** with a versioned contract prefix (`/v1/...`) and an explicit manifest.

- Manifest declares `id`, `version`, `api_version`, `entrypoint`/endpoint, `capabilities`, `permissions`, `config_schema`, `healthcheck`.
- Host→plugin: signed/hashed manifest check, request timeout (default 5s), payload size cap, concurrency cap per plugin.
- Plugin→host: capability-scoped calls validated against granted permissions on every call; responses schema-validated.
- Health checks with consecutive-failure threshold; failures disable the plugin with an audit record.
- No plugin receives device credentials, session stores, or raw DB handles.
- JSON-RPC over the same transport is allowed later without breaking the manifest.

## Consequences
- Process supervision (start/stop/reload) is the host's job; "reload" restarts the process.
- Plugins can be written in any language, but must implement the healthcheck and manifest.
