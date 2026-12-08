Update `docs/specs/tasks/STATUS.md` to reflect the verified 2-BFF + Internal HTTP architecture:

1. Under Task 0.1 notes, add that the 2 stateless BFF skeletons (`services/mobile-bff` and `services/web-bff`) are also in place.
2. Under Task 0.4 notes, update the verified Kong state to the 3 active routes (`/api/v1/mobile` -> `http://mobile-bff:4010`, `/api/v1/web` -> `http://web-bff:4011`, `/ws/tracking` -> `http://tracking-eta-service:4004`, all `strip_path: false`) plus global CORS and 120 req/min rate limiting.
3. Under `## Roadmap`, list all remaining phases in order:
   - [ ] Phase 1 — `auth-admin-service` (`:4001`, `auth_db`)
   - [ ] Phase 2 — `fleet-service` (`:4002`, `fleet_db`)
   - [ ] Phase 3 — `booking-parcel-service` (`:4003`, `booking_db`) & `notification-service` (Worker, `notif_db`)
   - [ ] Phase 4 — `tracking-eta-service` (`:4004`, `tracking_db`)
   - [ ] Phase 5 — `mobile-bff` (`:4010`) & `web-bff` (`:4011`) over internal HTTP/JSON

Documentation sync only—do not modify code or Docker configs.