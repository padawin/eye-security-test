# ==================================================================================== #
# HELPERS
# ==================================================================================== #

## help: print this help message
.PHONY: help
help:
	@echo 'Usage:'
	@sed -n 's/^##//p' ${MAKEFILE_LIST} | column -t -s ':' |  sed -e 's/^/ /'


# ==================================================================================== #
# QUALITY CONTROL
# ==================================================================================== #

## audit: run quality control checks
.PHONY: audit
audit: test-all
	go mod tidy -diff
	go mod verify
	test -z "$(shell gofmt -l .)"
	go vet ./...
	go run honnef.co/go/tools/cmd/staticcheck@latest -checks=all,-ST1000,-U1000 ./...
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

## test: run unit tests
.PHONY: test
test:
	go test ./internal/... ./src/...

## test: run e2e tests
.PHONY: test-e2e
test-e2e:
	go test ./test/...

## test: run e2e tests, consider the output as the source of thruth, and update the mockups
.PHONY: test-update-mockups
test-update-mockups:
	UPDATE_MOCKUPS=1 go test ./test/... || true
	git status --porcelain | grep assets/mockups/ | awk '{print $$2}' | xargs -I[] nvim --headless -c 'norm 0=G' -c wq []

## test: run all tests
.PHONY: test-all
test-all:
	go test ./...

## test-cover: run all tests and display coverage
.PHONY: test-cover
test-cover:
	go test -buildvcs -coverprofile=/tmp/coverage.out -coverpkg=./src/... ./test/...
	go tool cover -html=/tmp/coverage.out

# ==================================================================================== #
# DEVELOPMENT
# ==================================================================================== #

## tidy: tidy modfiles and format .go files
.PHONY: tidy
tidy:
	go mod tidy -v
	go fmt ./...

## build: build the cmd/service application
.PHONY: build
build:
	@mkdir -p ./bin
	@go build -o=./bin/eyesecurity ./cmd/service/...

## run: run the cmd/service application
.PHONY: run
run:
	@go run ./cmd/service/...

## build-cli: build the cmd/cli application
.PHONY: build-cli
build-cli:
	@mkdir -p ./bin
	@go build -o=./bin/eyesecurity-cli ./cmd/cli/...

# ==================================================================================== #
# SQL MIGRATIONS
# ==================================================================================== #

## migrations/new name=$1: create a new database migration
.PHONY: migrations/new
migrations/new:
	go run -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest create -seq -ext=.sql -dir=./assets/migrations ${name}

## migrations/up: apply all up database migrations
.PHONY: migrations/up
migrations/up:
	go run -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest -path=./assets/migrations -database="postgres://${DB_DSN}" up

## migrations/down: apply all down database migrations
.PHONY: migrations/down
migrations/down:
	go run -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest -path=./assets/migrations -database="postgres://${DB_DSN}" down

## migrations/goto version=$1: migrate to a specific version number
.PHONY: migrations/goto
migrations/goto:
	go run -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest -path=./assets/migrations -database="postgres://${DB_DSN}" goto ${version}

## migrations/force version=$1: force database migration
.PHONY: migrations/force
migrations/force:
	go run -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest -path=./assets/migrations -database="postgres://${DB_DSN}" force ${version}

## migrations/version: print the current in-use migration version
.PHONY: migrations/version
migrations/version:
	go run -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest -path=./assets/migrations -database="postgres://${DB_DSN}" version

# OTHERS

.PHONY: mocks
mocks:
	./scripts/gen-mocks.sh

db:
	docker exec -it eyesecurity_db psql -U postgres eyesecurity

db_test:
	docker exec -it eyesecurity_db_test psql -U postgres eyesecurity_test

deadcode:
	deadcode ./cmd/service/... ./cmd/standalone/...
