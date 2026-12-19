# Phase 07 — Built-in modules

Implement modules incrementally, each behind the command/event/plugin contracts.

Suggested order:
1. Owner utilities: safe status, session info, diagnostics.
2. Group utilities: metadata, welcome/goodbye and permission-aware moderation actions.
3. Utility commands: basic converters/helpers that do not need external credentials.
4. Sticker/media features only after validating resource limits and library licensing.
5. AI and downloader integrations as optional provider adapters with explicit configuration.

For every module: document permissions, configuration, rate limits, failure modes and tests. Do not bundle unverified scraping endpoints or hard-code provider credentials. No spam features, unrestricted shell or eval. Stop after report.
