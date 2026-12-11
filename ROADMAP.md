# CloudPulse development roadmap

## Phase 1 — Local development and continuous integration

- Establish the Go backend and React TypeScript frontend projects. Define configuration conventions, health endpoints, and an initial API contract.
- Use Docker images and Docker Compose to run the application, PostgreSQL, Redis, Kafka, and an OpenTelemetry Collector locally. Document startup and use health checks to verify dependencies.
- Set up GitHub Actions CI/CD for Go and frontend builds, linting, type checks, and unit tests. Add a Docker Compose smoke test and container build checks. Keep deployments subject to approval.
- Document the production-oriented architecture with diagrams of service boundaries and telemetry flow. Use clean, modular code and plan authentication, authorization, and API input validation before exposing endpoints.

## Phase 2 — Telemetry ingestion and processing

- Instrument the Go API and send OTLP metrics to an OpenTelemetry Collector. Export batched metrics to Kafka and consume them with Go workers using bounded retries and backpressure.
- Aggregate recent HTTP and runtime metrics in memory. Expose a live preview and verify malformed-record handling and local Kafka recovery.

## Phase 3 — Query APIs and live console

- Add PostgreSQL migrations, indexes, and retention for service metadata and historical telemetry. Integrate persistent queries and test the data path against PostgreSQL and Kafka.
- Build Go endpoints for service inventory, time-windowed queries, and correlations by service, environment, and trace ID. Add a live stream with reconnect behavior.
- Build React TypeScript views for service health, time-series exploration, and correlated logs and traces. Add alert rules and alert history once the query path is stable.
- Design a premium, modern enterprise SaaS dashboard inspired by Linear, Vercel, Datadog, and Grafana. Give CloudPulse a distinct visual identity, with consistent typography, spacing, and color palettes across professional dark and light themes. Avoid generic AI-generated design patterns.
- Support desktop, tablet, and mobile with intuitive navigation and a collapsible sidebar. Add interactive real-time charts and analytics, smooth animations, meaningful micro-interactions, and reduced-motion support.
- Provide loading skeletons, toast notifications, empty states, and clear error handling. Verify accessible components, visible focus, and keyboard navigation.
- Prefer Tailwind CSS, shadcn/ui, Motion, Recharts, Lucide icons, and TanStack Query where they fit the React TypeScript console. Automate critical frontend workflows with Playwright, including responsive navigation, theme switching, and live chart updates.
- Cache common queries in Redis with tenant-scoped keys and bounded expiration. Test cache behavior, API contracts, and the full browser flow from ingestion to display.

## Phase 4 — Production readiness

- Instrument CloudPulse with OpenTelemetry. Track ingestion errors, consumer lag, end-to-end telemetry latency, and query latency.
- Add authentication, authorization, tenant isolation, quotas, and secrets management. Test access boundaries and behavior during dependency outages.
- Set service-level objectives and capacity targets. Run automated load and recovery tests, including Kafka replay and PostgreSQL backup restoration. Use results to revisit telemetry storage and retention limits.
- Verify Docker image builds, graceful shutdown, and migration compatibility. Document operating and recovery procedures.
- Run the unit, integration, and end-to-end suites in GitHub Actions. Publish benchmark results only from measured runs and record the environment, workload, and reproduction steps. Keep professional documentation and architecture diagrams current. Report only implemented functionality and verified test and performance results.
