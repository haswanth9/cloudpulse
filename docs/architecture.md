# CloudPulse architecture

CloudPulse instruments one Go process and runs a local monitoring console on a private Docker Compose network. The browser talks to Nginx on loopback. Nginx serves the React bundle and forwards same-origin API requests to Go. Vite provides the same relative API shape during development.

```mermaid
flowchart LR
    subgraph Host["Host loopback"]
        Browser["React browser"]
        Workload["Generated workload client"]
        Direct["Direct API and Collector health clients"]
    end
    subgraph Compose["Private Compose network"]
        Web["Nginx"]
        API["Go API and OTel SDK"]
        Col["OTel Collector"]
        K["Kafka: cloudpulse.metrics.v1"]
        C["Go consumer within API process"]
        L["Rolling window"]
        P[("PostgreSQL volume")]
        R[("Redis volume")]
        Eval["Alert evaluator and health probes"]
    end
    Browser -->|5173| Web
    Web --> API
    Workload -->|Tagged requests| API
    Direct -->|8080| API
    Direct -->|13133| Col
    API -->|OTLP HTTP| Col
    Col -->|OTLP protobuf| K
    K --> C
    C --> L
    C -->|Transactional batch| P
    L --> API
    API --> P
    API <--> R
    L --> Eval
    Eval --> P
    Eval --> API
```

The workload generator normally runs as a tools-profile Compose container. It can also target a loopback API. Only the web, direct API, and Collector health ports publish to the host. OTLP ingestion, Kafka, Redis, and PostgreSQL stay inside Compose. The host can reach the published ports locally, and processes with access to the private Docker network are trusted. See [security boundaries](security.md).

## Component choices

| Component | What the design gains | Trade-off or simpler alternative |
| --- | --- | --- |
| Go with net/http | One binary hosts the REST API, metrics SDK, consumer, and evaluator with shared cancellation. | Process boundaries can be split later. A separate worker would add deployment and coordination overhead now. |
| React, TypeScript, TanStack Query, and Recharts | Typed workspaces, cached query state, abortable polling, and accessible chart alternatives. | Static HTML would suffice for health summaries. Polling is simpler to operate than a streaming UI for a single local service. |
| OpenTelemetry Collector | Standard metric format, separate batching and exporter settings, and SDK-to-broker decoupling. | Direct SDK-to-storage writes reduce components but couple ingestion to database availability and schema. |
| Kafka | Independent buffer and replay across short consumer or storage outages. | A queue or direct PostgreSQL writes can be simpler when replay and asynchronous ingestion are unnecessary. The local broker is a single replica. |
| PostgreSQL and pgx | Transactions, versioned migrations, indexed time filters, digest constraints, and bulk COPY. | A time-series store or pre-aggregations may help at scale after measuring bottlenecks. They add infrastructure and query complexity. |
| Redis | Expiring shared cache with bounded memory and graceful PostgreSQL fallback. | An in-process cache removes a dependency for one API instance. Redis adds observable failure and cache behavior to the local project. |

These alternatives are design options, not benchmarked comparisons.

## Telemetry flow and query semantics

The SDK records HTTP deltas, duration histograms, and Go runtime gauges. It exports roughly every three seconds. The Collector batches OTLP protobuf and sends to the versioned topic with a bounded queue and export retries. The consumer uses one consumer group, polls at most 32 records, and decodes using up to four workers. Validation accepts the configured service and schema version, bounds record size and points, and skips malformed payloads.

The consumer updates the 60-second in-memory window before storage succeeds. PostgreSQL claims each exact SHA-256 payload digest and uses COPY to store new measurements in the same transaction. Kafka offsets are committed after persistence. A retry retains one bounded batch and backs off with a cap. Replayed bytes are deduplicated within retention, while equivalent re-encoded samples can still count twice.

```mermaid
sequenceDiagram
    participant UI as React console
    participant API as Go API
    participant Live as Live window
    participant Redis
    participant PG as PostgreSQL
    UI->>API: GET telemetry summary
    API->>Live: Check freshness and snapshot rolling data
    API->>Redis: Read second-scoped summary cache
    API-->>UI: Local and generated measurements or unavailable
    UI->>API: GET history for a service, range, and interval
    API->>Redis: Look up normalized history key
    alt Cache hit
        Redis-->>API: Cached buckets
    else Cache miss or Redis unavailable
        API->>PG: Aggregate bounded parameterized query
        PG-->>API: Counts, histogram sums, and runtime means
        opt Cache reachable
            API->>Redis: Store result with short TTL
        end
    end
    API-->>UI: History buckets and cache status
```

History uses whole-second RFC3339 bounds, a half-open interval, one validated service, up to 24 hours, and at most 240 buckets. Error rate divides summed errors by summed requests. Mean latency divides summed durations by the histogram observation count. Runtime values use sample means. Local and generated series remain distinct, and missing samples remain gaps or null values. Redis TTLs are two seconds for live and eight for history. PostgreSQL telemetry and operational retention default to seven days, with incremental cleanup. [Schema, bounds, and replay details](telemetry-storage.md)

## Alert and event path

The single evaluator samples rolling metrics and dependency probes, records evaluation state, and applies strict configured thresholds. Warning and critical are severity labels. PostgreSQL permits one open incident per rule, and lifecycle state changes and event rows share a transaction.

```mermaid
stateDiagram-v2
    [*] --> Idle
    Idle --> Pending: Observed threshold breach
    Pending --> Idle: Recovery or missing data
    Pending --> Open: Sustain time met and cooldown elapsed
    Open --> Acknowledged: Operator acknowledgement
    Open --> Cooldown: Measured recovery
    Acknowledged --> Cooldown: Measured recovery
    Cooldown --> Idle: Cooldown elapsed
    Open --> Idle: Rule edited or disabled
    Acknowledged --> Idle: Rule edited or disabled
```

An acknowledgement leaves the incident open. An unknown sample clears pending sustain time but leaves open incidents unresolved. During cooldown a breach can accumulate pending time, and a new incident waits until cooldown expires. Rule edits or disabling resolve any open incident with an explicit reason. Events record supported health changes, Kafka rejection counts, and rule or incident transitions. The console uses a descending event ID cursor. [Operations API and lifecycle](operations.md)

## Failure behavior

| Failure | Observed behavior and limits |
| --- | --- |
| Kafka unavailable | API liveness stays independent. Live telemetry becomes unavailable or stale. The Collector retries within its queue and time limits, and fresh data resumes when the broker recovers. |
| PostgreSQL unavailable | Uncached historical reads can return 503. The consumer retries one batch without committing its offsets. Live reads can become stale while it waits. |
| Redis unavailable | Historical reads bypass the cache and query PostgreSQL. A cache hit can temporarily serve an earlier result while PostgreSQL is down. |
| API restart | Live memory resets. Stored telemetry, rules, and incidents remain with the database volume. Retained Kafka records can replay from committed offsets. |
| Collector or network unavailable | The health workspace displays the available probe data. Lost in-memory data and expired broker records cannot be recovered. |

The API limits concurrent admitted requests and uses timeouts for reads, writes, and database work. Cancellation stops workers and retry waits. Dependency health and live freshness are separate from process liveness. Probes measure availability for the API, PostgreSQL, Redis, Kafka, Collector, and pipeline. They do not estimate host utilization. Future production work would require authenticated identities, tenant-scoped storage and cache keys, TLS, managed secrets, replicated ingestion, defined SLOs, and sustained-load testing.
