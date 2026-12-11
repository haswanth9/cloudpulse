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

The React and TypeScript console shows **simulated telemetry**. The Go API health badge and refresh action report the actual API status. The health endpoint is public within the local development environment and returns only process liveness. It does not query infrastructure dependencies or return environment details.

### Dashboard previews

![CloudPulse infrastructure dashboard in dark mode, with metric sparklines, a request volume chart, fleet health, and a service table](docs/screenshots/dashboard-dark.png)

![CloudPulse infrastructure dashboard in light mode showing the same simulated telemetry](docs/screenshots/dashboard-light.png)

### Local architecture

```mermaid
flowchart LR
    Browser[React and TypeScript console] -->|Same-origin HTTP| Web[Vite or Nginx]
    Web -->|GET /api/health| API[Go HTTP API]
    Browser --> Fixtures[Simulated telemetry fixtures]
    subgraph Local infrastructure
        Collector[OpenTelemetry Collector]
        Kafka[Kafka]
        Postgres[PostgreSQL]
        Redis[Redis]
    end
```

PostgreSQL, Redis, Kafka, and the Collector are available in the Compose stack for future integration. Redis, PostgreSQL, Kafka, and the Collector's OTLP receivers are reachable only on the Compose network. The local PostgreSQL instance trusts connections on that network. Keep this configuration confined to local development and CI.

### Run locally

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

The dashboard is at `http://127.0.0.1:5173/`. The health endpoint is at `http://127.0.0.1:8080/api/health` and returns `{"status":"ok","service":"cloudpulse-api"}`. The browser uses the same-origin `/api/health` route. See the backend and frontend `.env.example` files for overrides.

Alternatively, run `docker compose up --build --wait` for the full local stack, then `docker compose down` to stop it. The same dashboard and API URLs apply by default. Collector health is at `http://127.0.0.1:13133/`. Use the root `.env.example` to override the published ports.

### Quality checks

From `backend`, run `gofmt -l cmd internal`, `go vet ./...`, `go test ./...`, and `go build ./...`. In an environment with C tooling enabled, run `go test -race ./...` as CI does.

From `frontend`, run `npm run format:check`, `npm run lint`, `npm run typecheck`, and `npm run build`. Install the Playwright browser with `npx playwright install chromium`, or set `PLAYWRIGHT_CHANNEL` to a supported installed browser such as `msedge`. Then run `npm test`. GitHub Actions runs the checks and a Compose smoke test.
