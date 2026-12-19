# ROADMAP.md

## Phase 00 — Specification and repository foundation
Freeze decisions, inspect dependency compatibility, create repository skeleton, coding standards and docs.

## Phase 01 — Core infrastructure
Configuration, logging, application bootstrap, PostgreSQL connection, migrations, health checks and graceful shutdown.

## Phase 02 — WhatsApp adapter
Integrate `whatsmeow` behind an internal interface; implement one-session pairing, connection lifecycle, event normalization and safe diagnostics.

## Phase 03 — Multi-session manager
Session registry, per-session lifecycle isolation, persistence, reconnect policy and integration tests.

## Phase 04 — Event and messaging engine
Normalized event bus, inbound pipeline, outbound messaging, media validation, idempotency and bounded workers.

## Phase 05 — Command framework
Parser, registry, aliases, permissions, middleware, cooldowns and command tests.

## Phase 06 — Plugin foundation
Built-in module registry, manifest validation, external plugin contract, sample plugin and capability enforcement.

## Phase 07 — Built-in modules
Implement selected modules incrementally: owner utilities, group utilities, moderation, welcome/goodbye, sticker/media tools and AI/provider integrations only when configured.

## Phase 08 — REST API and WebSocket
Authentication, scopes, handlers, OpenAPI, event subscriptions, backpressure and contract tests.

## Phase 09 — Automation
Scheduler, durable jobs, retries, idempotency and per-session rate controls.

## Phase 10 — Security and observability
Audit logs, metrics, redaction, abuse controls, dependency review and security tests.

## Phase 11 — Deployment and release
Native binaries, Docker, config examples, backup/restore, upgrade guide, release automation and acceptance testing.

## Phase gates
Every phase must end with: implementation summary, changed-file list, tests run, known limitations, security notes and a recommendation to proceed or fix blockers. Do not silently skip failing tests.
