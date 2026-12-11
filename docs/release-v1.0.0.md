# CloudPulse 1.0.0 — proposed GitHub release notes

CloudPulse 1.0.0 brings together a locally runnable observability stack and a documented walkthrough from instrumented service requests to historical analytics and alert resolution.

## Highlights

- **Measured monitoring.** Inspect request counts, error rates, mean latency, runtime metrics, and infrastructure health in a responsive React console. A separate simulated workspace demonstrates the broader dashboard.
- **Telemetry pipeline.** Go exports metrics through OpenTelemetry and Kafka. The consumer persists normalized events in PostgreSQL and uses expiring Redis query caches.
- **Operations.** Create and evaluate alert rules, acknowledge incidents, resolve them when signals recover, and explore structured events with filters and pagination.
- **Verified local behavior.** Go race and integration tests, Playwright and accessibility checks, dependency scans, and Compose recovery tests cover the core stack. The benchmark report records 3,456 timed requests per build with zero errors under a paced local workload.
- **Portfolio package.** Read the architecture, run a five-minute demo, or review implementation-based interview questions.

## Get started

Run `docker compose up --build --wait` from the cloned repository and open the [local console](http://127.0.0.1:5173/). Follow the [demo guide](demo.md) to generate traffic and exercise alerting.

## Scope

The release monitors one local Go service. It uses a single broker and has no authenticated operator identities, tenant isolation, or external notifications. Benchmark figures describe a paced loopback experiment. The package includes [documented security boundaries](security.md) and [recovery limits](architecture.md#failure-behavior).
