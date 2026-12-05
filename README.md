# Eye Security technical test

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
