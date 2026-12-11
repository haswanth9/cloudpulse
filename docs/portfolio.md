# CloudPulse portfolio materials

CloudPulse is a locally runnable personal observability project. It traces the path from instrumented HTTP requests to live metrics, historical analytics, and actionable alerts across Go, React, OpenTelemetry, Kafka, PostgreSQL, and Redis.

## Resume bullets

- Implemented a Go telemetry pipeline using OpenTelemetry and Kafka with bounded batch processing, PostgreSQL persistence before offset commits, and exact-payload replay deduplication.
- Built a React and TypeScript monitoring console with historical charts, Redis-backed queries, threshold alerts, and an event explorer. Verified responsive and keyboard-accessible workflows with Playwright and axe.
- Benchmarked six endpoints over 3,456 timed local requests per build with zero errors. Measured a historical-query p50 of 3.58 ms on Redis hits versus 5.64 ms on misses, and verified Kafka, PostgreSQL, and Redis recovery in Docker Compose.

### Backend-focused version

- Designed versioned OTLP consumption with bounded goroutines, context cancellation, transactional digest deduplication, and Kafka offset commits after successful persistence.
- Implemented parameterized PostgreSQL time-bucket queries, TTL-based Redis caching with database fallback, and transactional alert evaluation, acknowledgement, resolution, and cooldown.
- Added Go race and integration testing, vulnerability scans, and controlled failure verification. Measured the representative historical aggregation at 2.594 ms of PostgreSQL execution time.

### Full-stack version

- Built a local observability console using Go, React, and TypeScript, with separate measured and simulated workspaces, time-range selection, dependency health, and dark and light themes.
- Connected Kafka-ingested OpenTelemetry measurements to PostgreSQL analytics, Redis caching, accessible charts, and a keyboard command palette. Implemented alert management and cursor-paginated operational events.
- Reproduced the stack in Docker Compose and automated browser, accessibility, API security, and recovery checks in GitHub Actions.

## LinkedIn project description

CloudPulse is a locally runnable observability portfolio project with a Go telemetry pipeline and a React/TypeScript monitoring console. It demonstrates OpenTelemetry instrumentation, Kafka replay, PostgreSQL historical analytics, Redis caching, and a measured alert lifecycle.

### Announcement draft

I built CloudPulse to answer a practical systems question: what happens between a service request and the alert an operator sees?

CloudPulse instruments a Go API with OpenTelemetry, streams metrics through Kafka, and serves live and historical views in a React and TypeScript console. The demo exercises dependency recovery, alert acknowledgement and resolution, and historical reads with and without Redis. I also documented the security boundaries, delivery trade-offs, and reproducible loopback benchmarks.

CloudPulse runs locally with Docker Compose. The repository includes a walkthrough and an interview guide that explains why the system is built this way. [CloudPulse on GitHub](https://github.com/haswanth9/cloudpulse)

## GitHub metadata draft

**Description**\
Local observability platform with Go, React, OpenTelemetry, Kafka, PostgreSQL, and Redis. Explore live metrics, historical analytics, alerts, and dependency health.

**Topics**\
`observability`, `opentelemetry`, `golang`, `react`, `typescript`, `apache-kafka`, `postgresql`, `redis`, `docker-compose`, `monitoring`, `playwright`, `portfolio-project`

**Technical skills**\
Go, TypeScript, React, TanStack Query, SQL, PostgreSQL, Redis, Kafka, OpenTelemetry, Docker Compose, Nginx, GitHub Actions, Playwright, accessibility testing, performance benchmarking, threat modeling.

## Spoken pitches

**30 seconds**

CloudPulse is a local observability project that follows a real HTTP request from a Go API to a monitoring dashboard. OpenTelemetry sends metrics through Kafka, PostgreSQL stores history, and Redis caches repeated queries. The React console shows live and historical data, dependency health, and the lifecycle of an alert. The demo also shows what happens when a dependency fails and recovers.

**Two minutes**

CloudPulse starts with a Go HTTP API that emits request deltas, latency histograms, and runtime gauges. An OpenTelemetry Collector batches them into Kafka. The Go consumer validates a bounded batch, updates a sixty-second in-memory view, and stores normalized measurements in PostgreSQL before committing offsets. A digest constraint guards against exact replays within retention. That's useful when the database commit succeeds and the offset commit doesn't.

The React console polls the API for live, historical, and operational views. Historical queries aggregate raw counts and histogram sums so the displayed rates and means keep their correct denominators. Redis caches repeated requests with a short TTL. When Redis is stopped, the API can still read PostgreSQL. Generated workload traffic stays separate from ordinary local traffic and from the simulated demonstration views.

The alert evaluator tracks sustained thresholds, acknowledgement, measured recovery, and cooldown. It writes incidents and operational events in the same transaction. I can show this with an isolated Compose stack and demonstrate a controlled dependency failure without touching the primary data volumes.

I tested the local system with Go race and integration tests, Playwright, security scans, and Compose recovery checks. The paced benchmark ran 3,456 timed requests per build with zero errors. The figures describe the local client and test setup, and capacity planning would need a larger, controlled deployment.
