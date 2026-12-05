# Eye Security technical test

## Setup

Before running the application, update config.json to set the upstreams' authorization key.

## Data flow

The data is sent using the CLI tool to the REST service.

The service receives the CSV data and stores it in a database. This is not required in the task's instructions, but allows for 2 points:

- We can achieve idempotency when processing the data (if a file with the same IDs is imported multiple times, the data won't be duplicated),
- Because the services can be slow to answer (low stability on the enrichment service and low rate limiting on the analytics service), this allows
  the CLI tool to "fire and forget" instead of having to wait with a long running HTTP connection until everything is process.
- The service returns an import ID that the CLI tool could use to inspect the import's state (out of the task's scope).

The service has 2 background tasks running:

- One for the enrichment of the data, which regularly fetches activity rows ready to be enriched, queries for each of
  them the enrichment service, stores the result and marks the rows as "enriched",
- One to send the data to the analytics service, which regularly fetches activity rows ready to be sent (enriched rows),
  and sends them to the analytics service.

## Files architecture

The project is organised as a CSM architecture (Controller, Service, Model).

The directories are organised as follow:

- `cmd/cli`: Contains the CLI code.
- `cmd/service`: Contains the API's main.go file.
- `internal/`: Contains business agnostic logic, to manage the whole application (error management, HTTP clients, overall REST scaffolding...).
- `src/`: Contains the business logic:
* `src/handlers/`: Contains the web handlers along with the HTTP routes definitions.
* `src/background/`: Contains the background tasks definitions.
* `src/entities/`: Contains datastructures and logic tied to them. This package is light in logic code. It is also almost a dead end package in terms of dependencies.
* `src/services/`: Contains the services. They are responsible for the core business logic, and the connection between controllers, models and upstreams.
* `src/models/`: Contains the models. They are responsible for the database interactions.
* `src/upstreams/`: Contains the HTTP upstreams logic. They are responsible for calling the external services.
- `test/`: Contains the end-to-end tests and the mocks.
- `assets/migrations/`: Contains migration files.
- `bin/`: Contains the compiled executables.

The following root files are of interest:

- `config.json`: Config file used to run the service.
- `dependencies.go`: File pre-copied on docker in order to cache the dependencies' fetching when compiling the project, improving the reload time, and therefore the developer's experience.
- `tmuxp.yml`: Tmuxp configuration file to spin a fully working development environment easily (https://github.com/tmux-python/tmuxp).
- `Dockerfile`, `docker-compose.yml`, `test/docker-compose.yml`: Needed docker files.
- `Makefile`: Includes various needed commands for the project.

## Background Tasks

Background tasks are processes that are executed infinitely on a regular (configurable) basis.

They can be used to process data automatically.

## Data pipeline

Activity rows move through the following statuses:

`created` -> `enriching` -> `enriched` -> `done`

- The enrichment task claims `created` rows, calls the Enrichment Service and stores the result
  (`enriched`).
- The analytics task reads `enriched` rows, sends them to the Analytics Service and marks them
  `done`.

A failed step stores the row as `error`, with `error_source` (`enrichment` or `analytics`) and
`error` containing the upstream message. The Analytics Service allows one request per 10 seconds
with at most 20 items per request; both the client-side limiter and the batch size mirror that
limit. Analytics delivery is at-least-once: a crash after sending but before marking rows `done`
resends the batch, so ingestion must be idempotent on the event `id`.

## Tests

Both end-to-end and model tests use an actual stateful database. This serves 2 purposes:

- This allows to actually test the SQL queries (this is mostly for the models),
- This also allows, as the database grows, to monitor the SQL queries' performances.

At any time, the test database can be deleted and recreated.

The tests run in parallel. This prevents pre-tests (or post test) truncates of the database, as other tests might be
accessing it at the same time.

## Logging and metrics

There are a fair amount of logs in the project, but they can probably be improved, especially in order to plug some
proper metrics on them.

## Auth

No Auth is implemented, as per the instructions, but some notes for later are added in the Future improvements section.

## Config

The configuration is a local one, in a hard coded file. Which is ok for local development, but of course not acceptable
for production ready code.

## Personal decisions

The API endpoint works as a "all valid or fail". If at least one row is invalid, an error is returned and no row is inserted.
However, if a row is valid but has already been inserted, it is ignored and the rest goes through.
Any duplicated rows are however reported back to the user.

The system of background workers works well on a small project, and prevents from having a complicated queues architecture.
On a larger scale project this should probably be extracted, but being naturally well isolated, that extraction would be
easy to do.

## Future improvements

This section lists improvements that are deliberately out of scope for the current implementation, with the reasoning behind them.

### CLI features

To stay within a reasonable time frame of implementation, I did not implement the filtering in the CLI tool.

Also, based on the above choices, it would make sense to have a monitoring option in the CLI tool: Given an import
ID (returned by the main CLI feature), to see the state of the current import (which rows are erroring, which ones
are enriched, which ones are done...)

### Enrichment workflow

- **Retry failed enrichments with bounded attempts.** Transient enrichment failures are
  reverted to `created` so they can be picked up again, but there is no attempt counter,
  backoff state, or dead-letter/quarantine transition. A retry policy (maximum attempts,
  per-row backoff, and a terminal error state after exhaustion) should be added before
  treating the pipeline as production-ready.
- **Recover stale `enriching` rows.** If a worker crashes after claiming a batch, the
  affected rows stay in the `enriching` state forever. A lease/timeout based recovery
  (for example resetting rows whose `updated_at` is older than a threshold) or an
  explicit reaper task is needed.
- **Persist and classify enrichment failures consistently.** Permanent upstream rejections
  (4xx except 408/429) are now marked as row errors, while transient failures are
  retried. This policy should be configurable and observable, and retries should clear or
  supersede old `error`/`error_source` values when an attempt starts.
- **Add a concurrency/integration test.** The claim query uses `FOR UPDATE SKIP LOCKED`
  to support multiple workers. A test running two claimers in parallel would prove that
  a row is never handed to both of them.

### Data encoding

- **Escape the field separator.** Activity rows are encoded using `:::` without any
  escaping. If a CSV field can contain that sequence, parsing becomes ambiguous. A
  structured format such as JSON, or a documented escaping scheme, would be safer.
- **Version the stored row format.** Once rows are persisted, changing the encoding is
  a data migration. Adding a format version would make future changes safer.

### Performance and database

- **Add an index for claiming work.** The claim query filters by `status` and orders by
  `created_at`; an index on `(status, created_at, row_identifier)` would keep claiming
  efficient as the activity table grows.
- **Limit and tune batch sizes.** The batch size is validated at startup, but there is
  no upper bound. A configurable maximum helps avoid very large transactions and long
  lock windows.
- **Stream/bound large imports.** The API now enforces a max request body size and max row
  count, but it still reads the full CSV into memory. For larger trusted imports, streaming
  parsing and bounded batched inserts would reduce memory pressure.
- **Monitor queue depth and throughput.** Metrics for rows by status, claim latency,
  enrichment failures, and stale `enriching` rows would make operational issues visible.

### Analytics delivery

- **Delivery is at-least-once.** Analytics reads rows in `enriched` state and marks them
  `done` after a successful send. A crash between the send and the update resends the
  batch on the next run, so ingestion must be idempotent on the `id` field.
- **Mark delivery state separately from enrichment state.** The status enum is shared by
  both pipelines (`enriched` means "ready for analytics", `done` means delivered). A
  dedicated delivery state or attempt counter would make it possible to claim a batch
  before sending and to retry only the rows that failed.
- **Handle partial ingestion safely.** The client now detects `itemsIngested` mismatches,
  but a mismatch currently causes the batch to be retried as a whole. A safer design would
  make partial-success handling explicit (per-item ack/idempotency, or a dedicated retry
  strategy) to avoid duplicate or endless retry loops.
- **Recover a stuck analytics batch.** A malformed `original_row` or `enriched_row` makes
  the fetch fail, which blocks the whole analytics task until the data is repaired. The
  fetch should record the offending row as `error` and continue with the rest.

### Security and access control

- **Add real API authentication and authorization (IAM-style).** The ingest endpoint is
  intentionally unauthenticated for this exercise and is only wrapped by a placeholder
  middleware. Production should authenticate callers (e.g. OIDC/JWT, mTLS service identity,
  or scoped API keys for CLI ingestion), then authorize actions explicitly (for example
  `activity:import` / `import:read`) with tenant-aware RBAC/ABAC.
- **Model tenant ownership and row-level isolation.** `ActivityRow.Identifier()` currently
  uses the CSV row ID only. If IDs are unique only per customer/source, identifiers and
  queries must be scoped (tenant/source + row ID, or a hash of stable fields) to prevent
  cross-tenant collisions and to enforce row-level ownership.
- **Externalize secrets and protect credentials.** `config.json` currently contains upstream
  authorization tokens and a DB DSN/password for local convenience. Secrets should come from
  environment/secret-manager injection, never be committed, and be rotated; logs must never
  emit auth headers or secret values.
- **Add abuse protection on the ingest endpoint.** The endpoint should have authenticated
  rate limiting, request IDs/idempotency tokens for imports, anomaly detection/alerts for
  repeated bad requests, and edge protections (WAF/reverse-proxy limits, IP allowlists for
  internal deployments).
- **Protect sensitive data in logs and storage.** CSV fields such as IPs and asset names may
  be sensitive. Add log redaction/classification, avoid logging full payloads, define
  retention, and use TLS for all external traffic and database connections.
- **Audit and observability for security events.** Record who imported what, when, from
  where, and the outcome; expose metrics/traces/alerts for auth failures, rejected uploads,
  queue backlog, stuck rows, and upstream error spikes.

### Platform hardening

- **Supply-chain and runtime hardening.** Add dependency scanning (`govulncheck`/SCA), SBOM
  generation, minimal non-root container images, read-only filesystem/capability drops,
  health/readiness endpoints, and CI checks as release gates.
- **Improve operational error handling.** Keep client-facing errors controlled/sanitized,
  add request correlation IDs, and make background failure policies (retry, dead-letter,
  manual requeue) explicit for operators.

## CLI

`cmd/cli` is a small, non-interactive Go CLI that uploads a CSV activity file to
the existing `POST /api/activity` endpoint.

Build it with:

```sh
make build-cli
```

Usage:

```sh
./bin/eyesecurity-cli <csv-file> <service-domain>
```

`service-domain` can be a bare host (with optional port) or a full base URL. The
scheme defaults to `https`, except for `localhost`/loopback where it defaults to
`http`.

Examples:

```sh
go run ./cmd/cli/... ./example.csv localhost:4444
go run ./cmd/cli/... ./example.csv https://api.example.com
```

On success the CLI prints the returned import ID and exits with status `0`. On
failure it prints the API error and any row errors to stderr and exits with
status `1` (or `2` for invalid command-line usage).

The CLI deliberately performs only transport-level pre-flight checks (the file
must exist, be a regular file and be non-empty). CSV structure and row
validation remain the server's responsibility so that the client does not
duplicate, or drift from, the server's business rules and configured separator.

## Tests

Tests need mockgen to generate the mocks:

```
go install go.uber.org/mock/mockgen@latest
```

They also need a running database (for e2e and models tests). The simplest is to run the environment in tmuxp
(https://github.com/tmux-python/tmuxp), then start the environment with:

```
tmuxp load tmuxp.yml
```

This takes care of spinning the dev and tests DB and server in Docker, create the databases and run the migrations.

Then, unit tests can be run with:

```
make test
```

E2E tests with:

```
make test-e2e
```

And all tests with:

```
make test-all
```

### E2E tests

There are 2 suites of E2E tests:

- One for the API endpoint (./test/e2e/api/activity_test.go),
- One for the whole logic flow (API + background tasks of enrichment and sending to analytics, ./test/e2e/api/data_flow_test.go).

### Model tests

The tests in ./src/models/ use an actual database, this allows, for example, to actually test the executed SQL queries.
