_default:
    @just --list --unsorted

# Stamp out a new service from this template
new module name="":
    @bash scripts/new.sh {{module}} {{name}}

# Install dev tooling (air)
install:
    go install github.com/air-verse/air@latest

# Start local infra (postgres + redis)
up:
    docker compose up -d

# Stop local infra
down:
    docker compose down

# Stop local infra and delete its volumes
reset:
    docker compose down -v

# Run the API once
run:
    go run ./cmd/api

# Run the API with hot reload
dev:
    air -c .air.app.toml

# Build the binary to ./build/app
build:
    go build -trimpath -o ./build/app ./cmd/api

# Run tests
test:
    go test ./...

# Run tests with coverage
coverage:
    mkdir -p coverage
    go test -coverprofile=coverage/coverage.out ./...
    go tool cover -html=coverage/coverage.out

# Vet and format
lint:
    go vet ./...

fmt:
    go fmt ./...

# Tidy dependencies
tidy:
    go mod tidy
