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

## Security
- External plugin runs with least privilege and separate process identity where possible.
- No direct database access by default.
- No arbitrary filesystem access by default.
- Apply timeouts, payload limits, concurrency caps and audit logs.
- Validate all plugin responses.
- Disable plugins that repeatedly fail health checks, with an auditable reason.
- Never allow a plugin to request or receive raw device credentials.
