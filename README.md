# gothend

A Go framework for building microservices that speak HTTP, gRPC, GraphQL and
WebSocket through **one request pipeline** — Echo v5, Uber fx, Zap, PostgreSQL (pgx +
GORM) and Redis, with a JSON envelope and typed error codes.

Each service is its own Go module that imports gothend and lists only the
pieces it needs. Fixes to the framework reach every service with `go get -u`
instead of being copied between forks.

```go
func main() {
    cfg := config.New()
    gothend.New(cfg,
        gothend.HTTP(),
        gothend.Admin(),                            // /livez, /readyz, pprof
        gothend.If(cfg.GRPC.Enable, gothend.GRPC()),
        gothend.WebSocket(),                        // JSON messages at /api/ws
        gothend.Postgres(),                         // omit → no DB needed to boot

        billing.Module(),                           // the service's own code
    ).Run()
}
```

|                      |                                             |
| -------------------- | ------------------------------------------- |
| Language             | Go 1.27                                     |
| HTTP framework       | [Echo v5](https://github.com/labstack/echo) |
| Dependency injection | [Uber fx](https://github.com/uber-go/fx)    |
| Structured logging   | [Uber Zap](https://github.com/uber-go/zap)  |
| Storage              | PostgreSQL (pgx + GORM) · Redis — opt-in    |

---

## Start a new service

```sh
go install github.com/pivotkernel/gothend/cmd/gothend@latest

gothend new billing --module github.com/acme/billing --grpc --postgres
cd billing
cp .env.example .env
go mod tidy
just up      # postgres, because --postgres was chosen
just dev     # hot reload on :3000
```

```sh
curl localhost:3000/api/v1/hello
curl localhost:3000/api/admin/health/livez    # liveness: the process answers
curl localhost:3000/api/admin/health/readyz   # readiness: every chosen store answers
```

`gothend new` renders only what you asked for:

| Flag | Adds |
| --- | --- |
| `--grpc` | the gRPC server and an `api/grpc` module |
| `--graphql` | `gqlgen.yml`, a schema with a working `hello` query, and `just graphql` — run it once after `go mod tidy` to generate the bindings |
| `--websocket` | the WebSocket endpoint and an `api/ws` module with a `ping` handler |
| `--postgres` / `--redis` | the store, its `.env.example` block and a `docker-compose.yml` |

Without a store flag the service boots with no infrastructure at all.

Until gothend is published, build against a local checkout:

```sh
# from this repository
just new ../billing github.com/acme/billing --grpc
# or: gothend new ../billing --module github.com/acme/billing --replace .
```

`--replace` writes a `replace` directive into the service's `go.mod`, relative
to the service when the two share a parent directory.

### What a generated service looks like

```
billing/
├── cmd/server/main.go        gothend.New(cfg, api.Modules(cfg)...).Run()
├── api/
│   ├── api.go                composition: transports, stores, API surfaces
│   ├── v1/module.go          router.APIModule("v1", "/v1", ...)  → /api/v1
│   ├── v1/hello/handler.go   starter endpoint
│   ├── grpc/module.go        (--grpc) grpcserver.ProvideHandler registrations
│   ├── graphql/              (--graphql) schema, resolvers, generated bindings
│   └── ws/module.go          (--websocket) wsserver.ProvideHandler registrations
├── app/module.go             transport-independent application modules
├── build/Dockerfile          static binary on alpine, non-root
├── docker-compose.yml        (store flags) local infra
├── .env.example  .air.toml  Justfile  README.md
```

`examples/todo` is a fully worked service in the same shape: one in-memory
Todo application served over REST, gRPC, GraphQL and WebSocket at once — a
todo created on any of them is pushed live to subscribed sockets. It is a separate
Go module that consumes this framework exactly as a generated service would.

---

## Building blocks

Everything is opt-in except the core, which every service gets.

| Option | Provides | Requires |
| --- | --- | --- |
| _(core)_ | config, logger, the shared policy chain, the storage manager | — |
| `gothend.HTTP()` | Echo server on `APP_HOST:APP_PORT` with the edge stack (security headers, CORS, gzip, timeout, rate limit, body limit) | — |
| `gothend.Admin()` | `/health/livez`, `/health/readyz`, pprof (opt-in) under `API_BASE_PATH + API_ADMIN_BASE_PATH` | HTTP |
| `gothend.GRPC()` | gRPC server on `GRPC_HOST:GRPC_PORT`, standard health service, optional reflection | — |
| `gothend.GraphQL()` | mounts the service's `graphql.ExecutableSchema` at `API_BASE_PATH/graphql` | HTTP |
| `gothend.WebSocket()` | JSON message routing at `API_BASE_PATH + WS_PATH`, a `*wsserver.Hub` for rooms and broadcast | HTTP |
| `wsserver.RedisBroker()` | carries WebSocket broadcasts across replicas over Redis pub/sub | WebSocket, Redis |
| `gothend.Postgres()` | `*postgres.PostgreSQL`, connected at start, included in readiness | — |
| `gothend.Redis()` | `*redis.Redis`, connected at start, included in readiness | — |
| `gothend.Policy(ctor)` | a request policy that runs behind every transport | — |
| `gothend.If(cond, ...)` | includes options only when `cond` is true | — |

Stores connect before any transport accepts traffic and close only after
transports drain. A store whose required variables are missing fails the
service at boot with the variable names — credentials have no code defaults.

### Packages

| Package | What it is |
| --- | --- |
| `gothend` | `New`, `Core` and the options above |
| `config` | framework configuration from env; `GetEnv*` helpers for service config |
| `appctx` · `apperror` · `policy` | the transport-neutral pipeline: request context, error classification, policies |
| `httpserver` · `…/router` · `…/request` · `…/response` · `…/echomw` · `…/admin` | HTTP transport, route declaration, parsing/validation, JSON envelope |
| `grpcserver` · `…/grpcmw` | gRPC transport and its pipeline adapter |
| `graphqlserver` · `…/gqlmw` | GraphQL mounting and its pipeline adapter |
| `wsserver` | WebSocket transport: message routing, per-message pipeline, hub, brokers |
| `storage` · `…/postgres` · `…/redis` | store lifecycle manager and the opt-in stores |
| `repository` | generic GORM repository `IBaseRepository[T]` |
| `logger` · `pkg/…` | zap setup, datetime injection, GORM query helpers |
| `cmd/gothend` | the CLI |

---

## The CLI

```sh
gothend new <dir> --module <path> [--name n] [--grpc] [--graphql] [--websocket] [--postgres] [--redis] [--replace <gothend>]
gothend add module billing                              # app/modules/billing, wired into app/module.go
gothend add api invoices --transport http --module v1   # api/v1/invoices, wired into api/v1/module.go
gothend add api invoices --transport grpc               # proto/invoices/v1/invoices.proto
gothend add api invoices --transport graphql            # schema extension for gqlgen
gothend add api invoices --transport ws                 # api/ws/invoices, wired into api/ws/module.go
gothend rename github.com/acme/ledger ledger            # re-point module path and service name
gothend completion zsh
```

Every modifying command previews with `--dry-run`, validates the whole change
before writing anything, never overwrites an existing file, and refuses to
follow symlinks. `add` and `rename` take `--dir` to target a project from
elsewhere.

Registration uses explicit `// #inject:moduleImport` markers in import blocks
and `// #inject:module` markers in Fx option lists. Keep each on its own line;
missing or duplicate markers are rejected before anything is written.
Templates live in `internal/scaffold/templates` (`templates/new` for
`gothend new`, with `[[ ]]` delimiters); reinstall the CLI after editing them.

---

## Working on gothend

```sh
just              # list recipes
just test         # framework + CLI + examples/todo
just lint         # go vet on both modules
just up / down    # postgres + redis for the repository integration tests
just example      # run examples/todo with hot reload
just install-cli  # put gothend on PATH
```

`just ci` runs exactly what GitHub Actions runs, locally.

`just test` includes a test that generates a service with `gothend new`,
resolves it against this checkout from the module cache, scaffolds into it and
builds it — so a framework change that breaks generated services fails here.
The PostgreSQL repository tests skip unless `just up` is running.

### CI and releases

| Workflow | When | What |
| --- | --- | --- |
| `.github/workflows/ci.yml` | every PR and push to `main` | gofmt · `go mod tidy -diff` · vet · generated GraphQL drift · `go test -race` on both modules against Postgres and Redis service containers · example image build |
| `.github/workflows/release.yml` | pushing a `v*.*.*` tag | runs CI, builds `gothend` for linux/darwin (amd64, arm64) and windows/amd64, publishes a GitHub Release with checksums, warms proxy.golang.org |
| `.github/dependabot.yml` | weekly | Go modules (both) and the actions themselves |

CI sets `GOTHEND_REQUIRE_INFRA=1`: tests that need Postgres, Redis or a warm
module cache, which skip on a laptop, **fail** in CI instead — a broken
service container cannot pass silently.

Releasing the framework is tagging it; Go modules are served from the
repository:

```sh
git tag v0.1.0 && git push origin v0.1.0
```

Actions are pinned to major versions and kept current by Dependabot. For
stricter supply-chain control, pin them to commit SHAs.

### CI/CD for generated services

`gothend new` also writes `.github/workflows/ci.yml` and `.github/dependabot.yml`
into the service. Its pipeline tests every PR (with Postgres/Redis service
containers when the service uses them), checks gofmt, tidy, vet and — with
`--graphql` — generated-code drift, then builds the image, pushing it to
`ghcr.io/<owner>/<repo>` on `main` (tag `main`, `sha-…`) and on version tags
(`1.2.3`, `1.2`). It fails fast with a clear message while `go.mod` still
`replace`s gothend with a local path: depend on a released version first.
A generated starter test (`api/api_test.go`) builds the whole dependency graph,
so wiring mistakes fail in CI rather than at deploy time.

---

## Environment variables

`config.New()` loads `.env`, then `.env.<APP_ENV>` if present, into the process
environment. Services read their own settings with `config.GetEnv`,
`GetEnvAsInt` and `GetEnvAsBool` after that.

### App

| Variable   | Default       | Description                                         |
| ---------- | ------------- | --------------------------------------------------- |
| `APP_ENV`  | `development` | `development` · `testing` · `master` · `production` |
| `APP_HOST` | `localhost`   | HTTP bind host                                      |
| `APP_PORT` | `3000`        | HTTP bind port                                      |
| `APP_NAME` | `service`     | Service name in logs and health output              |

### HTTP / admin

| Variable                 | Default  | Description                                                     |
| ------------------------ | -------- | --------------------------------------------------------------- |
| `API_BASE_PATH`          | `/api`   | Prefix for every API module, admin and GraphQL                  |
| `API_ADMIN_ENABLE`       | `true`   | Read by services to gate `gothend.Admin()`                      |
| `API_ADMIN_BASE_PATH`    | `/admin` | Admin prefix (relative to `API_BASE_PATH`)                      |
| `API_ADMIN_PPROF_ENABLE` | `false`  | Mount pprof under the admin prefix and label request goroutines |

### gRPC / GraphQL / WebSocket

| Variable                    | Default     | Description                                          |
| --------------------------- | ----------- | ---------------------------------------------------- |
| `GRPC_ENABLE`               | `false`     | Read by services to gate `gothend.GRPC()`            |
| `GRPC_HOST` / `GRPC_PORT`   | `localhost` / `50051` | gRPC bind address                          |
| `GRPC_REFLECTION_ENABLE`    | `false`     | Register the reflection service                      |
| `GRAPHQL_ENABLE`            | `false`     | Read by services to gate `gothend.GraphQL()`         |
| `GRAPHQL_PLAYGROUND_ENABLE` | `false`     | Serve the playground and allow introspection         |
| `WS_ENABLE`                 | `false`     | Read by services to gate `gothend.WebSocket()`       |
| `WS_PATH`                   | `/ws`       | WebSocket endpoint, relative to `API_BASE_PATH`      |
| `WS_ALLOWED_ORIGINS`        | _(empty)_   | Comma-separated browser origins; empty = same-origin only |

The `*_ENABLE` flags do nothing by themselves: including an option is what
enables it. They exist so a service can make a transport configurable with
`gothend.If(cfg.GRPC.Enable, ...)`.

### Logger

| Variable             | Default               | Description                                  |
| -------------------- | --------------------- | -------------------------------------------- |
| `LOGGER_LEVEL`       | `0`                   | Debug=`-1` · Info=`0` · Warn=`1` · Error=`2` |
| `LOGGER_PRETTIER`    | `true`                | Pretty-print logs outside production         |
| `LOGGER_TIME_FORMAT` | `2006-01-02 15:04:05` | Timestamp format                             |

### PostgreSQL / Redis — only read when the store is included

| Variable                 | Default     | Description                |
| ------------------------ | ----------- | -------------------------- |
| `POSTGRESQL_DB_HOST`     | `localhost` | Host — **required**        |
| `POSTGRESQL_DB_PORT`     | `5432`      | Port                       |
| `POSTGRESQL_DB_NAME`     | _(none)_    | Database — **required**    |
| `POSTGRESQL_DB_USER`     | _(none)_    | User — **required**        |
| `POSTGRESQL_DB_PASSWORD` | _(none)_    | Password                   |
| `POSTGRESQL_DB_SSL_MODE` | `disable`   | SSL mode                   |
| `REDIS_HOST`             | `localhost` | Host — **required**        |
| `REDIS_PORT`             | `6379`      | Port                       |

This repository's `docker-compose.yml` binds Postgres on 55432 and Redis on
56379 so it does not collide with other projects.

### Alerting

| Variable                 | Default   | Description                                                                   |
| ------------------------ | --------- | ----------------------------------------------------------------------------- |
| `MATTERMOST_WEBHOOK_URL` | _(empty)_ | Incoming webhook — enables Error+ alerts when set (production / testing only) |
| `MATTERMOST_CHANNEL`     | _(empty)_ | Optional channel override                                                     |

---

## Adding a resource

Scaffold it with `gothend add api invoices --transport http --module v1`, or
write it by hand — see `examples/todo/api/v1/example/` for a complete one.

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

**2. Register it** in the API module:

```go
func Module() fx.Option {
    return router.APIModule("v1", "/v1",
        fx.Provide(repository.NewPostgres[Invoice]),
        router.ProvideFor("v1", invoice.NewHandler),
    )
}
```

**3. Nothing else.** `Reflect()` finds the routes at startup.

---

## What gothend uses from Go 1.27

### Typed repositories — `repository`

`BaseRepository[T]` implements `IBaseRepository[T]`, with one Fx provider per
entity. The database handle is resolved at query time so constructors can safely
run before storage connects:

```go
fx.Provide(repository.NewPostgres[Order])   // requires gothend.Postgres()

func NewOrderService(orders repository.IBaseRepository[Order]) *OrderService
```

Queries take a context and optional `pkg/gorm/query` options:

```go
order, err := orders.GetById(ctx, 42)
items, err := orders.GetMany(ctx)
created, err := orders.Create(ctx, &Order{})
```

Use `WithTx(tx)` to bind a repository to a transaction, or
`UseTxIfExist(ctx)` to use the transaction stored by `repository/dbtx`.
`NewBaseRepository(db)` remains available for direct handle injection in tests.

### `uuid` — now standard library

Replaced a hand-rolled v4 generator in `appctx/request.go` and the ad-hoc
hex IDs in the example repository. Both use `uuid.NewV7()`: the leading 48 bits
are a timestamp, so IDs sort chronologically and inserts land at the right edge
of a B-tree index instead of scattering across it.

### `encoding/json/v2` — stricter request decoding

`httpserver/json.go` implements Echo's `JSONSerializer` on top of
v2. Go 1.27 already reimplements v1 on top of v2, so the speedup comes for free;
the reason to opt in explicitly is the stricter defaults. v1 silently accepts
two things an API should not:

| Body                      | `encoding/json`      | gothend     |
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

The same flag turns on `echomw.UseProfilerLabels`, which tags each request
goroutine with its route template, method, and request ID. Go 1.27 carries pprof
labels into traceback headers for modules declaring `go 1.27+`, so a leaked
goroutine names the route that spawned it. Labels use the route template
(`/api/v1/examples/:id`), not the URI, to keep cardinality bounded.

Off by default — pprof exposes stack traces, the command line, and heap
contents. Authenticate the admin group before enabling it anywhere reachable.

### `net/http.Server.MaxHeaderValueCount`

Set on the `net/http.Server` in `httpserver/server.go`, alongside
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
  echomw.RequestContext   appctx.Start → policy chain → recover → Fail → Finish
       │
  Secure                  OWASP security headers        ┐
  CORS                    cross-origin negotiation      │
  Gzip                    response compression          │ HTTP-only edge:
  ContextTimeout          cancels requests after 60 s   │ no meaning on gRPC
  RateLimiter             per-IP token bucket (100/s)   │
  BodyLimit               rejects payloads > 2 MiB      ┘
       │
  [route handler]
       │
  defer (echomw.RequestContext)
       ├─ ErrorHandler  →  apperror.Resolve  →  response.Write (JSON envelope)
       └─ Finish        →  Error (≥500) / Warn (4xx) / Info (2xx)
                                │
                          MattermostCore  ←  goroutine, Error+ in prod/testing
```

gRPC runs the same sequence through `grpcmw.Interceptor`, and GraphQL inherits
the HTTP chain plus its own operation-level hooks. See
[Middleware across protocols](#middleware-across-protocols).

### Middleware across protocols

Neither "one shared stack for everything" nor "a stack per protocol" is right.
The split is by **layer**, not by transport: share the policy, duplicate only
the plumbing.

| Tier                   | Shared?                | What lives there                                                                       | Package                                  |
| ---------------------- | ---------------------- | -------------------------------------------------------------------------------------- | ---------------------------------------- |
| **1. Transport edge**  | No, and shouldn't be   | CORS, gzip, security headers, `BodyLimit`; `MaxRecvMsgSize`, keepalive, TLS creds       | `echomw`, `grpcmw`                       |
| **2. Policy core**     | Yes — one implementation | request identity, auth, tenancy, clock, deadline budget, log fields, error classification | `appctx`, `policy`          |
| **3. Adapters**        | Thin, per transport    | `echo.MiddlewareFunc`, `grpc.UnaryServerInterceptor`, `graphql.HandlerExtension`         | `echomw`, `grpcmw`, `gqlmw`              |

Tier 1 cannot be shared because the concepts do not exist across transports —
gzip and CORS are meaningless to an RPC stream; keepalive is meaningless to
Echo. Unifying them yields an abstraction with `if transport == "http"` inside,
which is worse than two files.

Tier 2 must be shared, because that is where correctness and observability
live. It is enforced, not just documented: `appctx`, `apperror` and
`policy` import no transport package, and
`policy/boundary_test.go` fails the build if that ever changes.

**Where does a new concern go?** If it reads or writes only `context.Context`,
it is a `Policy` (tier 2). If it touches headers, status codes, or wire framing,
it is tier 1/3.

#### Writing a shared policy

A `Policy` is cross-cutting behaviour as a pure context transformation. The same
instance runs behind REST, GraphQL and gRPC:

```go
type Policy interface {
    Name() string
    Apply(ctx context.Context, info appctx.RequestInfo) (context.Context, error)
}
```

`appctx.RequestInfo` is the transport-shaped half of a request reduced to what
every protocol can answer — method, route identity, protocol, remote IP, host,
and `Param` for header/metadata/query lookups. Returning an error aborts the
request; each adapter renders it in its own format, so a policy returning
`apperror.ErrUnauthenticated` becomes a 401 over HTTP and
`codes.Unauthenticated` over gRPC without knowing either exists.

Register it once and all three transports pick it up:

```go
// in the service's api.Modules, or any Fx module
gothend.Policy(auth.NewPolicy)
```

`policy.NewDatetimePolicy` is the worked example. Authentication is the
next concern that belongs here — writing it as HTTP middleware is what makes
gRPC quietly unauthenticated.

#### What each adapter owns

```
policy/                   Policy · Chain · DefaultRequestTimeout · DatetimePolicy  ← tier 2, no transport imports
httpserver/echomw/        RequestContext · ErrorHandler                            ← tier 3
                          Secure · CORS · Gzip · RateLimiter · BodyLimit · UseProfilerLabels
grpcserver/grpcmw/        Unary · Stream · ServerOptions                           ← tier 3
                          Resolve · Code · HTTPCode (apperror ↔ gRPC codes)
graphqlserver/gqlmw/      Extension · ErrorPresenter · Recover                     ← tier 3
```

Every adapter runs the same six steps — `appctx.Start`, policy chain, recover,
`Fail`, render, `Finish` — so one request ID, one log shape and one error
vocabulary span all three. `recover()` stays in each adapter because Go only
reports a panic to a function that was itself deferred; `RequestContext.Panic`
takes the recovered value instead.

The shared request budget is `policy.DefaultRequestTimeout`. The *value* is
shared; enforcement cannot be — Echo installs middleware that can also write a
timeout response, `grpcmw` applies a context deadline. Keeping the number in one
place is what stops the two from drifting.

### Dependency injection

`gothend.New(cfg, opts...)` is `fx.New(gothend.Core(cfg), opts...)`:

```
gothend.Core(cfg)
  ├─ fx.Supply(cfg)
  ├─ logger.New                      stdout + optional MattermostCore
  ├─ policy.NewChain                 shared request pipeline
  ├─ policy.NewDatetimePolicy        one Policy, all transports
  └─ storage.Module                  connects registered stores, readiness
service options, e.g.
  ├─ gothend.HTTP()                  Echo, router, echomw, HTTP lifecycle
  ├─ gothend.GRPC()                  grpcmw, gRPC lifecycle, health, reflection
  ├─ gothend.Postgres()              registers a storage.Connection
  └─ api.Surfaces(cfg)               the service's own modules
```

The transport adapters — `echomw.NewMiddleware` in `httpserver.Module`,
`grpcmw.NewInterceptor` in `grpcserver.Module` — take the same
`*policy.Chain`.

Stores register themselves into the `storage-connections` Fx group; the
manager connects them in name order at start (rolling back on failure) and
closes them in reverse at stop, attempting every one. Because `storage.Module`
is part of the core, its start hook runs before any transport's. Both
listeners bind synchronously, so an occupied port fails startup; on shutdown Fx
drains gRPC and HTTP before closing stores.

### API versioning

An API surface is `router.APIModule(name, basePath, opts...)`. Each gets its
own handler group (`router.HandlerTag(name)` → `group:"<name>-handler"`), so
versions never mix. Adding v2 is a second module:

```go
func Module() fx.Option {
    return router.APIModule("v2", "/v2",
        router.ProvideFor("v2", invoices.NewHandler),
    )
}
```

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

`apperror.Resolve` normalises everything, for every transport:

| Incoming                                     | Becomes                                                   |
| -------------------------------------------- | --------------------------------------------------------- |
| `*apperror.Error` (including wrapped)        | used as-is, cloned                                        |
| `validator.ValidationErrors`                 | `ErrValidationError` (400) with a readable field message  |
| `context.DeadlineExceeded`                   | `ErrRequestTimeout`                                       |
| `context.Canceled`                           | `ErrRequestCanceled` (499) — a warning, not a 5xx page    |
| anything with a `StatusCode() int` method    | mapped to the closest sentinel, original status preserved |
| anything else                                | `ErrUnknownError` (500), cause logged but never sent      |

That fifth row covers Echo's own errors — an unmatched route, a 413 from
`BodyLimit`, a 429 from `RateLimiter`. They are an unexported type, so they are
resolved structurally via `errors.As` rather than a type switch. `apperror`
imports no transport package, which is what lets gRPC and GraphQL reach the same
verdict without going through an HTTP-shaped code path.

Each transport then renders that one verdict in its own vocabulary:

| Transport | Rendered by            | Client sees                                     |
| --------- | ---------------------- | ----------------------------------------------- |
| REST      | `response.Write`       | `{"code": -9, "message": "not_found"}`          |
| GraphQL   | `gqlmw.ErrorPresenter` | `extensions: { code: -9, status: 404 }`         |
| gRPC      | `grpcmw.Resolve`       | `codes.NotFound` + `x-error-code: -9` trailer   |

Declare service-level errors as `*apperror.Error` and every transport classifies
them for free — no per-handler mapping:

```go
// app/service/todo.go
var ErrInvalidTodoText = apperror.NewError(
    apperror.ErrValidationError,
    apperror.Message("text must contain between 1 and 256 characters"),
)
```

Sentinels are defined in `apperror/errors.go`:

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
| `ErrRequestCanceled`  | -15  | 499  |

Codes must be unique — `newError` panics at startup on a collision. The `-5xx`
block holds the user-domain examples; delete them if your service has no users.

---

## Datetime mock (development only)

`policy.DatetimePolicy` seeds every request's clock. It is a shared Policy,
so the override works on every transport: `?mock_date=` over HTTP, a `mock_date`
metadata entry over gRPC.

```
GET /api/v1/examples?mock_date=2024-01-15T09:00:00+07:00
```

```sh
grpcurl -plaintext -H 'mock_date: 2024-01-15T09:00:00+07:00' \
  -d '{"text":"hi"}' localhost:50051 todo.v1.TodoService/CreateTodo
```

```go
t := datetime.FromContext(ctx)
```

Ignored outside `APP_ENV=development`. An unparseable value is a
validation error, rendered by whichever transport received it.

---

## Deployment

`gothend new` writes `build/Dockerfile`: a two-stage build that compiles a
static, stripped binary on `golang:1.27-alpine` and runs it on `alpine` as a
non-root user, with `APP_HOST=0.0.0.0` (and `GRPC_HOST=0.0.0.0` with gRPC) so
it listens inside the container. Point Kubernetes `livenessProbe` at
`/api/admin/health/livez` and `readinessProbe` at `/api/admin/health/readyz`.

`examples/todo` keeps the fuller GitLab-oriented setup — entrypoint with
Docker/Swarm secret hydration, `make build` / `push` / `tag-prod` driven by
`include.mk`. Its image builds from the repository root because it compiles
against the framework next to it.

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

## gRPC

`gothend.GRPC()` runs gRPC alongside HTTP in the same Fx application, on
`GRPC_HOST:GRPC_PORT` (default `localhost:50051`; use `0.0.0.0` in containers).
The listener is plaintext HTTP/2 — terminate TLS at your proxy. The standard
health service reports transport availability; use
`/api/admin/health/readyz` for store readiness. Shutdown drains RPCs until the
Fx stop deadline, then forces remaining connections closed.

Feature handlers implement `grpcserver.Handler`:

```go
func (h *Handler) Register(s grpc.ServiceRegistrar) {
    pb.RegisterLedgerServiceServer(s, h)
}

// in api/grpc/module.go
grpcserver.ProvideHandler(ledger.NewHandler)
```

Handlers return protobuf messages and **plain application errors** — not
`status.Error`. `grpcmw.Interceptor` runs the shared request pipeline around
every RPC and maps the error on the way out (plus an `x-error-code` trailer
carrying the application code). An error that already carries a
`*status.Status` passes through unchanged, so calls into downstream gRPC
services keep their codes. Unary and stream RPCs log method, status and
latency, and recover panics as `Internal` without exposing details.

`gothend add api <name> --transport grpc` writes the contract; `just proto`
generates the bindings. See `examples/todo` for the Greeter and Todo services.

## GraphQL

`gothend.GraphQL()` mounts whatever `graphql.ExecutableSchema` the service
provides, on the existing Echo server — so it inherits the whole HTTP chain.
What it adds is operation-level: a complexity limit of 100, a 1 MiB body cap,
the operation name on the shared log line, and error presentation through
`apperror.Resolve`, so `extensions.code` means what `code` means in the REST
envelope. Introspection is enabled only with the playground.

```go
gothend.GraphQL(),
fx.Provide(graph.NewResolver, func(r *graph.Resolver) graphql.ExecutableSchema {
    return graph.NewExecutableSchema(graph.Config{Resolvers: r})
}),
```

The schema and its generated code belong to the service (gqlgen, pinned as a
Go `tool` in the service's `go.mod`). See `examples/todo/api/graphql`.


## WebSocket

`gothend.WebSocket()` serves one endpoint — `/api/ws` by default — on the
existing Echo server. Clients exchange JSON messages routed by `type`:

```
→ {"id":"1","type":"todo.create","data":{"text":"milk"}}
← {"id":"1","type":"todo.create","data":{"id":"…","text":"milk","done":false}}
← {"id":"2","type":"todo.create","error":{"code":-2,"message":"text must contain between 1 and 256 characters"}}
← {"type":"todo.created","data":{…}}                  server push: no id
```

A reply echoes the request's `id` (send none for fire-and-forget); errors are
always sent. `error.code` is the application code REST puts in its envelope
and gRPC in `x-error-code`.

```go
func (h *Handler) Routes(r *wsserver.Routes) {
    r.On("todo.create", wsserver.Handle(h.create))   // decodes + validates dto.NewTodo
}

func (h *Handler) create(ctx context.Context, c *wsserver.Conn, in dto.NewTodo) (*dto.Todo, error) {
    return h.todos.Create(ctx, in)
}

// in api/ws/module.go
wsserver.ProvideHandler(NewHandler)
```

**Same pipeline, twice.** The upgrade is an ordinary HTTP request, so CORS,
rate limiting and every policy run first and can refuse the handshake with a
normal 401/403 before a socket exists. Then every message gets its own request
context: a fresh request ID, the policy chain re-applied (a socket can outlive
a token), the shared timeout, panic recovery, classification through
`apperror.Resolve`, and one log line with `protocol=websocket` and the message
type as its path. The connection itself logs once, as the 101 upgrade, with
its lifetime as latency.

**Pushing.** Inject `*wsserver.Hub` anywhere — a REST handler, a gRPC
handler, a background job. `Conn.Join(room)` subscribes a socket;
`hub.Broadcast(ctx, room, type, data)` encodes once and fans out;
`Conn.Send` and `hub.Send(connID, …)` target one socket. Handlers may also
implement `OnConnect` (return an error to refuse the connection) and
`OnDisconnect`.

**Limits and lifecycle.** 1 MiB per message; messages on one connection are
handled in order, one at a time. A ping every 30s detects dead peers. A client
that falls 64 frames behind is disconnected rather than allowed to stall
broadcasts. Browser origins are same-origin unless listed in
`WS_ALLOWED_ORIGINS`. On shutdown every socket is closed with 1001 Going Away
before the HTTP server drains, so clients reconnect elsewhere.

**Several replicas.** Broadcasts are in-process by default. Add Redis and the
Redis broker and a broadcast on any replica reaches sockets on all of them
(channels are namespaced by `APP_NAME`; delivery is at-most-once, like Redis
pub/sub):

```go
gothend.WebSocket(), gothend.Redis(), wsserver.RedisBroker(),
```
