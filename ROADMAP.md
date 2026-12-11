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

## Phase 4 — Production readiness

- Expand service inventory, correlation views, advanced analytics, and alert rules after the historical query path is established.
- Instrument CloudPulse with OpenTelemetry. Track ingestion errors, consumer lag, end-to-end telemetry latency, and query latency.
- Add authentication, authorization, tenant isolation, quotas, and secrets management. Test access boundaries and behavior during dependency outages.
- Set service-level objectives and capacity targets. Run automated load and recovery tests, including Kafka replay and PostgreSQL backup restoration. Use results to revisit telemetry storage and retention limits.
- Verify Docker image builds, graceful shutdown, and migration compatibility. Document operating and recovery procedures.
- Run the unit, integration, and end-to-end suites in GitHub Actions. Publish benchmark results only from measured runs and record the environment, workload, and reproduction steps. Keep professional documentation and architecture diagrams current. Report only implemented functionality and verified test and performance results.
