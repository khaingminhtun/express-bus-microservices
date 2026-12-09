# AGENTS.md — Project Constitution (`express-bus-microservices`)

This file defines the mandatory rules for all AI Coding Agents working on `express-bus-microservices` (Myanmar Express Bus Ticketing & Parcel Logistics Platform). Always read this file before writing any code.

---

## 1. System Architecture (2-BFF + Internal HTTP)
- **Workspace:** Go 1.26+ (`go.work` Monorepo)
- **Architecture:** Hexagonal Architecture (Ports & Adapters) + Event-Driven (Transactional Outbox + NATS JetStream)
- Kong routes `/api/v1/mobile` to `mobile-bff:4010` for the Passenger/Driver Flutter App and `/api/v1/web` to `web-bff:4011` for the Gate & Super Admin Web.
- Both BFFs are stateless and have no PostgreSQL database. They use `github.com/go-chi/chi/v5` for routing, `golang.org/x/sync/errgroup` for concurrent calls, `github.com/sony/gobreaker/v2` for circuit breakers, and `pkg/jwtauth` for authentication.
- The Mobile App serves `PASSENGER` and `DRIVER` only. Show the Passenger Mode / Driver Mode switcher only when `roles` contains `DRIVER`. Mobile sign-in grants users with `GATE_OFFICER`, `GATE_OWNER`, or `SUPER_ADMIN` strictly passenger behavior. The Web Dashboard serves `GATE_OFFICER`, `GATE_OWNER`, and `SUPER_ADMIN` only.
- Kong routes `/ws/tracking` directly to `tracking-eta-service:4004`, bypassing both BFFs.
- The BFFs call the four domain HTTP services over `service_net` using internal HTTP/JSON.
  - `auth-admin-service` (`:4001`, `auth_db`)
  - `fleet-service` (`:4002`, `fleet_db`)
  - `booking-parcel-service` (`:4003`, `booking_db`)
  - `tracking-eta-service` (`:4004`, `tracking_db`)
- `notification-service` (Background Worker with no HTTP port, `notif_db`)
- **Data Infrastructure (`data_net`):**
  - `pg-core` (`postgres:18-alpine`): `auth_db`, `fleet_db`, `booking_db`, `notif_db` (logical isolation + dedicated DB users)
  - `pg-geo` (`postgis/postgis:18-3.7-alpine`): `tracking_db` (dedicated server for GPS and PostGIS spatial queries)
  - `Redis`: DB 0 (Auth OTP, `tv:<user_id>`, Rate Limit) | DB 1 (15-min Seat Lock) | DB 2 (Live Bus GEO)
  - `NATS JetStream`: Stream `LOGISTICS`, Subjects `logistics.>`
  - `Object Storage`: RustFS (Dev) / Cloudflare R2 (Prod) — S3 Presigned URLs only
- Every microservice under `services/<name>/` must include its own tracked `.env.example`, gitignored local `.env`, and multi-stage `Dockerfile`. Keep root `.env` and `.env.example` limited to shared Docker Compose infrastructure settings.
- Build service Dockerfiles with the repository root (`.`) as the build context so `go.work` and `pkg/*` resolve. Compile Go binaries with `CGO_ENABLED=0` and `-ldflags="-s -w"`.
- Whenever a new microservice is added under `services/<name>/`, add its folder name to `strategy.matrix.service` in both jobs in `.github/workflows/pipeline.yml`.

---

## 2. Locked Go Tech Stack
Do not introduce alternative frameworks. Use only the following packages consistently across all services:
- **HTTP Router & Validation:** `github.com/go-chi/chi/v5`, `github.com/go-playground/validator/v10`
- **WebSockets:** `github.com/coder/websocket` (for `tracking-eta-service` `/ws/tracking`)
- **PostgreSQL & PostGIS:** `github.com/jackc/pgx/v5` (`pgxpool`), `sqlc`, `github.com/pressly/goose/v3`, `github.com/paulmach/orb`
- **Redis & NATS:** `github.com/redis/go-redis/v9`, `github.com/nats-io/nats.go` (`jetstream`)
- **Security & Auth:** `github.com/golang-jwt/jwt/v5` (EdDSA/RS256), `google.golang.org/api/idtoken`, `golang.org/x/crypto/bcrypt`, `github.com/google/uuid` (`uuid.NewV7()`)
- **Object Storage:** `github.com/aws/aws-sdk-go-v2/service/s3` (RustFS & Cloudflare R2 Presigned URLs)
- **Resilience, Config & Logging:** `github.com/sony/gobreaker/v2`, `golang.org/x/sync/errgroup`, `log/slog` (stdlib), `github.com/caarlos0/env/v11`
- **Testing & Linting:** `github.com/stretchr/testify`, `testcontainers-go`, `golangci-lint`

---

## 3. Strict Hexagonal Boundaries
- `internal/core/` (`domain`, `ports`, `service`) MUST remain **pure Go**.
- NEVER import `pgx`, `sqlc`, `pgtype`, `nats`, `redis`, `chi`, `aws-sdk`, or `orb` inside `internal/core/`.
- Map all `sqlc` generated models and `pgtype.*` types to pure Go domain structs strictly inside `internal/adapters/outbound/postgres/`.
- Never place business logic inside HTTP handlers (`internal/adapters/inbound/http/`). Handlers must only validate DTOs and delegate to `internal/core/service`.
- All HTTP endpoints in `auth-admin-service`, `fleet-service`, `booking-parcel-service`, `tracking-eta-service`, `notification-service`, and both BFFs must use the `pkg/httpx` JSON envelopes and install `RequestID` followed by `Recoverer`. Use `*httpx.AppError` for expected domain failures, with application-authored public codes, messages, and field details. Wrap operational causes and respond through `httpx.WriteJSON` or `httpx.WriteError`. Never include `err.Error()`, submitted values, driver details, or credentials in HTTP errors. Keep request bodies, tokens, OTPs, passwords, and presigned URL query strings out of logs.

---

## 4. Database, Event-Driven & Security Rules
- **Database-per-Service:** NEVER run SQL `JOIN`s or queries across different logical databases. Store IDs from other databases strictly as `UUID` logical references.
- **Data Types:**
  - All primary keys: `UUID PRIMARY KEY DEFAULT uuidv7()`
  - All monetary values (MMK): `BIGINT` (never use `FLOAT` or `DECIMAL`)
  - All timestamps: `TIMESTAMPTZ` (UTC)
  - PostGIS points: `GEOMETRY(Point, 4326)` — always pass longitude first: `ST_MakePoint(longitude, latitude)`.
- **Migrations:** All schema changes MUST be written as Goose migrations inside `services/<name>/migrations/`. Never modify already-committed migration files; always add a new migration file.
- **Audit Logs:** All `*_audit_logs` tables must be append-only (`REVOKE UPDATE, DELETE`).
- **Transactional Outbox:** Always write business state updates AND insert into `outbox_events` within the **same `pgx.Tx` transaction**.
- **Idempotent Consumers:** Every service consuming NATS events (`notification-service`, `booking-parcel-service`) MUST check `processed_events` (`INSERT ... ON CONFLICT DO NOTHING`) before processing.
- **Stateless Auth:** Only `auth-admin-service` holds `JWT_PRIVATE_KEY`. All other services must verify tokens statelessly via `pkg/jwtauth` using `JWT_PUBLIC_KEY` + Redis `tv:<user_id>`.
- **Direct Uploads:** Never proxy images or PDFs through Go backends. Generate Presigned URLs via `pkg/storage` so clients upload directly to RustFS/R2.

---

## 5. AI Agent Workflow
1. **Plan First:** Before writing code for any new task, present a step-by-step plan listing every file to be created or modified.
2. **Small Scope:** Implement only the approved task. Do not add unrequested features or unrelated refactoring.
3. **Verify:** After writing code, run `go vet ./...` and `go test -race ./...` and confirm all checks pass.
4. **Sync Spec:** Update `docs/specs/tasks/STATUS.md` upon completing each task.
