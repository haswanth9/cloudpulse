# CloudPulse

**Investigate local service health from the first HTTP request to the resolved alert.**

CloudPulse is a locally runnable observability portfolio project. It instruments its own Go API and follows real measurements through OpenTelemetry, Kafka, PostgreSQL, and Redis into a React monitoring console.

[![CloudPulse CI](https://github.com/haswanth9/cloudpulse/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/haswanth9/cloudpulse/actions/workflows/ci.yml) ![Go 1.27.5](https://img.shields.io/badge/Go-1.27.5-007d77) ![React 19](https://img.shields.io/badge/React-19-007d77) ![TypeScript 6](https://img.shields.io/badge/TypeScript-6-007d77) ![Docker Compose](https://img.shields.io/badge/runtime-Docker_Compose-007d77)

[Quick start](#quick-start) · [Architecture](docs/architecture.md) · [Screenshot gallery](docs/gallery.md) · [Demo walkthrough](docs/demo.md) · [Benchmarks](docs/benchmarks.md)

![CloudPulse dark-themed monitoring workspace with measured traffic, historical charts, and dependency health](docs/screenshots/v1-monitoring-dark.webp)

*The monitoring workspace shows measured local API telemetry. Workload generator traffic has its own series. The separate Overview, Traffic, and Services demonstration screens use simulated data.*

## What it demonstrates

- **Live and historical monitoring.** Inspect request counts, throughput, error rate, mean latency, sampled Go runtime metrics, historical ranges, and service detail for `cloudpulse-api`.
- **Incident workflow.** Evaluate sustained thresholds, acknowledge and resolve incidents, and inspect structured alert and health events with filtering and cursor pagination.
- **Dependency visibility.** See API liveness, PostgreSQL readiness, Redis connectivity and cache counters, Kafka connectivity, Collector health, and stream freshness.
- **Accessible console.** Use dark or light mode, responsive navigation, keyboard chart inspection, and the Ctrl/Cmd + K command palette.

## Architecture

```mermaid
flowchart LR
    Browser["React console"] -->|Same-origin polling and actions| Nginx["Nginx"]
    Nginx --> API["Go API"]
    API -->|OTLP metrics| OTel["OpenTelemetry Collector"]
    OTel -->|Batched protobuf| Kafka["Kafka metrics topic"]
    Kafka --> Consumer["Go consumer"]
    Consumer --> Ring["Live window"]
    Consumer -->|Persist before offset commit| PG[("PostgreSQL")]
    Ring --> API
    API -->|History, alerts, and events| PG
    API <-->|Short-lived query cache| Redis[("Redis")]
```

The browser polls bounded Go APIs. The Collector batches API metrics into Kafka, and the Go consumer validates each batch before persistence. Live snapshots come from a 60-second ring. PostgreSQL stores normalized measurements and computes historical aggregates, and Redis caches repeated reads with a PostgreSQL fallback. Threshold evaluation uses live samples or dependency probes, with incident and event changes committed together.

| Layer | Stack |
| --- | --- |
| Console | React, TypeScript, Vite, TanStack Query, Recharts, Lucide, CSS |
| API and telemetry | Go, net/http, OpenTelemetry SDK and Collector, Apache Kafka, franz-go |
| Storage | PostgreSQL 17 with pgx, Redis 8 with go-redis |
| Local runtime and checks | Docker Compose, Nginx, Node.js 24, GitHub Actions, Go tests, Playwright and axe |

## Quick start

Install Git and Docker with the Compose plugin. Node.js 24 is needed for the verification and benchmark scripts. Go and npm are needed for native development checks and are built into the relevant Docker build stages.

```sh
git clone https://github.com/haswanth9/cloudpulse.git
cd cloudpulse
docker compose up --build --wait
docker compose run --rm workload -url http://api:8080 -duration 20s -workers 4
```

| Local link | What to open |
| --- | --- |
| [Dashboard](http://127.0.0.1:5173/) | Simulated overview |
| [Live and historical](http://127.0.0.1:5173/#live-telemetry) | Measured telemetry and stored windows |
| [Service monitoring](http://127.0.0.1:5173/#service-monitoring) · [Service detail](http://127.0.0.1:5173/#service-detail) | Monitored service and its metrics |
| [Alerts](http://127.0.0.1:5173/#alerts) · [Event explorer](http://127.0.0.1:5173/#events) · [Infrastructure](http://127.0.0.1:5173/#infrastructure) | Operations workspaces |
| [API health](http://127.0.0.1:8080/api/health) · [Pipeline](http://127.0.0.1:8080/api/telemetry/health) · [Storage](http://127.0.0.1:8080/api/telemetry/storage/health) · [Collector](http://127.0.0.1:13133/) | Direct checks |

Wait for pipeline health before presenting live results. Use `docker compose down` to stop containers and retain named volumes. The [demo guide](docs/demo.md) covers isolated startup, port overrides, alert walkthroughs, and troubleshooting.

## Measured performance

| Phase 5 measurement | Result |
| --- | --- |
| Timed requests per build | 3,456 with zero errors |
| Original hardened build, 8 workers | 251–275 requests/s, with 6.70–13.78 ms client-observed p95 across endpoints |
| Paired historical Redis MISS → HIT | p50 5.64 → 3.58 ms (36.5% lower) and p95 8.88 → 5.54 ms (37.6% lower) |
| Representative PostgreSQL history query | 2.594 ms database execution |

The workload was paced and ran over local loopback. Post-merge latency varied. These results establish neither maximum production capacity nor an overall speedup. The report includes the dataset, settings, full endpoint table, and reproduction commands. [Benchmark methodology](docs/benchmarks.md)

## Security, reliability, and limits

Published ports bind to loopback. The API enforces local Host and browser-origin checks, bounded requests, parameterized SQL, and generic dependency errors. Nginx restricts scripts and framing, and the API container runs non-root with a read-only root filesystem. The Phase 5 patch upgrade to Go 1.27.5 resolved four reachable standard-library findings. Follow-up Go scanning and npm audit reported zero findings in scope. [Threat model and scan scope](docs/security.md)

CloudPulse monitors one service in a single-operator stack. The overview is simulated, and the measured views cover HTTP and runtime metrics plus structured operational events. User authentication, tenant isolation, distributed traces and logs, external alerting, and a highly available broker are future work. Replay suppression is bounded by digest retention, and outages can cause data loss.

## Testing and references

GitHub Actions runs Go formatting, vet, build, race and PostgreSQL integration tests, plus vulnerability scanning. The frontend job checks formatting, lint, types, the build, dependencies, Playwright, and accessibility. The Compose job verifies security, Kafka recovery, PostgreSQL persistence, Redis fallback, alerts, and pagination. [Workflow](.github/workflows/ci.yml) · [Local commands](docs/demo.md#run-the-verification-suite)

[Storage and telemetry API](docs/telemetry-storage.md) · [Operations API](docs/operations.md) · [Portfolio materials](docs/portfolio.md) · [Interview guide](docs/interview-guide.md) · [Roadmap](ROADMAP.md) · [Changelog](CHANGELOG.md)
