# CloudPulse development roadmap

## Phase 1 — Local development and continuous integration

- Establish the Go backend and React TypeScript frontend projects. Define configuration conventions, health endpoints, and an initial API contract.
- Use Docker images and Docker Compose to run the application, PostgreSQL, Redis, Kafka, and an OpenTelemetry Collector locally. Document startup and use health checks to verify dependencies.
- Set up CI for Go and frontend builds, linting, type checks, and unit tests. Add a Compose smoke test.

## Phase 2 — Telemetry ingestion and processing

- Accept OTLP metrics in Go for the first end-to-end slice. Add logs and traces once the metrics pipeline is verified.
- Publish validated telemetry to Kafka and consume it with Go workers. Define partitioning, bounded retries, duplicate handling, and backpressure behavior.
- Create PostgreSQL migrations for service metadata and initial telemetry storage. Define indexes and retention, and exercise the pipeline with integration tests against PostgreSQL and Kafka.

## Phase 3 — Query APIs and live console

- Build Go endpoints for service inventory, time-windowed queries, and correlations by service, environment, and trace ID. Add a live stream with reconnect behavior.
- Build React TypeScript views for service health, time-series exploration, and correlated logs and traces. Add alert rules and alert history once the query path is stable.
- Cache common queries in Redis with tenant-scoped keys and bounded expiration. Test cache behavior, API contracts, and the full browser flow from ingestion to display.

## Phase 4 — Production readiness

- Instrument CloudPulse with OpenTelemetry. Track ingestion errors, consumer lag, end-to-end telemetry latency, and query latency.
- Add authentication, authorization, tenant isolation, quotas, and secrets management. Test access boundaries and behavior during dependency outages.
- Set service-level objectives and capacity targets. Run automated load and recovery tests, including Kafka replay and PostgreSQL backup restoration. Use results to revisit telemetry storage and retention limits.
- Verify Docker image builds, graceful shutdown, and migration compatibility. Document operating and recovery procedures.
