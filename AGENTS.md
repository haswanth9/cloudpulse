# CloudPulse contributor instructions

Read `README.md` for the project vision and `ROADMAP.md` for sequencing. During project setup, keep changes to repository setup and documentation. Begin application work only when requested.

## Scope and configuration

- Keep changes inside this repository. Obtain approval before installing system software, deploying infrastructure, creating a remote repository, or pushing the initial code.
- Keep credentials, production telemetry, and local service data out of Git. Use placeholders in committed configuration examples. Commit dependency lockfiles, Go checksum files, and database migrations alongside related changes.
- Follow existing module and package conventions as they develop. Keep Go API contracts and the React TypeScript client aligned. Document configuration and interface changes alongside the code.

## Implementation and verification

- Follow the roadmap for PostgreSQL persistence, Redis caching, Kafka processing, and OpenTelemetry instrumentation. Preserve tenant isolation through storage, query, and cache paths.
- Make ingestion retries bounded and account for duplicate events. Exclude secrets and sensitive payloads from application logs, traces, and test fixtures.
- Once tooling exists, format Go with `gofmt` and run `go test ./...` from the relevant Go module. Use the frontend's package scripts for type checks, linting, tests, and builds.
- Exercise changes to service boundaries with integration tests using Docker Compose when available. Report which checks ran and any missing prerequisites.
