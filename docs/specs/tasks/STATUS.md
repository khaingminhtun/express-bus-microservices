# Phase 0 status

- [x] Task 0.1 — Monorepo skeleton, service folders, Makefile, and linter
- [x] Task 0.2 — Docker Compose and networks
- [x] Task 0.3 — Database and NATS initialization
- [x] Task 0.4 — Kong API Gateway configuration
- [x] Task 0.5 — Shared Go packages and unit tests

Task 0.1 verification confirmed that Go resolves all four workspace modules, all five service skeletons contain their 40 `.gitkeep` files, and all eight Make targets expand correctly. `make tidy-pkg` completed with empty-module warnings. Go reported no packages for vet or race tests. Task 0.5 added the package source and tests. The architecture update also added the two stateless skeletons, `services/mobile-bff` and `services/web-bff`.

`make infra-up` passed. Compose reported pg-core, pg-geo, redis, nats, rustfs, and kong healthy, with Redis bound to `127.0.0.1:6379`. The AWS CLI initializer created all four buckets and exited 0. Its final `s3 ls` listed `kyc-docs`, `bus-defects`, `payment-slips`, and `road-alerts`.

Task 0.3 verification passed. Each core database owner connected to its own database, and PostgreSQL denied an actual connection from `auth_user` to `booking_db`. In `tracking_db`, `tracking_user` successfully queried PostGIS 3.7 and generated a UUIDv7. The host's NATS monitoring endpoint returned JetStream statistics at `/jsz`.

Task 0.4 verification passed. After the architecture update, Kong restarted healthy. Its Admin API listed three active paths with `strip_path: false`. The configured upstreams are `/api/v1/mobile` → `http://mobile-bff:4010`, `/api/v1/web` → `http://web-bff:4011`, and `/ws/tracking` → `http://tracking-eta-service:4004`. Global CORS and rate limiting at 120 requests per minute are configured.

Task 0.5 verification passed. `make tidy-pkg && make vet-pkg && make test-pkg` succeeded for events, outbox, jwtauth, and storage with the race detector enabled for every test run.

- [x] Phase 0 complete

## Phase 1 status

- [x] Task 1.1 — Auth module, sqlc configuration, and Goose migrations
- [x] Task 1.2 — Pure Go domain, ports, and services
- [x] Task 1.3 — Outbound adapters and generated SQL queries
- [x] Task 1.4 — Internal HTTP handlers and API startup
- [x] Task 1.5 — Integration tests and direct HTTP verification

Task 1.1 verification passed. Go lists the auth service and all four shared workspace modules. Goose applied versions 1 and 2 to `auth_db` as `auth_user`. PostgreSQL confirmed the five application tables (`users`, `gates`, `refresh_tokens`, `auth_audit_logs`, and `outbox_events`) and the valid ascending `outbox_events` index on `created_at` where `published_at IS NULL`. In a rolled-back transaction, `auth_user` inserted an audit row and PostgreSQL denied both an update and a delete on that row. The role also lacks `TRUNCATE` permission. At Task 1.1 the module contained no Go packages to vet or test.

Task 1.2 verification passed. From `services/auth-admin-service`, `go vet ./internal/core/...`, `go test -race ./internal/core/...`, and `golangci-lint run ./internal/core/...` passed with zero lint issues. In-memory tests exercised OTP expiry and consumption, Google login, access claims, concurrent refresh rotation and replay revocation, logout, KYC review decisions, cross-gate authorization, transaction rollback, and retrying staff token-version synchronization.

Task 1.3 verification passed. From `services/auth-admin-service`, `sqlc generate`, `sqlc vet`, `go mod tidy`, `go vet ./...`, `go test -race ./...`, and `golangci-lint run ./...` succeeded with zero lint issues. The race run exercised the existing core tests. Live PostgreSQL and Redis integration tests are scheduled for Task 1.5.

Task 1.4 verification passed. From `services/auth-admin-service`, `go mod tidy`, `go build ./cmd/api`, `go vet ./...`, `go test -race ./...`, and `golangci-lint run ./...` succeeded. Lint reported zero issues. An in-memory router check exercised all 13 routes, including health, invalid public request bodies, unauthenticated access to protected routes, and generated or forwarded request IDs.

Task 1.5 verification passed against local PostgreSQL `auth_db` and Redis DB 0. The integration tests covered OTP login, EdDSA signature verification, refresh rotation and replay invalidation, gate approval and rejection, and immediate staff JWT revocation. Forcing the final gate audit insert to fail rolled back the promotion, decision, and outbox write. From `services/auth-admin-service`, `go vet ./...`, `go test -count=1 -race ./...`, and `golangci-lint run ./...` passed with zero lint issues.

Direct requests to `127.0.0.1:4001` returned 200 for health, 204 for the OTP request, 200 for verification, and 200 for authenticated `/api/v1/auth/me` with the expected passenger identity. The API exited with status 0 on SIGTERM.

## Service configuration and Docker layout

The auth service owns its local environment template and root-context Go 1.26 Docker build. The root environment files hold shared Compose infrastructure settings. The `services` profile enables auth with internal dependency hostnames and read-only mounted JWT keys. The default Compose service list remains infrastructure-only.

Compose configuration validation passed with the default profile and with `services` enabled. The Docker build produced `auth-admin-service:dev`. Go vet and the unit race tests passed across all workspace modules. The existing auth integration tests could not connect to PostgreSQL at `127.0.0.1:5432`.

## Roadmap

- [x] Phase 1 — `auth-admin-service` (`:4001`, `auth_db`)
- [ ] Phase 2 — `fleet-service` (`:4002`, `fleet_db`)
- [ ] Phase 3 — `booking-parcel-service` (`:4003`, `booking_db`) & `notification-service` (worker, `notif_db`)
- [ ] Phase 4 — `tracking-eta-service` (`:4004`, `tracking_db`)
- [ ] Phase 5 — `mobile-bff` (`:4010`) & `web-bff` (`:4011`) over internal HTTP/JSON
