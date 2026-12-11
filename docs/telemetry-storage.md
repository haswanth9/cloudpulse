# Telemetry storage and historical queries

## Write path

The API exports measured OTLP metrics to the Collector, which batches records into `cloudpulse.metrics.v1`. The Go consumer decodes up to 32 Kafka records per poll using up to four workers. Each record is limited to 256 KiB and 128 normalized points. One batch can wait in the application while PostgreSQL is unavailable. Write attempts use a three-second context deadline and a retry delay capped at three seconds. Cancellation leaves uncommitted offsets available for replay.

The consumer applies each decoded batch to the live ring once. It then saves valid records in PostgreSQL before committing Kafka offsets. Malformed records are counted and skipped. Liveness remains independent of PostgreSQL, Redis, and Kafka. During a PostgreSQL outage the consumer stops taking further batches, so live metrics can become stale.

## Database schema and retention

| Table | Contents and access patterns |
| --- | --- |
| `cloudpulse_schema_migrations` | Applied embedded migration filenames. One transaction and a PostgreSQL advisory lock coordinate startup migrations. |
| `cloudpulse_services` | Numeric service ID and unique service name. Phase 3 records the existing `cloudpulse-api` service. |
| `cloudpulse_records` | SHA-256 Kafka payload digest and newest persisted sample timestamp. The primary key guards against exact-payload replay. |
| `cloudpulse_measurements` | Service ID, UTC sample timestamp, traffic source, metric, count or gauge value, and duration sum. An index supports service and time-range filters. Separate timestamp indexes support retention cleanup. |

The API uses a PostgreSQL pool of at most eight connections. A batch transaction claims unseen digests and bulk-inserts their normalized measurements with PostgreSQL COPY. The digest entries and measurements commit together. Read queries use bound parameters and a three-second deadline.

`CLOUDPULSE_RETENTION_HOURS` defaults to 168 hours and accepts 1 through 720. Reads and incoming writes enforce that cutoff. Cleanup removes up to 5,000 expired rows from each telemetry table per minute, so physical deletion can lag if ingest exceeds that rate. Cleanup is scoped to CloudPulse telemetry tables. The Compose PostgreSQL named volume preserves historical data across API and container restarts.

A process can exit after PostgreSQL commits and before Kafka acknowledges an offset commit. An exact replay is suppressed while its digest remains retained. Commit and database transactions are independent, so this is not an end-to-end exactly-once guarantee. Re-encoded or regrouped duplicate samples can be counted again. SDK and Collector queues can drop samples, and Kafka retention can expire records during a prolonged outage. The unchanged Kafka consumer group resumes from its existing offsets. Previously consumed Phase 2 data is not backfilled.

## Historical query semantics

`GET /api/telemetry/history` accepts `service=cloudpulse-api`, UTC or offset RFC3339 timestamps `from` and `to` at whole-second precision, and `interval=1m|5m|15m`. The range is half-open, starts at `from`, is limited to 24 hours and 240 buckets, and may end up to one minute ahead of server time. The response contains populated buckets only. The UI leaves gaps for missing measurements.

Within each bucket, `local` and `generated` are distinct traffic series. Counts are sums of OTLP deltas. Error rates are total errors divided by total requests. Mean latency is total histogram duration divided by the number of latency observations. Missing denominators yield null. Runtime gauges report arithmetic sample means independently of traffic source. Samples are assigned by collection timestamp, so an OTLP delta can span a bucket boundary. Percentiles and long-range analytical materializations are deferred.

## Cache and health

Redis keys include the version, endpoint, and validated query dimensions. Live summary keys include the requested window and server second. Historical keys include the service, normalized range, and interval. Entries expire after two seconds for live summaries or eight seconds for history. This TTL policy permits a short delay before newly written telemetry appears in an identical query. Compose caps Redis at 32 MiB and uses LRU eviction for expiring keys. Redis failures bypass caching and historical reads go directly to PostgreSQL. A cached result can be served until its TTL if PostgreSQL goes offline.

The `X-CloudPulse-Cache` response header reports HIT, MISS, or BYPASS. `GET /api/telemetry/storage/health` reports PostgreSQL readiness and Redis status with per-process hit, miss, and failure counters. Redis downtime does not change the storage health HTTP status while PostgreSQL is healthy. All endpoints and infrastructure bindings remain local.
