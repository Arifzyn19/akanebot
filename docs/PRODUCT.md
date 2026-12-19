# PRODUCT.md — AkaneBot

## Product vision
AkaneBot is a self-hostable WhatsApp automation framework for personal, community and legitimate operational workflows. It provides a reliable WhatsApp connection layer, command system, extensible modules, automation and a complete programmatic API.

## Goals
1. Run on common operating systems and container environments.
2. Support multiple independent WhatsApp device sessions.
3. Provide a maintainable event, messaging and command pipeline.
4. Support safe extension through built-in and external plugins.
5. Expose operational capabilities through REST and WebSocket.
6. Keep dashboard development decoupled from the backend.

## Non-goals for the initial release
- Reimplementing WhatsApp protocol.
- Official WhatsApp Business Platform integration in the first milestone.
- Microservice deployment.
- Public multi-tenant SaaS billing.
- Arbitrary remote shell execution or unrestricted code evaluation.
- Spam, unsolicited bulk messaging, account-ban evasion or scraping private data.

## Primary users
- Self-hosters and developers.
- Small communities with permission-based bot automation.
- Operators managing one or more linked WhatsApp sessions.

## Core capabilities
- Pairing and lifecycle management for WhatsApp sessions.
- Multi-session support.
- Incoming event normalization and outgoing messaging.
- Command parsing, aliases, permissions and middleware.
- Group utilities and moderation features subject to WhatsApp capabilities.
- Plugin registration, lifecycle, permissions and configuration.
- REST API, WebSocket event stream, health and diagnostics.
- Scheduled automation with rate limits and audit records.

## Product principles
- Secure by default.
- API-first and dashboard-independent.
- Explicit permissions for sensitive actions.
- Observable, testable and portable.
- Graceful degradation when WhatsApp or third-party services are unavailable.
