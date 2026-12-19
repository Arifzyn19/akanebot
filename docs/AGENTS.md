# AGENTS.md — Repository instructions

## Working rules
- Read PRODUCT, PRD, ARCHITECTURE, DATABASE, API_SPEC, PLUGIN_SYSTEM and SECURITY before implementation.
- Implement only the current phase. Do not start later-phase features early.
- Preserve existing working behavior; avoid broad rewrites without evidence.
- Prefer small, testable packages and explicit interfaces.
- Keep `whatsmeow` dependencies inside `internal/whatsapp`.
- Use context propagation, bounded concurrency and explicit timeouts.
- Do not commit secrets, real session databases, QR payloads or personal message dumps.
- Every behavior change requires tests.
- Update docs and OpenAPI whenever contracts change.
- Pin dependencies and verify current APIs from official docs before coding.
- Never add unsafe shell/eval commands, spam automation or ban-evasion features.

## Go standards
- Run `gofmt` and `go vet`.
- Prefer standard library unless a dependency has a clear benefit.
- Wrap errors with context; avoid swallowing errors.
- Do not use global mutable state for session or plugin state.
- Keep interfaces small and owned by the consumer.
- Ensure goroutines terminate on context cancellation.
- Use structured logs with redaction.

## Phase completion report
1. Scope completed.
2. Files created/changed.
3. Architecture decisions.
4. Tests and exact commands/results.
5. Risks or limitations.
6. Security review.
7. Remaining blockers.
8. Explicit go/no-go for next phase.
