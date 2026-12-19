# Phase 06 — Hybrid plugin foundation

Implement the hybrid plugin architecture in `docs/PLUGIN_SYSTEM.md`.

Stage A: built-in module registry and lifecycle.
Stage B: versioned external plugin manifest and HTTP/RPC contract (select transport based on Phase 00 ADR).
Stage C: sample external plugin, health checks, timeouts, payload limits and capability-scoped host calls.

Requirements:
- Validate plugin IDs, versions, API compatibility and declared permissions.
- Owner approval required for privileged capabilities.
- No default direct database/filesystem access.
- Audit enable/disable/reload operations.
- External plugin failures must not crash the core process.
- Keep scripting runtime as a documented future extension point; do not embed one in this phase.

Add contract tests and malicious/invalid manifest tests. Stop after report.
