# Phase 05 — Command framework

Implement command parser and dispatcher independent of WhatsApp transport.

Requirements:
- Prefix configuration, aliases, command metadata and categories.
- Quoted argument parsing and clear parse errors.
- Middleware: authorization, owner/admin role, group-only, cooldown, feature flag.
- Command context contains normalized event, session ID and capability-scoped services.
- Structured results and safe user-facing errors.
- Register a small sample set: help, ping, status and owner-only diagnostics.
- No shell execution, arbitrary eval or dangerous filesystem commands.

Test parser edge cases, middleware order, permission denial, cooldown and command isolation. Stop after report.
