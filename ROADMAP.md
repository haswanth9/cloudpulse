# CloudPulse development roadmap

## Phase 1 — Local development and continuous integration

- Establish the Go backend and React TypeScript frontend projects. Define configuration conventions, health endpoints, and an initial API contract.
- Use Docker images and Docker Compose to run the application, PostgreSQL, Redis, Kafka, and an OpenTelemetry Collector locally. Document startup and use health checks to verify dependencies.
- Set up GitHub Actions CI/CD for Go and frontend builds, linting, type checks, and unit tests. Add a Docker Compose smoke test and container build checks. Keep deployments subject to approval.
- Document the production-oriented architecture with diagrams of service boundaries and telemetry flow. Use clean, modular code and plan authentication, authorization, and API input validation before exposing endpoints.

## Phase 2 — Telemetry ingestion and processing

- Instrument the Go API and send OTLP metrics to an OpenTelemetry Collector. Export batched metrics to Kafka and consume them with Go workers using bounded retries and backpressure.
- Aggregate recent HTTP and runtime metrics in memory. Expose a live preview and verify malformed-record handling and local Kafka recovery.

## Phase 3 — Persistent telemetry and historical analytics

- Add PostgreSQL migrations, indexes, and retention for service metadata and historical telemetry. Integrate persistent queries and test the data path against PostgreSQL and Kafka.
- Serve bounded historical queries by service and time range. Preserve generated traffic attribution and calculate rates and latency from stored counts and histogram sums.
- Extend the existing React TypeScript live view with accessible historical charts, data tables, and range selection in both themes.
- Cache frequently requested summaries and history with expiring Redis keys. Verify database fallback, restart persistence, and local dependency recovery.

## Phase 4 — Operational workspaces and alerting

- Build measured live, historical, service, and dependency workspaces with a keyboard command palette. Keep the simulated overview available as a separate demonstration.
- Evaluate sustained thresholds for measured HTTP and dependency signals. Persist rules, incidents, acknowledgements, and resolutions, and make them manageable in the local console.
- Record structured health and alert events and provide searchable, paginated views.
- Verify migrations, dependency recovery, and the alert lifecycle using the local Compose stack. Keep the setup confined to local development and CI.

## Phase 5 — Security and performance

- Harden local HTTP and container boundaries, scan dependencies, and verify rejection of cross-origin alert mutations.
- Measure representative endpoints and cache hit and miss behavior with paced loopback workloads. Verify persistence, replay behavior, and dependency recovery.

## Phase 6 — Portfolio and release preparation

- Present the verified local implementation with a recruiter-facing README, current screenshots, architecture diagrams, and a reproducible demo.
- Prepare resume copy, interview questions, and proposed 1.0.0 release notes. Release publication is subject to approval.