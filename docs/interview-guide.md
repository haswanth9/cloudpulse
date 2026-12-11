# CloudPulse technical interview guide

Start with the [architecture](architecture.md), then follow one measured request through ingestion, persistence, querying, and the alert lifecycle. The answers describe the local implementation. Future designs are labeled explicitly.

## Go and HTTP

1. **What runs in the Go process?**\
   The process serves the HTTP API, configures the OpenTelemetry SDK, consumes Kafka telemetry, maintains PostgreSQL history, and runs the alert evaluator and dependency probes. PostgreSQL, Redis, Kafka, and the Collector run separately in Compose.

2. **Why did you use Go's standard HTTP server?**\
   The routes have a small surface and Go's method-aware ServeMux supports the required routing. Standard context, timeouts, and HTTP test tools are sufficient here. A larger framework might help with contracts or middleware conventions if the API evolves.

3. **How do you bound concurrency?**\
   The HTTP middleware uses 64 admission slots for requests outside liveness. The database pool caps connections at eight. The consumer holds one batch of up to 32 records and decodes it with at most four workers.

4. **What cancels work when a request or process stops?**\
   HTTP request contexts propagate to storage and cache work with shorter deadlines. On process shutdown, signal cancellation stops background loops and retry waits, and the server and metrics provider have bounded shutdown windows.

5. **What does the API health endpoint prove?**\
   It confirms that the Go HTTP process can respond. Pipeline health separately reports broker reachability and sample freshness. Storage health reports database readiness and Redis counters.

6. **How do you return useful errors without leaking internals?**\
   Validate query and body inputs and return generic structured errors. Typical cases include 400 for invalid input, 403 for invalid browser origin or Host, and 503 for unavailable dependency-backed data.

7. **How do you constrain expensive history requests?**\
   Require the supported service, whole-second RFC3339 timestamps, an approved interval, a bounded time range, and no more than 240 buckets. SQL parameters and a short deadline constrain database work.

## Browser and accessibility

8. **How is the frontend organized?**\
   React and TypeScript render dedicated measured workspaces and separate simulated overview views. TanStack Query manages request state and caching. The browser calls the same-origin API behind Nginx or the Vite development proxy.

9. **Why poll instead of using WebSockets?**\
   Bounded periodic reads are easy to debug and recover in a local, single-service console. A streaming channel could improve freshness for more clients, with extra reconnect, authorization, and backpressure work.

10. **How are generated and simulated data distinguished?**\
    Generated traffic consists of real requests tagged by the local workload client. It has a separate measured series. The demonstration workspace uses fixed simulated data. Unavailable real telemetry stays unavailable in measured views.

11. **What accessibility features can you demonstrate?**\
    Keyboard workspace navigation, the command palette, visible focus, chart inspection and tables, responsive views, dark and light themes, and reduced-motion support. Playwright exercises keyboard and narrow viewport behavior, and axe checks are automated.

## Telemetry and Kafka

12. **Where do measurements originate?**\
    The Go SDK records request and error counters, latency histograms, and Go runtime gauges. It exports OTLP metrics via HTTP to the Collector at roughly three-second intervals. Preview polls, liveness probes, and HEAD requests are excluded from workload metrics.

13. **Why put a Collector between the SDK and Kafka?**\
    The Collector centralizes batching, flow controls, and Kafka export. It can change export configuration independently of API instrumentation. Direct export is simpler when those operational controls are unnecessary.

14. **What contract does the Kafka topic use?**\
    `cloudpulse.metrics.v1` carries OTLP protobuf. The consumer expects the configured service and schema version. Normalization accepts bounded records and known metrics and categorizes HTTP measurements by local or generated source.

15. **How are topic and group configured?**\
    Compose initializes one three-partition topic on one replica. The Collector partitions by resource attributes. The Go consumer uses a fixed group and explicit commits. Three partitions do not guarantee balanced traffic for one repeated resource identity.

16. **When are offsets committed?**\
    After valid records in the batch are successfully persisted when storage is enabled. Malformed records are skipped and count toward progress. A failed offset commit can cause replay.

17. **What happens during PostgreSQL downtime?**\
    The consumer retains one bounded batch and retries with capped backoff. It does not continue fetching unbounded batches, and Kafka offsets remain uncommitted for that batch. The rolling window may become stale.

18. **Is ingestion exactly once?**\
    No. An exact payload digest suppresses replay while retained. Different encodings or payload groupings can bypass that identity. Broker retention and in-memory exporter buffers can also cause loss.

19. **When would Kafka be overkill?**\
    A small single-service deployment can write directly to PostgreSQL if durability, replay, and independent buffering are unnecessary. The broker is used here to explore and verify those trade-offs.

## Storage and analytics

20. **What is persisted?**\
    Service identifiers, normalized measurement rows, replay digests, applied migrations, alert rules, incidents, and structured operational events. Compose keeps the PostgreSQL data directory in a named volume.

21. **How are history and retention indexed?**\
    Measurement indexes cover service plus timestamp and separate timestamp-oriented retention work. Replay digests have a unique primary key. Query plans can choose the available timestamp index when it is more useful.

22. **How are batching and deduplication atomic?**\
    PostgreSQL claims unseen digests and bulk-inserts their corresponding measurements with COPY in one transaction. If the transaction fails, neither its digest claims nor measurement rows commit.

23. **How do you calculate error rates and mean latency?**\
    Sum request and error deltas and divide total errors by total requests. Divide summed histogram duration by the total number of observations. Missing denominators yield null, which avoids inventing a zero measurement.

24. **Why might time buckets look different from request timestamps?**\
    A delta is assigned by its collection timestamp, so it can include work from before the bucket boundary. Historical runtime gauges are sample means. Historical traffic percentiles are not materialized.

25. **What is the Redis strategy?**\
    Use versioned keys based on validated query dimensions. Live summary keys also include a server second. Entries expire after two seconds for live or eight for history. Redis uses a 32 MiB volatile-LRU limit.

26. **Does Redis failure stop historical analytics?**\
    Redis failure returns a cache bypass so PostgreSQL can answer. If PostgreSQL is also unavailable, an uncached request can return 503. A previously cached hit may still be served for its short TTL while Redis is reachable.

27. **What did you learn from EXPLAIN ANALYZE?**\
    The representative 15-minute query used a time index, read 635 measurements, returned 21 grouped rows, and executed in 2.594 ms on the local fixture. That is one query-plan observation. It does not justify a new index or predict workload-scale latency.

## Operations, resilience, and security

28. **How does an alert open?**\
    The evaluator observes a valid measurement crossing a strict threshold, tracks pending time, and opens an incident once sustain and cooldown requirements are met. Missing observations clear pending time.

29. **How do acknowledgement, recovery, and cooldown differ?**\
    Acknowledgement adds a timestamp and leaves the incident open. Measured recovery resolves it and begins cooldown. A new sustained breach must wait for the cooldown to expire.

30. **How do you prevent duplicate incidents and acknowledgement events?**\
    PostgreSQL guards one open incident per rule with a partial unique index. Acknowledgement updates only an eligible incident, and repeated acknowledgement is idempotent. Lifecycle writes and corresponding event rows share transactions.

31. **Why use cursor-based event pagination?**\
    Event IDs provide a stable descending order even as newer events arrive. The next-page boundary is the returned cursor. Filter, time range, and page size are validated and SQL-bound.

32. **What can be observed during a dependency failure?**\
    Infrastructure probes expose broker, database, Redis, and Collector availability. Stream freshness and API liveness remain distinct. The Compose suite interrupts each dependency and verifies recovery within the controlled local scenario.

33. **What prevents cross-origin alert mutations?**\
    The API checks local Host names, same-origin browser Origin, and Fetch Metadata. Mutations require bounded JSON and the proxy preserves the incoming Host. Local CLI access is permitted. These checks do not provide user authentication.

34. **How is the container and network boundary enforced?**\
    Only loopback publishes the web, API, and Collector health endpoints. Storage, Kafka, and OTLP ingestion are internal. The API runs non-root with no capabilities, no new privileges, and a read-only root filesystem.

35. **What does the threat model leave open?**\
    Local programs and processes with access to the private network are trusted. There is no TLS identity, authorization, or multi-tenant isolation. Application dependency scans do not cover container OS packages.

## Verification and system design

36. **Which checks run in CI?**\
    Backend formatting, vet, vulnerability scan, build, and race tests with PostgreSQL integration. Frontend dependency audit, formatting, lint, type checks, build, and Playwright. Compose checks security, telemetry, storage recovery, alert lifecycle, and events.

37. **Why run tests with Go's race detector?**\
    Concurrent state such as the live window and processing paths needs runtime synchronization verification. The race detector checks exercised paths and schedules. It cannot prove all possible executions are race-free.

38. **How did you benchmark responsibly?**\
    Use paced loopback traffic, fixed concurrency levels, warm-up, repeated runs, fixed historical inputs for paired comparisons, and client-observed latency through the proxy. Report percentiles and errors along with environment details.

39. **What do the numbers establish?**\
    The original hardened run completed 3,456 timed requests without errors and showed lower paired historical latency on Redis hits than misses. Post-merge latency varied. Neither maximum capacity nor an overall performance improvement follows from these results.

40. **What would production multi-tenancy require?**\
    As a future design, introduce authenticated tenants, enforce ownership on every query and mutation, scope cache keys and topics or event routing, add credential and TLS management, replicate critical services, and measure SLOs under sustained traffic and failures. None of those follow automatically from running Compose locally.
