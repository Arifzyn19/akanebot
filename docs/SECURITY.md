# SECURITY.md

## Threat model
Protect linked WhatsApp sessions, API credentials, operator actions, group members' data and host infrastructure from compromised plugins, leaked credentials, malicious inputs and accidental misuse.

## Mandatory controls
- Bind management API to loopback by default; require explicit configuration for public exposure.
- TLS at the public edge; document reverse-proxy deployment.
- API key hashing, scopes, rotation, expiry and revocation.
- Optional IP allow-list for management endpoints.
- Pairing QR and sensitive session state must never appear in ordinary logs.
- Redact message content and personal identifiers by default.
- Validate uploads, MIME types, file sizes and destinations.
- Apply rate limits and per-session concurrency limits.
- Use context deadlines for HTTP, plugin and database operations.
- Audit sensitive actions: session lifecycle, message sends, plugin changes, API key changes and group administration.
- Graceful shutdown and secure file permissions.
- Dependency scanning and pinned/reproducible builds.

## Explicitly prohibited design shortcuts
- Unrestricted shell execution through bot commands or API.
- Arbitrary JavaScript/Go evaluation in production.
- Authentication secrets in URLs.
- Disabling TLS verification.
- Sending unsolicited bulk messages or implementing ban-evasion logic.

## Operational checklist
- Store secrets in environment variables or a secret manager.
- Back up PostgreSQL and test restoration.
- Keep the host OS and dependencies patched.
- Expose only required ports.
- Review plugin permissions before enabling.
- Provide a data-retention and deletion policy.
