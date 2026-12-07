# Phase 0 Spec — Monorepo, Docker Infrastructure & Shared `pkg/` Modules

## 1. Objective
Set up the foundational Go 1.26+ (`go.work`) monorepo, local Docker Compose infrastructure (`pg-core`, `pg-geo`, `redis`, `nats`, `minio`, `kong`), the `services/` directory skeletons, and the 4 shared `pkg/` libraries required by all 5 microservices, with passing unit tests and verified database isolation.

---

## 2. Out of Scope / Non-Goals
- Do NOT implement any microservice business logic, HTTP endpoints, `go.mod` modules inside `services/`, or service-specific database migrations in this phase (handled in Phases 1–4).
- Do NOT create any BFF services.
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
│   └── storage/                     # aws-sdk-go-v2 S3 Presigned URL generator (MinIO dev / Cloudflare R2 prod)
└── services/                        # Hexagonal service skeletons (populated in Phases 1–4)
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
    └── tracking-eta-service/        # Phase 4 (:4004, tracking_db)
        ├── cmd/api/
        ├── migrations/
        ├── sql/queries/
        └── internal/
            ├── core/{domain,ports,service}/
            └── adapters/{inbound/http,outbound/postgres}/