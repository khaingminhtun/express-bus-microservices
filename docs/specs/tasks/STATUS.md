# Phase 0 status

- [x] Task 0.1 — Monorepo skeleton, service folders, Makefile, and linter
- [x] Task 0.2 — Docker Compose and networks
- [x] Task 0.3 — Database and NATS initialization
- [x] Task 0.4 — Kong API Gateway configuration
- [x] Task 0.5 — Shared Go packages and unit tests

Task 0.1 verification confirmed that Go resolves all four workspace modules, all five service skeletons contain their 40 `.gitkeep` files, and all eight Make targets expand correctly. `make tidy-pkg` completed with empty-module warnings. Go reported no packages for vet or race tests. Task 0.5 adds the package source and tests.

`make infra-up` passed. Compose reported pg-core, pg-geo, redis, nats, rustfs, and kong healthy, with Redis bound to `127.0.0.1:6379`. The AWS CLI initializer created all four buckets and exited 0. Its final `s3 ls` listed `kyc-docs`, `bus-defects`, `payment-slips`, and `road-alerts`.

Task 0.3 verification passed. Each core database owner connected to its own database, and PostgreSQL denied an actual connection from `auth_user` to `booking_db`. In `tracking_db`, `tracking_user` successfully queried PostGIS 3.7 and generated a UUIDv7. The host's NATS monitoring endpoint returned JetStream statistics at `/jsz`.

Task 0.4 verification passed. Kong's Admin API listed all five routes covering the ten specified paths, including `/ws/tracking`, and both global plugins, CORS and rate limiting at 120 requests per minute.

Task 0.5 verification passed. `make tidy-pkg && make vet-pkg && make test-pkg` succeeded for events, outbox, jwtauth, and storage with the race detector enabled for every test run.

- [x] Phase 0 complete

## Roadmap

- [ ] Phase 5 — Implement `mobile-bff` for the Passenger/Driver Flutter App and `web-bff` for the Gate & Super Admin Web. Both call domain services over internal HTTP/JSON.
