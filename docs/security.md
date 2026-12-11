# Local security model

CloudPulse is a single-operator, loopback-only portfolio application. Its assets include stored measurements, alert rules and incidents, operational events, dependency configuration, and the availability of the telemetry pipeline. Alert rule names are operator-provided labels and should contain no sensitive data.

| Trust boundary | Risk | Controls and remaining exposure |
| --- | --- | --- |
| Browser to Nginx and Go | Cross-origin rule changes, DNS rebinding, framing, or script injection | The API accepts loopback Host values and the internal Compose API service name. The proxy preserves the original Host. Writes reject mismatched Origin and cross-site Fetch Metadata. Mutations require JSON. Nginx restricts scripts to same-origin resources and denies framing. Inline styles remain allowed for chart rendering. |
| Local processes to API | Unauthorized reads or modifications | Published ports bind to loopback. Local programs can still read data and change rules. There are no user credentials, roles, TLS, or multi-tenant authorization. |
| API to PostgreSQL and Redis | Query injection, connection exhaustion, disclosure | Parameterized SQL, constrained filters and time ranges, capped results, a bounded pool, timeouts, and Redis TTLs and memory limits. Compose PostgreSQL relies on private-network trust. Redis is unauthenticated on the private network. Processes able to join the network can reach them. |
| API, Collector, and Kafka | Malformed payloads, falsified telemetry, service interruption | Collector ingestion and Kafka are internal to Compose. The consumer limits polling and decode concurrency, validates telemetry, and rejects malformed events. Producers on that network are trusted. Generated traffic labels are operational metadata and can be set by local callers. |
| Container to Docker host | Privilege escalation or resource contention | The API runs as a non-root user with a read-only root filesystem, no Linux capabilities, and no new privileges. Dependency images still use their own runtime defaults. Docker access is privileged. The stack shares host resources. |
| Build dependencies and CI | Known vulnerabilities in application or image dependencies | Go reachable-code scanning and npm lockfile auditing run in CI. These scans do not cover all OS packages or container images. |

The Go server has header, read, write, and idle timeouts. It caps request headers at 16 KiB and query strings at 4 KiB. Non-liveness requests have a five-second context budget and share 64 admission slots. Existing operations database and Redis deadlines are shorter. Client cancellation propagates through these operations. Nginx limits bodies to 4 KiB, and the Go mutation decoder independently caps bodies at 4 KiB and rejects unknown fields.

The API returns generic dependency errors. Pipeline logs use bounded messages and omit payloads or connection strings. The dashboard never renders telemetry as raw HTML. The Compose database, Redis, broker, and OTLP ports are internal. The dashboard, Go API, and Collector health ports bind to 127.0.0.1.

## Dependency verification

- npm audit reported zero advisories for the checked lockfile. This includes runtime and development dependencies.
- The initial Go scan reported four reachable standard-library advisories on Go 1.27.4. GO-2026-7038, GO-2026-7049, GO-2026-7051, and GO-2026-7052 all list Go 1.27.5 as the fixed release. The module minimum and container build now use that patch.
- To repeat the checks, run the following commands from the repository root.

```sh
cd backend
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 -show verbose ./...
cd ../frontend
npm audit
cd ..
node scripts/verify-security.mjs
```

The follow-up scan on Go 1.27.5 reported no vulnerabilities across the scanned 29 modules and standard library.
