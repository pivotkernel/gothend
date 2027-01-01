_default:
    @just --list --unsorted

# ─── Framework ────────────────────────────────────────────────────────────────

# Test the framework, the CLI, and the example service that consumes them
test:
    go test ./...
    cd examples/todo && go test ./...

# Vet everything
lint:
    go vet ./...
    cd examples/todo && go vet ./...

fmt:
    gofmt -w .

tidy:
    go mod tidy
    cd examples/todo && go mod tidy

# Run what CI runs: gofmt, tidy, vet, generated-code drift, and every test with
# Postgres and Redis required rather than skipped (starts them first)
ci: up
    test -z "$(gofmt -l .)" || (gofmt -l . && exit 1)
    go mod tidy -diff
    cd examples/todo && go mod tidy -diff
    go vet ./...
    cd examples/todo && go vet ./...
    cd examples/todo && go generate ./api/graphql && git diff --exit-code -- api/graphql
    POSTGRESQL_DB_PORT=55432 REDIS_PORT=56379 GOTHEND_REQUIRE_INFRA=1 go test -race -count=1 ./...
    cd examples/todo && go test -race -count=1 ./...

# Start Postgres + Redis (the repository tests use Postgres; they skip without it)
up:
    docker compose up -d --wait

down:
    docker compose down

# ─── CLI ──────────────────────────────────────────────────────────────────────

# Run the gothend CLI from source, e.g. `just cli new billing --module github.com/acme/billing`
cli *args:
    go run ./cmd/gothend {{args}}

# Install the gothend CLI on PATH
install-cli:
    go install ./cmd/gothend

# Generate a service wired to this checkout: `just new ../billing github.com/acme/billing --grpc`
new dir module *flags:
    go run ./cmd/gothend new {{quote(dir)}} --module {{quote(module)}} --replace {{quote(justfile_directory())}} {{flags}}

# ─── Example service ──────────────────────────────────────────────────────────

# Run the todo example with hot reload
example:
    cd examples/todo && air -c .air.toml
