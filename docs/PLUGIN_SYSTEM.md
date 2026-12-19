# PLUGIN_SYSTEM.md

## Hybrid model
AkaneBot supports three extension modes, introduced in stages.

### 1. Built-in modules
Compiled into the main binary. Best for core features and trusted first-party modules. Registration is explicit; no runtime hot-unload promise.

### 2. External plugins
Run as separate processes or services and communicate through a versioned RPC/HTTP contract. This is the primary portable extension mechanism. Each plugin has a manifest, health check, timeout, declared permissions and lifecycle state.

### 3. Scripting-ready runtime
Keep a stable host API boundary so a scripting runtime (Lua, WASM or another reviewed runtime) can be added later. Do not select or embed a runtime until a concrete use case and threat model are approved.

## Manifest fields
- `id`, `name`, `version`, `description`
- `api_version`
- `entrypoint` or endpoint configuration
- `capabilities`
- `permissions`
- `config_schema`
- `healthcheck`
- optional compatibility constraints

## Capability examples
- `message.send`
- `message.read_metadata`
- `group.read`
- `group.manage`
- `session.read`
- `scheduler.register`

Capabilities are granted by the owner and checked on every privileged host call.

## Implementation status (Phase 06)

Transport: HTTP/JSON on loopback (ADR 0003). Contract prefix `/v1`.

| Endpoint | Method | Purpose |
| --- | --- | --- |
| `/v1/manifest` | GET | Declared manifest; unknown fields rejected |
| `/v1/health` (or manifest `healthcheck`) | GET | 2xx = healthy |
| `/v1/invoke` | POST | `{"action": "...", "payload": {...}}` |

Enforced limits: request timeout 5s, response/request body 1 MiB, 4 concurrent calls per plugin, health poll every 30s, disable after 3 consecutive failures. Endpoints must be loopback `http`/`https`, no credentials, query or fragment.

Validation: plugin IDs `^[a-z][a-z0-9._-]{1,63}$`, semver versions, `api_version` must equal the host's (`1`), permissions must appear in the closed allow-list, no duplicates, `config_schema` ≤ 32 KiB, `healthcheck` a simple absolute path.

Approval: a plugin declaring any permission registers as `pending_approval` and cannot be enabled until an operator approves its ID (`plugins.approved`). Reload re-reads the manifest; new permissions drop the plugin back to `pending_approval`, and an ID change is rejected.

Failure containment: enable failure, transport timeout, malformed JSON, oversized body and repeated health failures only change plugin state (`failed`/`disabled`). They never propagate as panics or exit the host.

Host calls: plugins reach the host only through `plugins.Gateway`, which re-checks grants on every call (`message.send` today). There is no database handle, filesystem API, session store or device credential exposure.

Audit: `enable`, `disable`, `reload`, `approve` and `auto_disable` emit a structured log record plus an optional audit sink (`plugin.AuditEvent`).

Sample: `plugins/examples/echo-go` (`go run ./plugins/examples/echo-go -addr 127.0.0.1:9100`).

Scripting runtime remains a documented extension point; nothing is embedded in this phase.

## Security
- External plugin runs with least privilege and separate process identity where possible.
- No direct database access by default.
- No arbitrary filesystem access by default.
- Apply timeouts, payload limits, concurrency caps and audit logs.
- Validate all plugin responses.
- Disable plugins that repeatedly fail health checks, with an auditable reason.
- Never allow a plugin to request or receive raw device credentials.
