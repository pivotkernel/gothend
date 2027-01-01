// Package gothend assembles a service from opt-in building blocks.
//
// A service is its own Go module that imports this one and lists what it
// needs. Nothing is started or connected unless its option is included:
//
//	func main() {
//	    cfg := config.New()
//	    gothend.New(cfg,
//	        gothend.HTTP(),
//	        gothend.Admin(),                       // /livez, /readyz, pprof
//	        gothend.If(cfg.GRPC.Enable, gothend.GRPC()),
//	        gothend.WebSocket(),
//	        gothend.Postgres(),
//
//	        billing.Module(),                      // the service's own code
//	    ).Run()
//	}
//
// Every transport runs the same request pipeline — request context, the
// registered policies, error classification through apperror.Resolve, one
// structured log line — so a failure means the same thing over REST, gRPC,
// GraphQL and WebSocket, and a policy written once (auth, tenancy) applies to all of them.
package gothend

import (
	"github.com/pivotkernel/gothend/config"
	"github.com/pivotkernel/gothend/graphqlserver"
	"github.com/pivotkernel/gothend/grpcserver"
	"github.com/pivotkernel/gothend/httpserver"
	"github.com/pivotkernel/gothend/httpserver/admin"
	"github.com/pivotkernel/gothend/logger"
	"github.com/pivotkernel/gothend/policy"
	"github.com/pivotkernel/gothend/storage"
	"github.com/pivotkernel/gothend/storage/postgres"
	"github.com/pivotkernel/gothend/storage/redis"
	"github.com/pivotkernel/gothend/wsserver"
	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"
	"go.uber.org/zap"
)

// New builds the application: the core every service gets, followed by the
// options the service chose. Call Run on the result, or Start/Stop in tests.
func New(cfg *config.Config, opts ...fx.Option) *fx.App {
	return fx.New(Core(cfg), fx.Options(opts...))
}

// Core is what every service gets regardless of transport: configuration, the
// logger, the shared policy chain, and the storage manager.
//
// The storage manager is registered here — before any transport — so stores
// connect before traffic is accepted and close only after transports drain.
// With no store options included it does nothing.
//
// New includes Core already; use it directly only when composing fx.New
// yourself, e.g. in tests.
func Core(cfg *config.Config) fx.Option {
	return fx.Module("gothend",
		fx.Supply(cfg),
		fx.Provide(logger.New),
		fx.WithLogger(func(log *zap.Logger) fxevent.Logger {
			return &fxevent.ZapLogger{Logger: log}
		}),

		// The shared, transport-neutral request pipeline. Every policy runs
		// behind REST, GraphQL and gRPC alike.
		fx.Provide(policy.NewChain),
		policy.ProvidePolicy(policy.NewDatetimePolicy),

		storage.Module,
	)
}

// HTTP serves the Echo server on APP_HOST:APP_PORT, with the shared edge stack
// (security headers, CORS, gzip, timeout, rate limit, body limit). Mount API
// groups with router.APIModule.
func HTTP() fx.Option { return httpserver.Module }

// Admin mounts operational endpoints under API_BASE_PATH + API_ADMIN_BASE_PATH:
// /health/livez, /health/readyz and, when API_ADMIN_PPROF_ENABLE=true, pprof.
// Requires HTTP.
func Admin() fx.Option { return admin.Module() }

// GRPC serves gRPC on GRPC_HOST:GRPC_PORT with the standard health service.
// Register feature services with grpcserver.ProvideHandler.
func GRPC() fx.Option { return grpcserver.Module }

// GraphQL mounts a service-provided graphql.ExecutableSchema at
// API_BASE_PATH/graphql. Requires HTTP.
func GraphQL() fx.Option { return graphqlserver.Module() }

// WebSocket serves JSON messages over a socket at API_BASE_PATH + WS_PATH,
// each one through the shared pipeline. Register handlers with
// wsserver.ProvideHandler; inject *wsserver.Hub to push to clients. Add
// wsserver.RedisBroker() (with Redis) to broadcast across replicas.
// Requires HTTP.
func WebSocket() fx.Option { return wsserver.Module() }

// Postgres connects PostgreSQL at startup and adds it to readiness. Inject
// *postgres.PostgreSQL, or repositories via repository.NewPostgres[T].
func Postgres() fx.Option { return postgres.Module() }

// Redis connects Redis at startup and adds it to readiness. Inject *redis.Redis.
func Redis() fx.Option { return redis.Module() }

// Policy registers a request policy constructor. Policies run in registration
// order behind every transport; see package policy.
func Policy(constructor any) fx.Option { return policy.ProvidePolicy(constructor) }

// If includes opts only when cond is true — for transports and stores toggled
// by configuration rather than compiled in or out.
//
//	gothend.If(cfg.GRPC.Enable, gothend.GRPC(), grpcapi.Module())
func If(cond bool, opts ...fx.Option) fx.Option {
	if !cond {
		return fx.Options()
	}
	return fx.Options(opts...)
}
