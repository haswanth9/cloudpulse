# Local monitoring and operations

CloudPulse observes one instrumented service, `cloudpulse-api`. Live and historical views separate tagged generated traffic from ordinary local requests. The demonstration workspace remains simulated. Generated requests are useful for evaluating rules and show an explicit source label in incidents.

```mermaid
flowchart LR
    UI[React workspaces] --> API[Go operations API]
    API --> PG[(PostgreSQL rules, incidents, and events)]
    Ring[Live telemetry ring] --> Eval[Alert evaluator]
    Probes[Local dependency probes] --> Eval
    Eval --> PG
    Probes --> API
    API --> History[Telemetry history and Redis query cache]
```

## Workspaces

- [Live telemetry](http://127.0.0.1:5173/#live-telemetry) shows current HTTP counts, throughput, errors, latency, and sampled Go runtime values. History shows stored request counts, error rates, and mean latency. Comparisons use two adjacent complete buckets with data for the same source. The auto-refresh control pauses the live and historical metric timers. Manual refresh remains available.
- [Service monitoring](http://127.0.0.1:5173/#service-monitoring) lists configured instrumentation and links to measured service detail. Service status is unknown without a local HTTP error-rate observation, healthy at or below 5%, degraded above 5%, or unavailable when the telemetry stream disconnects.
- [Alerts](http://127.0.0.1:5173/#alerts) supports creating, editing, enabling, and disabling rules. Incidents can be acknowledged without resolving them. The rule evaluator resolves an incident when it observes recovery.
- [Event explorer](http://127.0.0.1:5173/#events) shows structured health transitions, malformed-record counts, and alert actions. Details contain IDs, states, counts, or measured threshold values. The explorer does not ingest application logs or request payloads.
- [Infrastructure health](http://127.0.0.1:5173/#infrastructure) reports API liveness, PostgreSQL readiness, Redis connectivity, Kafka consumer connectivity, Collector HTTP health, and pipeline freshness. It also shows cache and consumer counters. A failed probe is unavailable, a reachable unhealthy Collector or warming pipeline is degraded, and an unconfigured or stale probe is unknown. No host utilization is inferred.

Use Ctrl or Command + K to open the workspace palette. Arrow keys select an action, Enter opens it, and Escape closes it. Alt + Shift + 1 opens live telemetry and Alt + Shift + 2 opens alerts.

## APIs

All paths below start with `/api/operations`. Existing telemetry and history endpoints retain their contracts.

| Method and path | Contract |
| --- | --- |
| `GET /health` | Last sampled component states, pipeline counters, and Redis cache counters. The local Go process answers independently of storage. |
| `GET /services`, `GET /services/cloudpulse-api` | Configured measured service list or detail. Other service identifiers return 404. |
| `GET /rules`, `POST /rules`, `PUT /rules/{id}` | List, create, or replace an alert rule. PUT also enables or disables a rule through its `enabled` field. |
| `GET /alerts` | At most 100 incidents, open first, with acknowledgement and resolution timestamps. |
| `POST /alerts/{id}/acknowledge` | Send an empty JSON object. Repeated acknowledgement of the same incident is idempotent. |
| `GET /events` | Supports optional `severity`, `source`, `type`, `q`, `hours`, `limit`, and `before`. Search matches literal message text. The default is the last 24 hours and 25 items. The limits are 168 hours and 50 items. Pass the returned `nextBefore` to retrieve the next page. |

Mutation requests require JSON. Invalid inputs return 400, missing records return 404, the 50-rule capacity returns 409, and unavailable operations storage returns 503. Rule settings are `name`, `metric`, `source`, `severity`, `operator`, `threshold`, `intervalSeconds`, `sustainSeconds`, `cooldownSeconds`, and `enabled`. Names are short local labels. Keep them free of sensitive information.

Supported traffic metrics are `error_rate` in percent, `latency` in milliseconds, and `throughput` in requests per second, calculated from the rolling 60-second window. Select `local` or `generated`. Infrastructure metrics are `postgres`, `redis`, `kafka`, and `collector`, with `system` source and a below-1 threshold. A healthy probe has value 1, a known degraded or unavailable probe has value 0, and unknown has no value.

## Reliability

Migration 002 adds rule state, incidents, a partial unique index allowing one open incident per rule, and indexed operational events. Alert transitions and lifecycle events share transactions. Missing metrics clear pending sustain time and leave open incidents unresolved. A known recovery closes the incident and starts its cooldown. Editing or disabling a rule resolves any open incident with an explicit reason. One evaluator runs in the local API process. During operations storage failure, up to 64 health and rejection events wait in memory. They can be lost on process restart or queue overflow.

`CLOUDPULSE_OPERATIONS_RETENTION_HOURS` defaults to 168. Periodic cleanup removes expired resolved incidents and events and trims events toward 10,000 rows. Cleanup is incremental. Open incidents and rules are kept. No external notifications, authentication, multi-tenant isolation, or distributed logs are provided in this loopback-only portfolio setup.

## Verification

Run the existing pipeline and storage scripts, then the operations check on the running Compose stack. The operations check restarts the API, sends explicitly tagged HTTP traffic, and leaves a disabled QA rule and its incident/event trail in PostgreSQL.

```sh
docker compose up --build --wait
node scripts/verify-pipeline.mjs
node scripts/verify-history.mjs
node scripts/verify-operations.mjs
```

Use the frontend Playwright suite for workspace navigation, keyboard behavior, accessibility, filtering, and alert management. Set `CLOUDPULSE_TEST_POSTGRES_URL` for the Go integration tests. They create isolated fixture schemas.
