# todo — example gothend service

One in-memory Todo application served over REST, gRPC and GraphQL at once,
through gothend's shared request pipeline. It is a separate Go module that
builds against the framework in this repository (`replace ../..`) — the same
shape `gothend new` generates.

No store is included, so it needs no infrastructure:

```sh
cp .env.example .env
just run                                    # REST on :3000
GRPC_ENABLE=true GRAPHQL_ENABLE=true WS_ENABLE=true just run   # all four transports
```

| Path | What it shows |
| --- | --- |
| `cmd/todo/main.go` | `gothend.New(cfg, api.Modules(cfg)...)` |
| `api/api.go` | transports toggled by config with `gothend.If` |
| `api/v1/example/` | reference REST resource: params, validation, repository port |
| `api/v1/todo/`, `api/grpc/todo/`, `api/graphql/`, `api/ws/` | one service, four transports |
| `api/grpc/greeter/` | minimal gRPC service |
| `app/service/`, `app/dto/` | transport-independent application code |
| `api/todo_test.go`, `api/ws_test.go` | proves all transports share state, errors, request IDs and events |

## Live todos over WebSocket

With `WS_ENABLE=true`, connect to `ws://localhost:3000/api/ws`:

```
→ {"id":"1","type":"todos.subscribe"}                      join the feed; replies with the current list
→ {"id":"2","type":"todo.create","data":{"text":"milk"}}
← {"type":"todo.created","data":{"id":"…","text":"milk","done":false}}
```

`todo.created` is pushed for todos created on **any** transport — `TodoService`
emits the event and `api/ws/module.go` broadcasts it — so a REST `POST
/api/v1/todos` shows up on every subscribed socket.

## Run the Greeter example

Run the service with gRPC enabled:

```sh
GRPC_ENABLE=true GRPC_REFLECTION_ENABLE=true just run
```

In another terminal, run the Go client (no grpcurl installation required):

```sh
just grpc-example "Ada"
# Hello, Ada!
# Or:
go run ./cmd/greeter-client -addr localhost:50051 -name Ada
```

With grpcurl and reflection enabled:

```sh
grpcurl -plaintext -d '{"name":"Ada"}' localhost:50051 greeter.v1.Greeter/SayHello
# { "message": "Hello, Ada!" }
grpcurl -plaintext -d '{"name":""}' localhost:50051 greeter.v1.Greeter/SayHello
# InvalidArgument: name must contain 1 to 100 characters
```

Without reflection, pass `-import-path . -proto proto/greeter/v1/greeter.proto`
to grpcurl. The Go client works without reflection and uses a five-second deadline.

The contract is `proto/greeter/v1/greeter.proto`; its generated Go files are
checked in. The implementation is `api/grpc/greeter/handler.go`, registered by
`api/grpc/module.go`. Copy this feature to add your own RPC service. Unary and
stream RPCs log method, status and latency and recover handler panics as
`Internal` without exposing panic details to clients.

To regenerate bindings, install `protoc`, then:

```sh
just proto-tools
export PATH="$(go env GOPATH)/bin:$PATH"
just proto
```

The Go generator versions are pinned in `Justfile`; the checked-in files were
regenerated with protoc 7.36 / protoc-gen-go 1.36.11 / protoc-gen-go-grpc 1.6.2. This follows the
[official gRPC Go generation workflow](https://grpc.io/docs/languages/go/basics/).
`gothend rename` also rewrites protobuf `go_package` paths so generation continues to
work after renaming the template.

### Verification

`go test ./...` here covers the shared-transport behaviour end to end with real
Fx modules: one todo visible over all three APIs, identical error
classification, and request IDs adopted across HTTP and gRPC. None of it needs
storage.

## Sharing DTOs and services across transports

The todo example uses the same application types and validation across all three
APIs:

| Layer | File | Responsibility |
| --- | --- | --- |
| Application DTOs | `app/dto/todo.go` | Shared `Todo` output and `NewTodo` input |
| Application service | `app/service/todo.go` | Validation and concurrency-safe in-memory storage |
| REST | `api/v1/todo/handler.go` | Bind JSON to DTOs and return the JSON response envelope |
| GraphQL | `api/graphql/graph/schema.resolvers.go` | Pass bound DTOs directly to/from the service |
| gRPC | `api/grpc/todo/handler.go` | Convert protobuf messages to/from application DTOs |
| Protobuf contract | `proto/todo/v1/todo.proto` | Define RPCs and wire messages |

Fx registers `TodoService` once in `app/service/module.go`. A todo created through
one API is visible through the others in the same server process. The existing
REST `/examples` and gRPC Greeter examples remain available.

The DTO uses ordinary JSON tags:

```go
type Todo struct {
    ID   string `json:"id"`
    Text string `json:"text"`
    Done bool   `json:"done"`
}
```

`gqlgen.yml` binds GraphQL schema types to these existing Go types and reads the
same tags:

```yaml
struct_tag: json
models:
  Todo:
    model:
      - github.com/pivotkernel/gothend/examples/todo/app/dto.Todo
  NewTodo:
    model:
      - github.com/pivotkernel/gothend/examples/todo/app/dto.NewTodo
```

The GraphQL schema still defines the
public fields and their nullability; JSON tags do not generate a schema. For
separate GraphQL field names, use `struct_tag: gqlgen` and space-separated tags
such as ``Name string `json:"name" gqlgen:"displayName"` ``, with a matching schema
field. Keep database entities separate when their fields differ from public DTOs.

Protobuf types are generated from `.proto` files with `just proto`. Do not add
`grpc` tags or edit generated `.pb.go` files. The gRPC handler explicitly converts
application DTOs:

```go
func toProto(item *dto.Todo) *pb.Todo {
    return &pb.Todo{Id: item.ID, Text: item.Text, Done: item.Done}
}
```

To try shared state, start all three transports:

```sh
GRAPHQL_ENABLE=true GRPC_ENABLE=true just run
```

Create via REST and list via GraphQL:

```sh
curl http://localhost:3000/api/v1/todos \
  -H 'Content-Type: application/json' \
  -d '{"text":"Shared across APIs"}'

curl http://localhost:3000/api/graphql \
  -H 'Content-Type: application/json' \
  -d '{"query":"{ todos { id text done } }"}'
```

With `grpcurl` installed, use the local protobuf contract (reflection is not
required) to list the same todos or create another:

```sh
grpcurl -plaintext -import-path . -proto proto/todo/v1/todo.proto \
  localhost:50051 todo.v1.TodoService/ListTodos

grpcurl -plaintext -import-path . -proto proto/todo/v1/todo.proto \
  -d '{"text":"Created over gRPC"}' \
  localhost:50051 todo.v1.TodoService/CreateTodo
```

The service trims text and validates 1–256 Unicode characters for every API.
REST maps invalid text to HTTP 400, GraphQL returns an `errors` entry, and gRPC
returns `InvalidArgument`. Both input and output DTOs are shared; error formatting
stays in each transport.
