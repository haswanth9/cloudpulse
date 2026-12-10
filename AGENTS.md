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

## Frontend and UI/UX quality standards

- Build a premium, modern enterprise SaaS dashboard. Draw inspiration from Linear, Vercel, Datadog, and Grafana while developing a distinct CloudPulse design. Avoid generic AI-generated layouts and visual treatments.
- Use consistent typography, spacing, and color palettes across polished dark and light themes. Support responsive desktop, tablet, and mobile layouts with a collapsible sidebar and intuitive navigation.
- Provide interactive real-time charts and analytics, smooth animations, and micro-interactions that communicate state. Respect reduced-motion preferences.
- Design loading skeletons, toast notifications, empty states, and actionable error states. Use accessible components with visible focus and keyboard navigation.
- Prefer React, TypeScript, Tailwind CSS, shadcn/ui, Motion, Recharts, Lucide icons, and TanStack Query where appropriate. Automate frontend workflows with Playwright.

## Backend and engineering quality standards

- Use a production-oriented architecture with clean, modular, maintainable code. Secure APIs with authentication, authorization, and input validation.
- Maintain unit, integration, and end-to-end tests. Containerize services with Docker and use GitHub Actions for CI/CD. Run deployments only with approval.
- Benchmark performance with reproducible workloads and record actual measurements and test conditions. Maintain professional documentation and architecture diagrams as the system evolves.
- Describe implemented functionality and verified outcomes accurately. Never fabricate functionality, test results, or performance claims.
