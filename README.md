# CloudPulse

CloudPulse is a planned real-time infrastructure monitoring and observability platform for teams operating distributed systems. It will help operators see service health, investigate incidents, and correlate metrics, logs, and traces across services and environments.

## Project vision

- Ingest telemetry from OpenTelemetry collectors and make recent signals available for live investigation.
- Give operators a web console for exploring service health, following requests across service boundaries, and investigating alerts alongside related telemetry.
- Keep ingestion and processing independently scalable. Define how the platform handles backpressure, retries, duplicate events, and telemetry retention.
- Build for production operations with authenticated access, tenant isolation, observable pipelines, and tested recovery procedures.

## Planned architecture

OpenTelemetry collectors will send telemetry to a Go ingestion service. Kafka will buffer events for asynchronous processing by Go workers. PostgreSQL will store platform configuration and the initial queryable telemetry data within defined retention limits. Redis will cache frequently requested data. A React and TypeScript console will use Go query APIs and a live update stream.

See the [development roadmap](ROADMAP.md) for the implementation phases.

## Phase 1 foundation

The original infrastructure overview shows **simulated telemetry**. The API badge reports actual Go process liveness. The separately labeled **Live telemetry preview** shows measured local API activity when the Phase 2 pipeline is running.

### Dashboard previews

![CloudPulse infrastructure dashboard in dark mode, with metric sparklines, a request volume chart, fleet health, and a service table](docs/screenshots/dashboard-dark.png)

![CloudPulse infrastructure dashboard in light mode showing the same simulated telemetry](docs/screenshots/dashboard-light.png)

## Phase 2 telemetry pipeline

```mermaid
flowchart LR
    Browser[React and TypeScript console] -->|Same-origin HTTP| Web[Nginx or Vite]
    Web -->|Liveness and telemetry queries| API[Go HTTP API]
    Browser --> Fixtures[Simulated telemetry fixtures]
    Workload[Optional local workload] -->|Tagged HTTP traffic| API
    API -->|OTLP HTTP metrics| Collector[OpenTelemetry Collector]
    Collector -->|Batched OTLP protobuf| Kafka[Kafka cloudpulse.metrics.v1]
    Kafka -->|Bounded consumer batches| Worker[Go telemetry consumer]
    Worker -->|60-second in-memory aggregation| API
    Worker -->|Commit before Kafka offsets| Postgres[PostgreSQL measurements]
    API -->|Historical queries| Postgres
    API <-->|Short-lived query cache| Redis[Redis]
```

Go records request counts, HTTP 4xx and 5xx counts, duration histograms, goroutine count, and heap object bytes. The SDK exports approximately every three seconds. The preview polls every four seconds and reports mean request latency and HTTP error rate. Workload requests carry the local attribution header `X-CloudPulse-Traffic: generated`. Ordinary requests are labeled local. The header is a local testing convention with no authentication semantics. Preview polling, container liveness probes, and HEAD requests are excluded from the workload metrics.

### Run the full pipeline

Run the stack from the repository root with Docker Compose and Node.js 24 available.

```sh
docker compose up --build --wait
docker compose run --rm workload -url http://api:8080 -duration 20s -workers 4
```

Open **Live telemetry** from the sidebar or use the [direct link](http://127.0.0.1:5173/#live-telemetry). This dedicated view shows measured server-side data. The Overview, Traffic, and Services links open the simulated dashboard. The workload sends a paced mix of successful health checks and expected 404s and reports measured client latency and response counts. Runtime metrics can arrive before any HTTP traffic.

Kafka, the Collector OTLP listener, PostgreSQL, and Redis are on the Compose network. The dashboard, direct API, and Collector health ports bind to loopback. The local PostgreSQL instance trusts connections on that network. Use the root `.env.example` to override ports and telemetry retention. Run `docker compose down` to stop the stack and keep the named volumes.

### Live telemetry previews

![Dark live telemetry view with local requests, labeled generated test traffic, and Go runtime measurements](docs/screenshots/live-telemetry-dark.png)

![Light live telemetry view with the same local measurements and generated test traffic](docs/screenshots/live-telemetry-light.png)

### API examples

```sh
curl http://127.0.0.1:8080/api/health
curl http://127.0.0.1:8080/api/telemetry/health
curl "http://127.0.0.1:8080/api/telemetry/summary?window=60&utm_source=readme"
```

| Endpoint | Status and response |
| --- | --- |
| `GET /api/health` | `200` with process liveness, independent of Kafka |
| `GET /api/telemetry/health` | `200` when Kafka is reachable and a recent sample has arrived, or `503` while starting, disconnected, or disabled. Returns broker reachability, the last sample timestamp, and processed, rejected, and duplicate record counts |
| `GET /api/telemetry/summary` | `200` with `windowSeconds`, `asOf`, separate `local` and `generated` traffic objects, and the latest fresh `runtime` gauges. `window` accepts one integer from 1 to 60 and defaults to 60. Invalid or repeated `window` values and malformed query strings return `400`. Well-formed unrelated parameters such as `utm_source` are ignored. An unavailable stream returns `503` |

Traffic objects return `requests`, `errors`, `errorRatePercent`, and `meanLatencyMs`. A rate or latency is `null` when there are no corresponding observations. Request counts use the second in which the SDK collected the delta. Freshness is based on sample time, with an 18-second allowance. The telemetry routes return generic JSON errors and never return Kafka payloads or connection details.

### Event contract and delivery

- Topic `cloudpulse.metrics.v1` carries OTLP `ExportMetricsServiceRequest` protobuf records. The consumer accepts resource attributes `service.name=cloudpulse-api` and `cloudpulse.telemetry.schema_version=1`. HTTP deltas use the fixed `cloudpulse.traffic.source` values `local` and `generated`. Runtime gauges are service-wide. Paths, query strings, request bodies, network addresses, and arbitrary header values are excluded.
- The Collector batches records, partitions by resource attributes, waits for all in-sync replicas, and has a 64-batch in-memory queue with bounded retries. Compose uses one broker and one replica. Topic retention is configured for one hour and 16 MiB per partition, with Kafka enforcing deletion at segment boundaries.
- One Go consumer handles up to 32 Kafka records per poll with up to four decoding workers. Invalid records are counted and skipped. A 60-second ring and a 512-entry cache bound the live preview. With Phase 3 storage enabled, valid records are saved before committing Kafka offsets.

## Phase 3 historical telemetry

The **Historical telemetry** panel in the [live workspace](http://127.0.0.1:5173/#live-telemetry) queries PostgreSQL-backed measurements over 15 minutes, 1 hour, 6 hours, or 24 hours. Generated traffic remains labeled separately. Historical data survives an API restart while the PostgreSQL volume is retained.

Historical queries use `GET /api/telemetry/history?service=cloudpulse-api&from=<RFC3339>&to=<RFC3339>&interval=1m`. Choose a recent UTC range to see your workload. The API allows 1-, 5-, or 15-minute buckets within a 24-hour range and a 240-bucket limit. It returns HTTP 400 for invalid parameters and 503 when an uncached query cannot reach storage. `GET /api/telemetry/storage/health` reports database readiness and cache status and counters.

The [telemetry storage reference](docs/telemetry-storage.md) documents migrations, indexes, aggregation, retention, cache behavior, and replay limitations.

![Dark historical telemetry preview with stored request and runtime measurements](docs/screenshots/historical-telemetry-dark.png)

![Light historical telemetry preview with stored request and runtime measurements](docs/screenshots/historical-telemetry-light.png)

### Run the API and UI without Compose

With Go 1.27 and Node.js 24 installed, run the following in separate terminals from the repository root.

```sh
cd backend
go run ./cmd/cloudpulse
```

```sh
cd frontend
npm ci
npm run dev
```

The dashboard is at `http://127.0.0.1:5173/`, and the API is at `http://127.0.0.1:8080/`. Without both telemetry environment settings, the live preview shows Disabled while Phase 1 functionality remains available. See the backend and frontend `.env.example` files for overrides. Collector health in Compose is at `http://127.0.0.1:13133/`.

## Phase 4 local operations

The [measured workspace](http://127.0.0.1:5173/#live-telemetry) combines live and historical telemetry. The sidebar also opens [service monitoring](http://127.0.0.1:5173/#service-monitoring), [alerts](http://127.0.0.1:5173/#alerts), the [event explorer](http://127.0.0.1:5173/#events), and [infrastructure health](http://127.0.0.1:5173/#infrastructure). The Overview remains a separate demonstration workspace.

The [operations reference](docs/operations.md) documents the API, migration, scheduler, retention, shortcuts, and local verification. Run `node scripts/verify-operations.mjs` after starting the Compose stack to exercise the measured alert lifecycle.

### Operations gallery

![CloudPulse monitoring workspace with measured traffic and dependency status](docs/screenshots/phase4-monitoring.png)

| Workspace | Screenshot |
| --- | --- |
| Historical analytics | [Desktop](docs/screenshots/phase4-history.png) |
| Measured service details | [Desktop](docs/screenshots/phase4-service.png) |
| Alert management | [Desktop](docs/screenshots/phase4-alerts.png) |
| Operational event explorer | [Desktop](docs/screenshots/phase4-events.png) |
| Infrastructure health | [Dark](docs/screenshots/phase4-infrastructure.png) · [Light](docs/screenshots/phase4-light.png) · [Mobile](docs/screenshots/phase4-mobile.png) |

### Quality checks

From `backend`, run `gofmt -l cmd internal`, `go vet ./...`, `go test ./...`, and `go build ./...`. In an environment with C tooling enabled, run `go test -race ./...` as CI does.

From `frontend`, run `npm run format:check`, `npm run lint`, `npm run typecheck`, and `npm run build`. Install the Playwright browser with `npx playwright install chromium`, or set `PLAYWRIGHT_CHANNEL` to a supported installed browser such as `msedge`. Then run `npm test`. GitHub Actions runs the checks and a Compose smoke test.

With the Compose stack already running, execute `node --env-file-if-exists=.env scripts/verify-pipeline.mjs` from the root. This checks the live endpoints, sends the local workload, verifies generated HTTP and runtime metrics, injects one malformed Kafka record, and briefly stops and restarts the local Kafka broker to verify recovery. GitHub Actions runs the same script on its isolated Compose stack.

Run `node --env-file-if-exists=.env scripts/verify-history.mjs` to verify persisted workload data, cache hits and expiry, API restart survival, Redis bypass, and PostgreSQL outage recovery. It briefly restarts CloudPulse services and retains their volumes. The Go database integration test runs when `CLOUDPULSE_TEST_POSTGRES_URL` points to an accessible PostgreSQL fixture database. It migrates and cleans up its own temporary schema. GitHub Actions sets up an isolated PostgreSQL instance for this test.

## Local security and performance

Phase 5 adds loopback API request controls, browser-origin checks for alert mutations, dashboard security headers, and dependency scans in CI. See the [local threat model and scan results](docs/security.md) and the [reproducible benchmark report](docs/benchmarks.md).
