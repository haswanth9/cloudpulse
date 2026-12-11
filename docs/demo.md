# Run and demonstrate CloudPulse

## Prerequisites and startup

Install Git and Docker with a current Compose plugin that supports `up --wait`. Allocate enough Docker memory for Kafka, PostgreSQL, Redis, the Collector, and the two application containers. Use Node.js 24 for the verification scripts. Go 1.27.5 or later and npm are only needed for native checks and development.

```sh
git clone https://github.com/haswanth9/cloudpulse.git
cd cloudpulse
docker compose config --quiet
docker compose up --build --wait
docker compose ps
curl -fsS http://127.0.0.1:8080/api/health
curl -fsS http://127.0.0.1:8080/api/operations/health
curl -fsS http://127.0.0.1:13133/
```

On Windows PowerShell, use `curl.exe` for the curl examples. The default settings need no changes. If needed, copy [.env.example](../.env.example) to an ignored `.env` and adjust the three local ports or retention. Do not put secrets in example files. The published ports bind to loopback and all infrastructure connections stay on the Compose network.

### Isolate the demo from another CloudPulse instance

Use a dedicated project name and alternate ports in the same shell that runs all follow-up commands. Compose gives each project its own network and named volumes.

```sh
export COMPOSE_PROJECT_NAME=cloudpulse-v1-review
export CLOUDPULSE_WEB_PORT=15173
export CLOUDPULSE_API_PORT=18080
export CLOUDPULSE_COLLECTOR_HEALTH_PORT=23133
docker compose up --build --wait
```

PowerShell equivalents:

```powershell
$env:COMPOSE_PROJECT_NAME='cloudpulse-v1-review'
$env:CLOUDPULSE_WEB_PORT='15173'
$env:CLOUDPULSE_API_PORT='18080'
$env:CLOUDPULSE_COLLECTOR_HEALTH_PORT='23133'
docker compose up --build --wait
```

The isolated browser opens at [port 15173](http://127.0.0.1:15173/). Replace the host ports in the examples below when using overrides. The workload continues to use `http://api:8080` inside Compose.

## Generate measured telemetry

```sh
docker compose run --rm workload -url http://api:8080 -duration 20s -workers 4
curl -fsS http://127.0.0.1:8080/api/telemetry/health
curl -fsS 'http://127.0.0.1:8080/api/telemetry/summary?window=60'
```

Open [Live telemetry](http://127.0.0.1:5173/#live-telemetry) within 60 seconds for the recent workload and select **15 min** in Historical telemetry. The generator sends real requests with a generated-traffic label, including a small number of intentional 404s. The ordinary local series is separate. The demonstration Overview, Traffic, and Services views use fixtures.

## Alerts, events, and cache behavior

1. Open [Alerts](http://127.0.0.1:5173/#alerts). Create a rule named `Demo generated throughput`. Set the metric to request throughput, source to generated traffic, operator to above, threshold to 1 request/s, severity to warning, evaluation to 5 seconds, sustain to 5 seconds, and cooldown to 30 seconds. Enable it.
2. Run the 20-second workload above. Wait for the live stream and evaluator. Acknowledge the open incident. Acknowledgement records the operator action while the incident remains open.
3. Wait at least 65 seconds from the last workload request, then send one tagged success with `curl -fsS -H "X-CloudPulse-Traffic: generated" http://127.0.0.1:8080/api/health` so the evaluator sees a below-threshold observation. For a deterministic error-rate trigger, acknowledgement, recovery, and cooldown instead, run `node --env-file-if-exists=.env scripts/verify-operations.mjs` on the isolated project. It generates a controlled workload, restarts the review API, and leaves its QA rule disabled with the incident trail available. Disable the manual rule when finished.
4. Open the [event explorer](http://127.0.0.1:5173/#events). Filter source to Alerts, expand a lifecycle row, and paginate if another page is available. Open [infrastructure health](http://127.0.0.1:5173/#infrastructure) to see dependency states and counters.

To demonstrate the Redis history cache reliably, run the history verifier below. It sends a fixed history query, observes MISS → HIT → MISS across expiry, and checks that a Redis interruption falls back to PostgreSQL. It also verifies historical data after an API restart and telemetry written after PostgreSQL recovers.

## Run the verification suite

Use the **isolated project** for disruption exercises. The pipeline test temporarily stops Kafka, the history test stops Redis and PostgreSQL in turn, and the operations test restarts the API. These scripts restore the dependencies and retain their volumes.

```sh
node --env-file-if-exists=.env scripts/verify-security.mjs
node --env-file-if-exists=.env scripts/verify-pipeline.mjs
node --env-file-if-exists=.env scripts/verify-history.mjs
node --env-file-if-exists=.env scripts/verify-operations.mjs
```

For a manual recovery walkthrough, run `docker compose stop redis` and wait for Redis to show unavailable. Historical reads should remain available while PostgreSQL is healthy. Restore it with `docker compose start redis` and watch the health state recover. Use `docker compose ps` afterward.

Run `node --env-file-if-exists=.env scripts/benchmark.mjs` once pipeline health is ready. It uses paced loopback traffic only. The [benchmark report](benchmarks.md) gives settings, timings, and interpretation.

Use these checks from the repository root for native development:

```sh
cd backend
gofmt -l cmd internal
go vet ./...
go build ./...
go test ./...
go test -race -cover ./...
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
cd ../frontend
npm ci
npm audit
npm run format:check
npm run lint
npm run typecheck
npm run build
npx playwright install chromium
npm test
```

Formatting is clean when gofmt lists no files. Race detection requires a supported C toolchain. To run database integration tests, point `CLOUDPULSE_TEST_POSTGRES_URL` at an accessible disposable PostgreSQL fixture database. The tests create and clean up only their own schemas. See the [CI workflow](../.github/workflows/ci.yml) for its fixture setup. On Windows, `$env:PLAYWRIGHT_CHANNEL='msedge'` can select an existing Edge installation in place of downloading Chromium.

## Presentation scripts

### 60 seconds for a recruiter

- **0:00–0:10** Introduce CloudPulse as a local portfolio project that shows how a service request becomes an operational signal.
- **0:10–0:25** Open Live telemetry with the workload already running. Point to the separate measured generated-traffic series and the stored historical panel.
- **0:25–0:45** Show a prepared acknowledged alert and related events. Open Infrastructure health to connect the UI to real dependencies.
- **0:45–1:00** Switch theme or open the keyboard palette, then point to the architecture, automated recovery tests, and measured local benchmarks.

### Five minutes for a technical interviewer

| Time | Show | Explain |
| --- | --- | --- |
| 0:00–0:45 | Architecture diagram and measured dashboard | Flow from instrumented Go HTTP request to Collector, Kafka, and the consumer. |
| 0:45–1:40 | Run the limited workload and open service detail | Generated attribution, rolling metrics, and why the fixture-based overview is separate. |
| 1:40–2:30 | Select historical range and inspect a bucket | PostgreSQL persistence, weighted aggregation, Redis TTL, and a captured MISS/HIT pair. |
| 2:30–3:35 | Alerts and event explorer | Open or acknowledged incident, recovery-driven resolution, cooldown, and a cursor-paginated event trail. |
| 3:35–4:35 | Infrastructure and isolated Redis recovery | Liveness versus readiness, database fallback, and consumer backpressure during storage failure. |
| 4:35–5:00 | Security and benchmarks | Local access model, bounded requests, measured loopback latency, and the limits of a single-replica stack. |

## Troubleshooting and shutdown

| Symptom | Check |
| --- | --- |
| Address already in use | Use three alternate loopback ports and a distinct project name. Check `docker compose ps`. |
| API is live but telemetry says warming | Give the Collector and Kafka several seconds, then regenerate traffic. Check `docker compose logs --tail 80 api collector kafka`. |
| History is empty | Pick a range that covers the workload. Allow time for persistence, then refresh. Inspect storage health if the panel reports an error. |
| Local alert mutation returns 403 | Open the dashboard on its configured localhost or loopback URL and submit through that same origin. |
| Docker engine or build unavailable | Start Docker, check Compose availability and available disk space, and retry the build. Check the engine's image registry access if pulls fail. |

```sh
docker compose down
```

Run shutdown with the same project name and overrides. This removes the project's containers and network while keeping named volumes and historical telemetry.
