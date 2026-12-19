# ADR 0008 — Built-in module boundaries

Status: accepted (Phase 07)

## Context
Built-in modules (owner utilities, group utilities, notices, helpers) must extend the bot without weakening the Phase 05 command contract or the Phase 06 plugin isolation model. WhatsApp group operations are the first feature that needs the adapter from application code.

## Decision
- **Modules are registration functions**, not a new framework: `commands.RegisterOwner/RegisterGroup/RegisterUtility` add metadata + handlers to the existing registry. The plugin registry remains for compiled-in lifecycle modules; command modules need no lifecycle.
- **Capabilities stay narrow.** Group operations reach commands through `commands.GroupService` (`Info`, `Update`, `Leave`), implemented in `cmd/server` by adapting `whatsapp.GroupClient` resolved via `sessions.Manager.Client`. Handlers never see `whatsmeow`, the pool or the session manager.
- **Policy precedes the network.** Moderation checks, in order: group-only middleware, admin role, participant cap (5), bot-is-group-admin (from fresh info), self-target refusal, group-owner protection (except demote), then a 15s timeout.
- **Deny by default.** Group metadata is fetched fresh; no invite links, phone numbers or message bodies are exposed. Group subjects are collapsed to one line and truncated before replying.
- **Notices are events, not commands.** `groups.Notifier` reacts to join/leave events with operator templates, lists at most 5 participants, and sends through the messaging service (rate limits and retries apply). Empty template = disabled.
- **Deferred modules are documented, not stubbed:** stickers/media tools await resource-limit and library-licensing review; AI/downloader integrations await provider adapters with explicit configuration. No scraping endpoints or hard-coded credentials.

## Consequences
- Adding a module is one registration call; help output and role visibility update automatically.
- Group moderation depends on the adapter implementing `GroupClient`; a session without it gets a clear error, never a panic.
- Welcome/goodbye state is configuration-only; per-group overrides would need the API/settings layer (later phase).
- No persistent group tables yet: info is fetched on demand, which avoids storing member data we do not need.
