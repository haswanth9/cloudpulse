# Changelog

## 1.0.0 — proposed

First portfolio release of the local CloudPulse observability stack. This entry is prepared for release approval.

- React and TypeScript monitoring console with dark and light themes, responsive layouts, a command palette, and clearly labeled simulated workspaces.
- Measured HTTP and Go runtime telemetry through OpenTelemetry, Kafka, and a bounded Go consumer.
- PostgreSQL history with versioned migrations, indexed time-range analytics, retention, and replay deduplication. Redis caches repeated queries and falls back to PostgreSQL when unavailable.
- Service monitoring for `cloudpulse-api`, threshold alerts with acknowledgement and resolution, structured operational events, and dependency health.
- Loopback-only ingress, browser mutation protections, bounded API requests, hardened Go container, and dependency scanning.
- Go, browser, accessibility, and Compose verification, including recovery tests and reproducible local benchmarks.
- Architecture diagrams, screenshot gallery, demo guide, portfolio materials, and implementation-based interview notes.

[Proposed GitHub release notes](docs/release-v1.0.0.md)
