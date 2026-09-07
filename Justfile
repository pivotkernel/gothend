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

# Install the pinned protobuf Go generators (requires protoc separately)
proto-tools:
    go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.5
    go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.1

# Regenerate checked-in protobuf bindings
proto:
    protoc --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative proto/greeter/v1/greeter.proto proto/todo/v1/todo.proto

# Call the gRPC example (start the API with GRPC_ENABLE=true first)
grpc-example name="World":
    go run ./cmd/grpc -name {{quote(name)}}

# Regenerate the gqlgen schema bindings and resolver stubs
graphql:
    go generate ./api/graphql
