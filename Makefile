.DEFAULT_GOAL := vet-pkg

PKG_MODULES := $(notdir $(patsubst %/go.mod,%,$(wildcard pkg/*/go.mod)))
TIDY_TARGETS := $(addprefix tidy-,$(PKG_MODULES))
VET_TARGETS := $(addprefix vet-,$(PKG_MODULES))
TEST_TARGETS := $(addprefix test-,$(PKG_MODULES))
LINT_MODULE_DIRS := $(patsubst %/go.mod,%,$(wildcard pkg/*/go.mod services/*/go.mod))

.PHONY: infra-up infra-down infra-logs tidy-pkg vet-pkg test-pkg lint verify-db
.PHONY: $(TIDY_TARGETS) $(VET_TARGETS) $(TEST_TARGETS)

infra-up:
	docker compose up -d --wait

infra-down:
	docker compose down

infra-logs:
	docker compose logs -f

tidy-pkg: $(TIDY_TARGETS)

$(TIDY_TARGETS): tidy-%:
	go -C pkg/$* mod tidy

vet-pkg: $(VET_TARGETS)

$(VET_TARGETS): vet-%:
	go -C pkg/$* vet ./...

test-pkg: $(TEST_TARGETS)

$(TEST_TARGETS): test-%:
	go -C pkg/$* test -race ./...

lint:
	golangci-lint run $(addprefix ./,$(addsuffix /...,$(LINT_MODULE_DIRS)))

verify-db:
	docker compose exec -T pg-core psql -X -v ON_ERROR_STOP=1 -U auth_user -d auth_db -c "SELECT current_database(), current_user;" -c "DO 'BEGIN IF has_database_privilege(''auth_user'', ''booking_db'', ''CONNECT'') THEN RAISE EXCEPTION ''auth_user can connect to booking_db''; END IF; END';"
	docker compose exec -T pg-core psql -X -v ON_ERROR_STOP=1 -U fleet_user -d fleet_db -c "SELECT current_database(), current_user;"
	docker compose exec -T pg-core psql -X -v ON_ERROR_STOP=1 -U booking_user -d booking_db -c "SELECT current_database(), current_user;"
	docker compose exec -T pg-core psql -X -v ON_ERROR_STOP=1 -U notif_user -d notif_db -c "SELECT current_database(), current_user;"
	docker compose exec -T pg-geo psql -X -v ON_ERROR_STOP=1 -U tracking_user -d tracking_db -c "SELECT PostGIS_Version(), uuidv7();"
