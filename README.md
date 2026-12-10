# CloudPulse

CloudPulse is a planned real-time infrastructure monitoring and observability platform for teams operating distributed systems. It will help operators see service health, investigate incidents, and correlate metrics, logs, and traces across services and environments.

## Project vision

- Ingest telemetry from OpenTelemetry collectors and make recent signals available for live investigation.
- Give operators a web console for exploring service health, following requests across service boundaries, and investigating alerts alongside related telemetry.
- Keep ingestion and processing independently scalable. Define how the platform handles backpressure, retries, duplicate events, and telemetry retention.
- Build for production operations with authenticated access, tenant isolation, observable pipelines, and tested recovery procedures.

## Planned architecture

OpenTelemetry collectors will send telemetry to a Go ingestion service. Kafka will buffer events for asynchronous processing by Go workers. PostgreSQL will store platform configuration and the initial queryable telemetry data within defined retention limits. Redis will cache frequently requested data. A React and TypeScript console will use Go query APIs and a live update stream.

CloudPulse is in project setup. See the [development roadmap](ROADMAP.md) for the implementation phases.
