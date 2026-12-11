# Local performance and reliability benchmarks

Measured December 11, 2026 on Windows x64 using Docker Desktop with 12 logical CPUs and 7.60 GiB assigned to its Linux VM. The client was Node 24.14.1, Docker Compose was 5.5.1, PostgreSQL was 17.12, and Redis was 8.12.2. The baseline used Go 1.27.4 and the hardened build used Go 1.27.5. The PostgreSQL measurement table contained 2,475 rows when sampled between runs. The API queries used the retained local dataset and did not rewrite it.

## Reproduce

```sh
docker compose up --build --wait
docker compose run --rm workload -url http://api:8080 -duration 5s
node scripts/benchmark.mjs
```

Wait for the live telemetry pipeline to report healthy before running the benchmark. The client connects only to loopback through the dashboard proxy and marks all requests as generated. It uses 1, 4, and 8 concurrent workers in that order, with a maximum of 50 request starts per worker per second. Each endpoint and concurrency pair gets 16 warm-up requests followed by two runs of 96 requests. The structured output includes request counts, elapsed time, achieved throughput, nearest-rank percentiles, failed requests, and cache outcomes. The paired cache section uses 20 distinct history keys and requests each key twice in immediate succession. Allow at least eight seconds before repeating the paired test.

Use CLOUDPULSE_BENCHMARK_TO with a fixed RFC 3339 timestamp to hold the 15-minute history interval constant between runs. The recorded runs both queried 16:33–16:48 UTC at one-minute resolution. The endpoints were the 60-second live summary, historical query, service detail, sampled infrastructure health, alerts listing, and the latest 25 operational events within one hour.

## Hardened build results

Values are the arithmetic mean of the two independent runs for each row. Latency is client-observed through Nginx and includes receipt of the response body. It includes network, scheduling, queueing, proxy, and application time. Throughput is achieved at the configured pacing. The workload does not seek saturation.

| Endpoint | Concurrency | Requests/s | p50 ms | p95 ms | p99 ms |
| --- | ---: | ---: | ---: | ---: | ---: |
| Live summary | 1 | 31.59 | 5.03 | 8.63 | 13.91 |
| History | 1 | 32.66 | 9.10 | 21.93 | 27.73 |
| Service detail | 1 | 32.27 | 11.51 | 26.12 | 56.05 |
| Infrastructure health | 1 | 32.64 | 5.88 | 21.66 | 29.76 |
| Alerts | 1 | 32.66 | 3.59 | 4.99 | 8.70 |
| Events | 1 | 32.64 | 4.70 | 8.16 | 16.19 |
| Live summary | 4 | 130.88 | 3.98 | 5.25 | 6.30 |
| History | 4 | 129.37 | 5.04 | 8.16 | 9.99 |
| Service detail | 4 | 129.34 | 3.44 | 5.19 | 5.92 |
| Infrastructure health | 4 | 129.86 | 3.14 | 5.00 | 5.52 |
| Alerts | 4 | 128.33 | 4.39 | 6.45 | 9.42 |
| Events | 4 | 135.75 | 7.35 | 22.10 | 38.58 |
| Live summary | 8 | 262.22 | 5.78 | 13.78 | 27.93 |
| History | 8 | 261.53 | 5.86 | 9.08 | 11.43 |
| Service detail | 8 | 251.35 | 5.00 | 7.20 | 8.23 |
| Infrastructure health | 8 | 269.38 | 4.47 | 8.71 | 9.38 |
| Alerts | 8 | 262.85 | 4.80 | 6.70 | 7.38 |
| Events | 8 | 275.09 | 5.77 | 7.63 | 8.55 |

Both builds completed 3,456 timed requests with zero errors. Timed workload sections took 47.77 seconds before and 48.77 seconds after hardening, excluding warm-up and paired cache tests. The baseline at concurrency 8 achieved 263–304 requests/s across endpoints with p95 of 23.71–48.18 ms. The hardened build achieved 251–275 requests/s with p95 of 6.70–13.78 ms at the same concurrency. At concurrency 1, historical p95 increased from 7.85 to 21.93 ms. Host scheduling and background work were uncontrolled, and cache state and service-process age could differ. This comparison does not establish a speedup or a regression attributable to the code, and it cannot be extrapolated to production.

## Database and cache

The existing parameterized historical query was prepared with the production SQL in backend/internal/history/query.go and run with EXPLAIN (ANALYZE, BUFFERS) for a 15-minute range and the normal seven-day cutoff. PostgreSQL used the time index and a bitmap heap scan, processed 635 measurement rows, and returned 21 grouped rows. Planning took 25.382 ms and execution took 2.594 ms. Execution reported 23 shared buffer hits and a 72 KiB in-memory sort. The service/time indexes, eight-connection pool, aggregation, and retention behavior were kept unchanged.

In the hardened paired test, cold history requests measured 5.64 ms p50 and 8.88 ms p95. Immediate cache hits measured 3.58 ms p50 and 5.54 ms p95. Before hardening the same paired test measured 31.12/47.71 ms for misses and 26.31/64.40 ms for hits. The baseline tail was slower on hits, so consistent tail improvement is unproven. After warm-up, the suite observed 576/576 hits for the repeated history key and 564/576 hits for summary queries. These hit rates reflect repeated benchmark keys. History uses an eight-second TTL, with no per-key coalescing. The HTTP admission limit and database pool bound concurrent work during cache misses. The tests did not measure a large cold-key burst.

A spot check between runs showed 1.59 MiB of Redis reported memory against a 32 MiB volatile-LRU cap. Docker reported 12.78 MiB for the API, 39.43 MiB for PostgreSQL, and 7.52 MiB for Redis. These are point-in-time readings and do not represent peak load or a memory profile.

## Frontend and recovery

The production build emitted a 308.00 kB application entry (94.08 kB gzip), a 399.16 kB shared chart chunk (113.18 kB gzip), and a 24.36 kB stylesheet (5.67 kB gzip). Charts already use separate chunks. The React Query polling, cancellation, and refresh behavior were retained. The before and after build asset hashes matched.

The telemetry verifier exercises malformed events, Kafka interruption and recovery, and generated HTTP measurements. The storage verifier checks Redis expiration and fallback, PostgreSQL interruption and recovery, and history after API restart. The operations verifier checks measured alert triggering, acknowledgement, cooldown, recovery, and event pagination. Offset commits follow successful persistence. Replayed digests are deduplicated while retained, and eventual recovery depends on Kafka retaining the record long enough. Single-broker failure, broker or Collector buffer overflow, retention expiry, and process interruption can result in data loss. See the [storage details](telemetry-storage.md) and [operations reliability notes](operations.md).

Post-hardening verification passed for all three Compose scripts. The history verifier recorded 173 generated requests and found them after a restart. PostgreSQL recovered and persisted workload traffic produced during the interruption. Redis cache expiration and fallback, Kafka recovery and malformed-record handling, and measured alert lifecycle checks all passed with the existing volumes retained.

Go formatting, vet, build, race, and PostgreSQL integration checks passed. Statement coverage was 57.8% for API, 52.5% for history, 47.2% for operations, and 74.1% for telemetry. The executable entry points were covered by Compose smoke tests and reported zero statement coverage in the Go package suite. All ten Playwright tests passed, and the production build received a separate browser smoke check across the measured workspaces, both themes, keyboard navigation, and mobile layout.

## Portfolio interpretation

The paired history test measured approximately 36.5% lower median latency and 37.6% lower p95 latency for Redis hits compared with misses. These percentages apply only to that paired local test. The Phase 5 post-merge rerun completed the same 3,456 timed requests and 20 cache pairs with zero errors, but latency was higher. At eight workers it measured 78.8–153.47 requests/s and 85.185–168.266 ms p95 across individual runs. The benchmark was paced and does not establish maximum production capacity or an overall speedup.