# Phase 0 Spec — Monorepo, Docker Infrastructure & Shared `pkg/` Modules

## 1. Objective
Set up the foundational Go 1.26+ (`go.work`) monorepo, local Docker Compose infrastructure (`pg-core`, `pg-geo`, `redis`, `nats`, `rustfs`, `kong`), the `services/` directory skeletons, and the 4 shared `pkg/` libraries required by all 5 microservices, with passing unit tests and verified database isolation.

---

## 2. Out of Scope / Non-Goals
- Do NOT implement any microservice business logic, HTTP endpoints, `go.mod` modules inside `services/`, or service-specific database migrations in this phase (handled in Phases 1–4).
- Do NOT implement BFF Go modules or handlers in Phase 0 (stateless directory skeletons only; implemented in Phase 5).
- Do NOT add OpenTelemetry, Prometheus, or Kubernetes manifests yet (deferred until the first vertical slice is running).

---

## 3. Target Folder Structure
```text
express-bus-microservices/
├── AGENTS.md
├── go.work
├── docker-compose.yml
├── .env.example
├── Makefile
├── .golangci.yml
├── docs/
│   └── specs/
│       └── tasks/
│           ├── STATUS.md
│           └── phase-0-infra.md
├── gateway/
│   └── kong.yml
├── infra/
│   ├── postgres-core/
│   │   └── init-dbs.sql
│   ├── postgres-geo/
│   │   └── init-postgis.sql
│   └── nats/
│       └── nats-server.conf
├── pkg/
│   ├── events/                      # Shared NATS subject constants & UUIDv7 event envelope
│   ├── outbox/                      # Transactional Outbox relay worker (pgx/v5 -> nats.go JetStream)
│   ├── jwtauth/                     # chi/v5 middleware: jwt/v5 (EdDSA/RS256) + go-redis/v9 tv:<user_id>
│   └── storage/                     # aws-sdk-go-v2 S3 Presigned URL generator (RustFS dev / Cloudflare R2 prod)
└── services/                        # Domain services (Phases 1–4) and stateless BFFs (Phase 5)
    ├── auth-admin-service/          # Phase 1 (:4001, auth_db)
    │   ├── cmd/api/
    │   ├── migrations/
    │   ├── sql/queries/
    │   └── internal/
    │       ├── core/{domain,ports,service}/
    │       └── adapters/{inbound/http,outbound/postgres}/
    ├── fleet-service/               # Phase 2 (:4002, fleet_db)
    │   ├── cmd/api/
    │   ├── migrations/
    │   ├── sql/queries/
    │   └── internal/
    │       ├── core/{domain,ports,service}/
    │       └── adapters/{inbound/http,outbound/postgres}/
    ├── booking-parcel-service/      # Phase 3 (:4003, booking_db)
    │   ├── cmd/api/
    │   ├── migrations/
    │   ├── sql/queries/
    │   └── internal/
    │       ├── core/{domain,ports,service}/
    │       └── adapters/{inbound/http,outbound/postgres}/
    ├── notification-service/        # Phase 3 (Worker, no HTTP port, notif_db)
    │   ├── cmd/worker/
    │   ├── migrations/
    │   ├── sql/queries/
    │   └── internal/
    │       ├── core/{domain,ports,service}/
    │       └── adapters/{inbound/nats,outbound/postgres}/
    ├── mobile-bff/                  # Phase 5 (:4010)
    │   ├── cmd/api/
    │   ├── internal/handlers/
    │   └── internal/clients/
    ├── web-bff/                     # Phase 5 (:4011)
    │   ├── cmd/api/
    │   ├── internal/handlers/
    │   └── internal/clients/
    └── tracking-eta-service/        # Phase 4 (:4004, tracking_db)
        ├── cmd/api/
        ├── migrations/
        ├── sql/queries/
        └── internal/
            ├── core/{domain,ports,service}/
            └── adapters/{inbound/http,outbound/postgres}/
```

---

## 4. Task Breakdown

### Task 0.1 — Monorepo Skeleton, `services/` Folders, `Makefile` & Linter
- Create `go.work` (Go 1.26+) linking `./pkg/events`, `./pkg/outbox`, `./pkg/jwtauth`, and `./pkg/storage`, with a minimal `go.mod` in each `pkg/*` folder so the workspace resolves immediately (each service module will be added via `go work use ./services/<name>` in Phases 1–4).
- Scaffold all 5 `services/` hexagonal directory skeletons shown in Section 3 with `.gitkeep` files in each leaf directory so Git tracks the layout cleanly.
- Create `.env.example` containing DB credentials (`pg-core`, `pg-geo`), Redis URL, NATS URL, RustFS/R2 credentials, and JWT key paths.
- Create `.gitignore` ignoring `.env`, `*.pem`, `*.key`, `bin/`, `dist/`, and `coverage.out`.
- Create `Makefile` with `infra-up`, `infra-down`, `infra-logs`, `tidy-pkg`, `vet-pkg`, `test-pkg`, `lint`, and `verify-db` targets.
- Create `.golangci.yml` with a `depguard` rule blocking `pgx`, `nats`, `redis`, `chi`, `aws-sdk`, and `orb` imports inside `**/internal/core/**`.

### Task 0.2 — Docker Compose & Networks (`docker-compose.yml`)
- Define 3 isolated Docker bridge networks: `edge_net`, `service_net`, and `data_net`.
- Configure healthchecks on every long-running infrastructure container:
  - `pg-core` (`postgres:18-alpine`, `data_net`) — mount volume at `/var/lib/postgresql` (PG 18+ standard) and mount `infra/postgres-core/init-dbs.sql` at `/docker-entrypoint-initdb.d/01-init-dbs.sql:ro`.
  - `pg-geo` (`postgis/postgis:18-3.7-alpine`, `data_net`) — mount volume at `/var/lib/postgresql` and mount `infra/postgres-geo/init-postgis.sql` at `/docker-entrypoint-initdb.d/01-init-postgis.sql:ro`.
  - `redis` (`redis:7-alpine`, `data_net`) — enable AOF persistence (`--appendonly yes`).
  - `nats` (`nats:2.10-alpine`, `data_net`) — enable JetStream with `-c /etc/nats/nats-server.conf`.
  - `rustfs` (`rustfs/rustfs:latest`, `data_net`) — expose S3 API on `127.0.0.1:9000` and Web Console on `127.0.0.1:9001` (`RUSTFS_CONSOLE_ENABLE=true`, named volume `rustfs_data:/data`, healthcheck on `http://127.0.0.1:9000/health`), plus one-shot `rustfs-init` (`amazon/aws-cli:latest`) using the RustFS credentials as `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY` with `AWS_DEFAULT_REGION=us-east-1`. Against `http://rustfs:9000`, check each bucket with `s3api head-bucket`, create missing buckets with `s3 mb`, and verify the bucket list with `s3 ls`. The required buckets are `kyc-docs`, `bus-defects`, `payment-slips`, and `road-alerts`.
  - `kong` (`kong:3.9`, `edge_net` + `service_net`) — DB-less declarative mode mounting `gateway/kong.yml`.

### Task 0.3 — Database & NATS Init Scripts
- **Important SQL Constraint:** PostgreSQL does NOT expand environment variables inside `.sql` files under `/docker-entrypoint-initdb.d/`. Use literal local dev passwords directly in `init-dbs.sql` and `init-postgis.sql` matching `.env.example` (never use `${VAR}` placeholders in `.sql`).
- `infra/postgres-core/init-dbs.sql`:
  - Create 4 isolated logical databases (`auth_db`, `fleet_db`, `booking_db`, `notif_db`) and 4 dedicated users (`auth_user`, `fleet_user`, `booking_user`, `notif_user`) with literal dev passwords matching `.env.example` (`auth_dev_pass`, `fleet_dev_pass`, `booking_dev_pass`, `notif_dev_pass`).
  - Enforce `REVOKE ALL ON DATABASE ... FROM PUBLIC`, grant privileges strictly to each database's owner, and connect to each database (`\connect <db>`) to run `GRANT ALL ON SCHEMA public TO <owner>;`.
- `infra/postgres-geo/init-postgis.sql`:
  - Create `tracking_db` and `tracking_user` (literal dev password `tracking_dev_pass` matching `.env.example`), revoke `PUBLIC` access, connect to `tracking_db`, run `CREATE EXTENSION IF NOT EXISTS postgis;`, and run `GRANT ALL ON SCHEMA public TO tracking_user;`.
- `infra/nats/nats-server.conf`:
  - Enable `jetstream { store_dir: "/data/jetstream" }` and HTTP monitoring on port `8222`.

### Task 0.4 — Kong API Gateway Config (`gateway/kong.yml`)
- Use DB-less `_format_version: "3.0"` and set `strip_path: false` on all three routes.
  - `/api/v1/mobile` -> `http://mobile-bff:4010`
  - `/api/v1/web` -> `http://web-bff:4011`
  - `/ws/tracking` -> `http://tracking-eta-service:4004` (direct WebSocket route)
- In Phase 5, the BFFs call the four domain HTTP services over `service_net` using internal HTTP/JSON.
- Configure global `rate-limiting` (`120` req/min) and `cors` plugins.

### Task 0.5 — Shared `pkg/` Modules + Unit Tests
1. **`pkg/events`**:
   - Define `StreamName = "LOGISTICS"`, `StreamWildcard = "logistics.>"`, and subject constants:
     - `logistics.auth.gate_approved`, `logistics.auth.staff_revoked`
     - `logistics.fleet.bus_swapped`, `logistics.fleet.driver_unfit`, `logistics.fleet.bus_needs_repair`
     - `logistics.booking.ticket_confirmed`, `logistics.booking.parcel_arrived`
     - `logistics.tracking.road_alert_created`, `logistics.tracking.trip_arrived`
   - Provide a UUIDv7-tagged `Envelope` struct (`EventID`, `Topic`, `OccurredAt`, `Payload`) with unit tests.
2. **`pkg/outbox`** (`pgx/v5` + `nats.go` + `log/slog`):
   - Background relay worker polling `outbox_events` every `500ms` via `SELECT id, topic, payload FROM outbox_events WHERE published_at IS NULL ORDER BY created_at ASC LIMIT 50 FOR UPDATE SKIP LOCKED`.
   - Publish to NATS JetStream with `Nats-Msg-Id: <event_id>` deduplication header, mark `published_at = NOW()` on success (or increment `retry_count` and store `last_error` on failure), and support graceful shutdown via `context.Context`.
   - Include unit tests covering polling, publish failure handling, and graceful shutdown.
3. **`pkg/jwtauth`** (`jwt/v5` + `go-redis/v9` + `net/http` for `chi/v5`):
   - Verify EdDSA/RS256 JWT signatures and expiration using `JWT_PUBLIC_KEY`.
   - Check Redis DB 0 key `tv:<user_id>` against the JWT `tv` claim and return `401 Unauthorized` on mismatch (instant staff revocation).
   - Provide context helpers (`WithClaims`, `FromContext`) and `RequireRoles(...)` middleware with unit tests covering valid auth, expired/bad signature, instant revoke (`401`), and role mismatch (`403`).
4. **`pkg/storage`** (`aws-sdk-go-v2/service/s3`):
   - Provide `PresignPutURL(ctx, bucket, key, contentType, contentLength, ttl)` and `PresignGetURL(ctx, bucket, key, ttl)` compatible with both local RustFS and production Cloudflare R2, with unit tests.

---

## 5. Definition of Done
Phase 0 is complete only when all checks below pass without errors:

1. All 5 hexagonal domain skeletons and both stateless BFF skeletons (`mobile-bff` and `web-bff`) exist under `services/` as shown in Section 3.
2. `cp .env.example .env && make infra-up` -> all infrastructure containers report `healthy` and `rustfs-init` exits `0`.
3. `pg-core` contains `auth_db`, `fleet_db`, `booking_db`, and `notif_db`, and `auth_user` is denied access to `booking_db`.
4. `pg-geo` executes `SELECT PostGIS_Version(), uuidv7();` successfully as `tracking_user`.
5. `make tidy-pkg && make vet-pkg && make test-pkg` passes with `-race` enabled.
6. `docs/specs/tasks/STATUS.md` is created/updated with Phase 0 marked `[x]`.