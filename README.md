# gothend

A Go backend template for HTTP, gRPC, and GraphQL services — Echo v5 routing, Uber fx wiring, Zap
logging, PostgreSQL + Redis, and a JSON envelope with typed error codes.

Clone it, run `just new`, and you have a running service.

|                      |                                             |
| -------------------- | ------------------------------------------- |
| Language             | Go 1.27                                     |
| HTTP framework       | [Echo v5](https://github.com/labstack/echo) |
| Dependency injection | [Uber fx](https://github.com/uber-go/fx)    |
| Structured logging   | [Uber Zap](https://github.com/uber-go/zap)  |
| Storage              | PostgreSQL (pgx + GORM) · Redis             |

---

## Start a new service

```sh
git clone https://github.com/pivotkernel/gothend.git billing-svc
cd billing-svc
rm -rf .git && git init

just new github.com/acme/billing-svc billing
```

`just new <module-path> [service-name]` rewrites the module path and every
import, then retargets the service name across config defaults, the container
image, and local infra. The service name defaults to the last path segment, so
pass it explicitly when you want something shorter than the repo name.

Then:

```sh
just up      # postgres + redis
just dev     # hot reload on :3000
```

```sh
curl localhost:3000/api/admin/health
curl localhost:3000/api/v1/examples
```

Every replacement is anchored to a known key rather than done by blind
find-and-replace, so `just new` stays safe to re-run if you rename again.

---

## Requirements

- Go 1.27+ — `GOTOOLCHAIN=auto` (the default) fetches it automatically if your
  local toolchain is older; nothing to install by hand
- [just](https://github.com/casey/just) — task runner
- Docker — local PostgreSQL and Redis
- [air](https://github.com/air-verse/air) — hot reload, via `just install`

## Commands

```sh
just              # list every recipe
just new <mod>    # stamp out a new service from this template
just install      # install air
just up / down    # start / stop postgres + redis
just reset        # stop and delete infra volumes
just run          # run once
just dev          # run with hot reload
just build        # binary → ./build/app
just test         # go test ./...
just coverage     # coverage report in the browser
just lint / fmt   # go vet / go fmt
just tidy         # go mod tidy
just graphql      # regenerate gqlgen bindings
```

Container image builds live in the `Makefile` (`make build`, `make push`),
driven by the CI variables in `include.mk`.

---

## Environment variables

Copy `.env.example` to `.env` and edit. `.env` is gitignored; `.env.example` is
the committed contract. `APP_ENV=x` additionally loads `.env.x` if present.

### App

| Variable   | Default       | Description                                         |
| ---------- | ------------- | --------------------------------------------------- |
| `APP_ENV`  | `development` | `development` · `testing` · `master` · `production` |
| `APP_HOST` | `localhost`   | HTTP bind host                                      |
| `APP_PORT` | `3000`        | HTTP bind port                                      |
| `APP_NAME` | `gothend`     | Service name — set by `just new`                    |

### API

| Variable                 | Default  | Description                                                     |
| ------------------------ | -------- | --------------------------------------------------------------- |
| `API_BASE_PATH`          | `/api`   | Global URL prefix                                               |
| `API_ADMIN_ENABLE`       | `true`   | Mount the admin module                                          |
| `API_ADMIN_BASE_PATH`    | `/admin` | Admin prefix (relative to `/api`)                               |
| `API_V1_ENABLE`          | `true`   | Mount the v1 module                                             |
| `API_V1_BASE_PATH`       | `/v1`    | v1 prefix (relative to `/api`)                                  |
| `API_ADMIN_PPROF_ENABLE` | `false`  | Mount pprof under the admin prefix and label request goroutines |

### Logger

| Variable             | Default               | Description                                  |
| -------------------- | --------------------- | -------------------------------------------- |
| `LOGGER_LEVEL`       | `0`                   | Debug=`-1` · Info=`0` · Warn=`1` · Error=`2` |
| `LOGGER_PRETTIER`    | `true`                | Pretty-print logs outside production         |
| `LOGGER_TIME_FORMAT` | `2006-01-02 15:04:05` | Timestamp format                             |

### PostgreSQL / Redis

| Variable                 | Default     | Description                         |
| ------------------------ | ----------- | ----------------------------------- |
| `POSTGRESQL_DB_HOST`     | `localhost` | Host                                |
| `POSTGRESQL_DB_PORT`     | `55432`     | Port — matches `docker-compose.yml` |
| `POSTGRESQL_DB_NAME`     | `gothend`   | Database                            |
| `POSTGRESQL_DB_USER`     | `gothend`   | User                                |
| `POSTGRESQL_DB_PASSWORD` | `gothend`   | Password                            |
| `POSTGRESQL_DB_SSL_MODE` | `disable`   | SSL mode                            |
| `REDIS_HOST`             | `localhost` | Host                                |
| `REDIS_PORT`             | `56379`     | Port — matches `docker-compose.yml` |

Compose binds both high on purpose, so the template does not collide with other
projects already using 5432/6379.

### Alerting

| Variable                 | Default   | Description                                                                   |
| ------------------------ | --------- | ----------------------------------------------------------------------------- |
| `MATTERMOST_WEBHOOK_URL` | _(empty)_ | Incoming webhook — enables Error+ alerts when set (production / testing only) |
| `MATTERMOST_CHANNEL`     | _(empty)_ | Optional channel override                                                     |

---

## Project layout

```
.
├── cmd/api/main.go                   # binary entry point — calls api.Run()
│
├── api/                              # feature modules
│   ├── main.go                       # Run() — loads config, mounts enabled modules
│   ├── admin/                        # admin module  →  /api/admin/…
│   │   ├── module.go                 # fx.Module("admin-module")
│   │   ├── router.go                 # mounts Registrars onto /api/admin
│   │   ├── health/handler.go         # GET /api/admin/health — DB-aware probe
│   │   └── debug/handler.go          # pprof + goroutineleak (opt-in)
│   └── v1/                           # v1 module  →  /api/v1/…
│       ├── module.go                 # fx.Module("v1-module") — providers live here
│       ├── router.go                 # mounts Registrars onto /api/v1
│       └── example/                  # reference resource — copy this
│           ├── handler.go            # Handler — implements router.AppHandler
│           ├── model.go              # DTOs + validate tags
│           └── repository.go         # Repository port + in-memory adapter
│
├── app/                              # application core
│   ├── app.go                        # app.New() — assembles the fx container
│   ├── module.go                     # shared providers (middleware)
│   ├── context/request.go            # RequestContext · Middleware · ErrorHandler
│   ├── errors/                       # sentinel errors + Error type
│   ├── middleware/                   # global + per-route middleware
│   ├── repository/                   # BaseRepository[T] — typed GORM repository
│   └── router/                       # Handler · Route builder · Reflect · fx tags
│
├── internal/                         # infrastructure and configuration
│   ├── config/                       # Config struct + env loading
│   ├── logger/                       # zap setup · Mattermost core
│   ├── request/                      # body/query/param parsing + validation
│   ├── response/                     # JSON envelope + error normalisation
│   └── server/                       # fx modules · Echo instance · lifecycle
│
├── platform/                         # external system adapters
│   ├── database/                     # Database interface · PostgreSQL · Redis
│   └── manager/                      # DBManager — registry + lifecycle
│
├── pkg/datetime/                     # time injection into context
│
├── build/                            # Dockerfile · entrypoint · secret scripts
└── scripts/new.sh                    # the `just new` implementation
```

---

## Adding a resource

Copy `api/v1/example/` and change three things.

**1. Declare the handler.** Any exported method taking no arguments and
returning `*router.Route` is auto-discovered — there is no route table to
update.

```go
var _ router.AppHandler = (*Handler)(nil)

type Handler struct{ repo Repository }

func NewHandler(repo Repository) *Handler { return &Handler{repo: repo} }

func (h *Handler) Register() *router.Handler {
    return router.New(router.Group("/invoices"))   // → /api/v1/invoices/…
}

func (h *Handler) Get() *router.Route {
    return router.GET("/:id").Do(func() []router.H {
        params := &GetParams{}

        return []router.H{
            request.Validate(request.ParamsParser(params)),
            func(c *echo.Context) error {
                item, err := h.repo.Get(c.Request().Context(), params.ID)
                if err != nil {
                    return err
                }
                return response.Parse(c, response.Data(item))
            },
        }
    })
}
```

> The closure passed to `Do()` runs **on every request**, so DTOs declared
> inside it are per-request state. Never hoist them onto the struct — that would
> share them across concurrent requests.

**2. Register it** in `api/v1/module.go`:

```go
var Module = fx.Module("v1-module",
    fx.Provide(fx.Annotate(invoice.NewGormRepository, fx.As(new(invoice.Repository)))),
    router.ProvideV1Handler(invoice.NewHandler),
    ...
)
```

**3. Nothing else.** `Reflect()` finds the routes at startup.

---

## What this template uses from Go 1.27

### Typed repositories — `app/repository`

`BaseRepository[T]` implements `IBaseRepository[T]`, with one Fx provider per
entity. The database handle is resolved at query time so constructors can safely
run before storage connects:

```go
fx.Provide(app.NewRepository[Order])

func NewOrderService(orders repository.IBaseRepository[Order]) *OrderService
```

Queries take a context and optional `pkg/gorm/query` options:

```go
order, err := orders.GetById(ctx, 42)
items, err := orders.GetMany(ctx)
created, err := orders.Create(ctx, &Order{})
```

Use `WithTx(tx)` to bind a repository to a transaction, or
`UseTxIfExist(ctx)` to use the transaction stored by `app/repository/dbtx`.
`NewBaseRepository(db)` remains available for direct handle injection in tests.

### `uuid` — now standard library

Replaced a hand-rolled v4 generator in `app/context/request.go` and the ad-hoc
hex IDs in the example repository. Both use `uuid.NewV7()`: the leading 48 bits
are a timestamp, so IDs sort chronologically and inserts land at the right edge
of a B-tree index instead of scattering across it.

### `encoding/json/v2` — stricter request decoding

`internal/server/http/echo/json.go` implements Echo's `JSONSerializer` on top of
v2. Go 1.27 already reimplements v1 on top of v2, so the speedup comes for free;
the reason to opt in explicitly is the stricter defaults. v1 silently accepts
two things an API should not:

| Body                      | `encoding/json`      | this template     |
| ------------------------- | -------------------- | ----------------- |
| `{"name":"a","name":"b"}` | accepts, keeps `"b"` | `400 bad_request` |
| invalid UTF-8 in a string | replaces with U+FFFD | `400 bad_request` |

Duplicate members are the one that bites: a proxy or validator reading the first
value sees a different document than the service does.

Note this tightens the contract — clients relying on the lax behaviour now get a 400. v2 also renames the `inline` struct tag to `embed` and drops `format` and
`unknown`; the template used none of them.

### `strings.CutLast`

`config.ParseAddr` splits `host:port` on the last colon so IPv6 literals keep
their inner colons. Three lines became one.

### `runtime/pprof` goroutine-leak profile

Promoted from experiment to generally available. Where the goroutine profile
dumps every live goroutine, `goroutineleak` reports only those blocked on a
primitive that can never be signalled — the leak that otherwise shows up as slow
memory growth.

```sh
API_ADMIN_PPROF_ENABLE=true just dev
go tool pprof http://localhost:3000/api/admin/debug/pprof/goroutineleak
```

The same flag turns on `middleware.UseProfilerLabels`, which tags each request
goroutine with its route template, method, and request ID. Go 1.27 carries pprof
labels into traceback headers for modules declaring `go 1.27+`, so a leaked
goroutine names the route that spawned it. Labels use the route template
(`/api/v1/examples/:id`), not the URI, to keep cardinality bounded.

Off by default — pprof exposes stack traces, the command line, and heap
contents. Authenticate the admin group before enabling it anywhere reachable.

### `net/http.Server.MaxHeaderValueCount`

Set on the `net/http.Server` in `internal/server/http/server.go`, alongside
read/write/idle timeouts. Before 1.27 only total header _size_ was
bounded, so a request could carry tens of thousands of tiny headers and burn CPU
in the parser.

### Free — no code changes

- `encoding/json` v1 is reimplemented on v2, so unmarshal is faster everywhere,
  including inside dependencies
- HTTP/1 response bodies auto-drain on close, improving connection reuse
- Size-specialized allocation cuts the cost of small allocations by up to 30%
- `go test` runs the `stdversion` vet check by default
- `go mod tidy` merges duplicate require blocks for `go 1.27+` modules

---

## Architecture

### Request lifecycle

```
[client request]
       │
  appctx.Middleware   injects RequestContext · recovers panics · calls ErrorHandler
       │
  Secure              OWASP security headers
  CORS                cross-origin negotiation
  Gzip                response compression
  ContextTimeout      cancels requests after 60 s
  RateLimiter         per-IP token bucket (100 req/s)
  BodyLimit           rejects payloads > 2 MiB
       │
  [route handler]
       │
  defer (appctx.Middleware)
       ├─ ErrorHandler  →  ParseError  →  writes JSON envelope
       └─ PrintLog      →  Error (≥500) / Warn (4xx) / Info (2xx)
                                │
                          MattermostCore  ←  goroutine, Error+ in prod/testing
```

### Dependency injection

The container is assembled in `app.New()`:

```
fx.Supply(cfg)
fx.Module("api", …modules…)
  ├─ admin.Module                    HTTP admin handlers
  ├─ v1.Module()                     HTTP example handlers
  └─ grpcapi.Module                  gRPC Greeter (when enabled)
server.Module
  ├─ NewLogger                       stdout + optional MattermostCore
  ├─ manager.Module                  connects storage, checks readiness
  ├─ http.Module                     Echo, router, HTTP lifecycle
  └─ grpc.Module                     gRPC lifecycle, health, reflection
app.NewModule()
  └─ middleware + service providers
```

Storage starts before transports. Both listeners bind synchronously, so occupied
ports fail startup. On shutdown, Fx drains gRPC and HTTP before closing storage;
expired stop deadlines force remaining connections closed. Partial storage
startup is rolled back, and cleanup attempts every connection even if one fails.

### API versioning

Each version is an independent fx module with its own handler tag, so v1 and v2
registrars can never mix.

| Constant          | Value                   | Used by                              |
| ----------------- | ----------------------- | ------------------------------------ |
| `TagAdminHandler` | `group:"admin-handler"` | admin module                         |
| `TagV1Handler`    | `group:"v1-handler"`    | v1 module                            |
| `TagModule`       | `group:"modules"`       | all routers → `Router.Register(ctx)` |

**Adding v2** — three steps:

```go
// 1. app/router/tags.go
TagV2Handler = `group:"v2-handler"`

// 2. app/router/handler.go
func ProvideV2Handler(constructor any) fx.Option {
    return ProvideHandler(constructor, TagV2Handler)
}

// 3. api/v2/module.go — copy the v1 shape, mount at cfg.API.V2.BasePath
```

Then add `V2` to `APIConfig` in `internal/config/env.go` and append it in
`api/main.go` behind `cfg.API.V2.Enable`.

---

## Responses

Every response uses the same envelope:

```jsonc
// success
{ "code": 0, "message": "OK", "data": { … } }

// list — response.Meta wraps slices under "list"
{ "code": 0, "message": "OK", "meta": { "list": [ … ] } }

// error
{ "code": -9, "message": "not_found" }
```

## Error handling

Return a sentinel directly, or clone it with a custom message:

```go
return apperror.ErrNotFound

return apperror.NewError(apperror.ErrNotFound,
    apperror.Message("invoice not found"))

return apperror.NewError(apperror.ErrNotFound,
    apperror.Message("invoice not found"),
    apperror.Join(dbErr))          // cause is appended to the message
```

`ErrorHandler → response.ParseError` normalises everything:

| Incoming                                     | Becomes                                                   |
| -------------------------------------------- | --------------------------------------------------------- |
| `validator.ValidationErrors`                 | `ErrValidationError` (400) with a readable field message  |
| `*apperror.Error`                            | used as-is                                                |
| anything implementing `echo.HTTPStatusCoder` | mapped to the closest sentinel, original status preserved |
| anything else                                | `ErrUnknownError` (500)                                   |

That third row covers Echo's own errors — an unmatched route, a 413 from
`BodyLimit`, a 429 from `RateLimiter`. They are an unexported type, so they are
resolved via `echo.StatusCode` rather than a type switch.

Sentinels are defined in `app/errors/errors.go`:

| Sentinel              | Code | HTTP |
| --------------------- | ---- | ---- |
| `ErrUnknownError`     | -1   | 500  |
| `ErrValidationError`  | -2   | 400  |
| `ErrUnauthorized`     | -3   | 403  |
| `ErrBadRequest`       | -4   | 400  |
| `ErrUnauthenticated`  | -5   | 401  |
| `ErrForbidden`        | -6   | 403  |
| `ErrInvalidTOTP`      | -8   | 400  |
| `ErrNotFound`         | -9   | 404  |
| `ErrInvalidToken`     | -10  | 403  |
| `ErrTooManyRetries`   | -11  | 403  |
| `ErrRouteNotFound`    | -12  | 404  |
| `ErrRequestTimeout`   | -13  | 503  |
| `ErrMethodNotAllowed` | -14  | 405  |

Codes must be unique — `newError` panics at startup on a collision. The `-5xx`
block holds the user-domain examples; delete them if your service has no users.

---

## Datetime mock (development only)

Pass `mock_date` to override the current time for one request:

```
GET /api/v1/examples?mock_date=2024-01-15T09:00:00+07:00
```

```go
t := datetime.FromContext(c.Request().Context())
```

---

## Deployment

`build/Dockerfile` is a two-stage build: `golang:1.27-alpine` compiles a static,
stripped binary, and the runtime stage is `alpine` with a non-root `app` user.

The entrypoint hydrates environment from Docker/Swarm secrets mounted at
`/run/secrets` before starting the binary, and refuses to start if `APP_ENV` or
`APP_PORT` is unset.

```sh
make build            # docker build → $IMG/app:$TAG
make push             # push $TAG (+ :testing for non-main branches)
make tag-prod         # retag $TAG as :production and push
```

`IMG` and `TAG` come from `include.mk`, which reads GitLab CI variables when
they are present and falls back to local defaults otherwise.

---

## Key dependencies

| Package                                    | Version      | Purpose                          |
| ------------------------------------------ | ------------ | -------------------------------- |
| `github.com/labstack/echo/v5`              | v5.1.1       | HTTP framework                   |
| `go.uber.org/fx`                           | v1.24.0      | Dependency injection / lifecycle |
| `go.uber.org/zap`                          | v1.28.0      | Structured logging               |
| `github.com/thessem/zap-prettyconsole`     | v0.6.0       | Human-readable dev logs          |
| `github.com/jackc/pgx/v5`                  | v5.6.0       | PostgreSQL driver                |
| `gorm.io/gorm` + `gorm.io/driver/postgres` | v1.25 / v1.6 | ORM                              |
| `github.com/redis/go-redis/v9`             | v9.19.0      | Redis client                     |
| `github.com/go-playground/validator/v10`   | v10.30.2     | Struct validation                |
| `github.com/joho/godotenv`                 | v1.5.1       | `.env` loading                   |

## gRPC server

The optional gRPC transport runs alongside HTTP in the same Fx application.
Enable it with `GRPC_ENABLE=true`; `GRPC_HOST` defaults to `localhost` and
`GRPC_PORT` to `50051`. Set `GRPC_HOST=0.0.0.0` inside containers and publish
port 50051. The listener uses plaintext HTTP/2; terminate TLS at your proxy.

For local inspection, set `GRPC_REFLECTION_ENABLE=true` and run:

```sh
grpcurl -plaintext localhost:50051 list
grpcurl -plaintext -d '{"service":""}' localhost:50051 grpc.health.v1.Health/Check
```

The standard health service reports transport availability, not database
readiness; use the HTTP admin health endpoint for database checks. Reflection
is disabled by default. Shutdown drains RPCs until the Fx stop deadline, then
forces remaining connections closed. Bind failures fail application startup.

Feature handlers implement `app/grpc.Handler`, mirroring the HTTP handler
provider convention. After generating Go bindings for your protobuf service:

```go
// In your feature package; pb is your generated protobuf package.
func (h *Handler) Register(s grpc.ServiceRegistrar) {
    pb.RegisterGreeterServer(s, h)
}

// In the feature's Fx module (appgrpc imports app/grpc):
appgrpc.ProvideHandler(NewHandler)
```

Embed the generated `pb.UnimplementedGreeterServer` in your handler and implement
its RPC methods. Include that feature module in `app.New` options. All grouped
handlers register before serving. Transport lifecycle lives in
`internal/server/grpc`; the application-facing registration contract lives in
`app/grpc`. gRPC methods use protobuf responses and gRPC status errors, rather
than the HTTP JSON envelope.

### Run the Greeter example

Start local storage, then run the API with gRPC enabled:

```sh
just up
GRPC_ENABLE=true GRPC_REFLECTION_ENABLE=true just run
```

In another terminal, run the Go client (no grpcurl installation required):

```sh
just grpc-example "Ada"
# Hello, Ada!
# Or:
go run ./cmd/grpc -addr localhost:50051 -name Ada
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
generated with protoc 35.1. This follows the
[official gRPC Go generation workflow](https://grpc.io/docs/languages/go/basics/).
`just new` also rewrites protobuf `go_package` paths so generation continues to
work after renaming the template.

### Verification

`go test ./...` includes real HTTP/gRPC listener tests, Greeter success and
validation calls, panic recovery, repository transaction rollback, and Fx graph
construction. Existing PostgreSQL repository tests skip when storage is absent;
start `just up` to include those integration tests. The resolver regression test
uses SQLite and does not need external storage.

## GraphQL (gqlgen)

GraphQL runs on the existing Echo HTTP server and shares its middleware and graceful
shutdown. Enable it independently of REST and gRPC:

```sh
GRAPHQL_ENABLE=true GRAPHQL_PLAYGROUND_ENABLE=true just run
```

The endpoint is `http://localhost:3000/api/graphql`; the browser playground is at
`http://localhost:3000/api/graphql/playground`. `API_BASE_PATH` changes the `/api`
prefix. Normal application startup still uses the configured PostgreSQL and Redis
connections (`just up`).

| Variable | Default | Description |
| --- | --- | --- |
| `GRAPHQL_ENABLE` | `false` | Mount the GraphQL endpoint |
| `GRAPHQL_PLAYGROUND_ENABLE` | `false` | Enable the playground and schema introspection |

Call the greeting query with a variable:

```sh
curl http://localhost:3000/api/graphql \
  -H 'Content-Type: application/json' \
  -d '{"query":"query($name: String!) { hello(name: $name) }","variables":{"name":"Gothend"}}'
# {"data":{"hello":"Hello, Gothend!"}}
```

Create a todo, then list todos:

```sh
curl http://localhost:3000/api/graphql \
  -H 'Content-Type: application/json' \
  -d '{"query":"mutation { createTodo(input: {text: \"Try gqlgen\"}) { id text done } }"}'

curl http://localhost:3000/api/graphql \
  -H 'Content-Type: application/json' \
  -d '{"query":"{ todos { id text done } }"}'
```

Todos are shared across REST, GraphQL, and gRPC through one application service.
They are held in memory and reset on restart. Blank text and text longer than 256
characters are rejected. Responses use GraphQL's standard `data`/`errors` shape.
The transport supports GET queries and JSON POST requests, with a 1 MiB request-body
limit and an operation complexity limit of 100.

Edit `api/graphql/graph/schema.graphqls`, then run `just graphql` (or
`go generate ./api/graphql`). The [gqlgen](https://gqlgen.com/) generator is pinned
as a Go tool in `go.mod`; generated bindings and models are committed so builds
need no generation step. Implement new fields in `schema.resolvers.go`. Register shared services in
`app/service/module.go`, then inject them through the GraphQL `Resolver` or the
REST/gRPC handler constructors.


### Sharing DTOs and services across transports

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
      - github.com/pivotkernel/gothend/app/dto.Todo
  NewTodo:
    model:
      - github.com/pivotkernel/gothend/app/dto.NewTodo
```

`just new` rewrites these module paths too. The GraphQL schema still defines the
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
