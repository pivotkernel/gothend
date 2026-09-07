package app

import (
	"github.com/pivotkernel/gothend/app/middleware"
	"github.com/pivotkernel/gothend/app/repository"
	"github.com/pivotkernel/gothend/app/service"
	"github.com/pivotkernel/gothend/platform/manager"
	"go.uber.org/fx"
)

func NewModule() fx.Option {
	return fx.Module("app-module",
		// The shared, transport-neutral request pipeline. Every policy
		// registered here runs behind REST, GraphQL and gRPC alike; the
		// per-transport adapters that invoke it are provided by their own
		// server modules (internal/server/http, internal/server/grpc).
		fx.Provide(middleware.NewChain),
		middleware.ProvidePolicy(middleware.NewDatetimePolicy),

		// Repositories are registered per entity — see NewRepository.
		//
		//	fx.Provide(NewRepository[model.User]),

		// Shared application services are registered once for REST, GraphQL, and gRPC.
		service.Module(),
	)
}

// NewRepository provides the repository for one entity.
//
// repository.BaseRepository is generic in its entity — the type parameter is on
// the struct, not on the methods — so the parameter is fixed at registration
// and every model needs its own line:
//
//	fx.Provide(
//	    NewRepository[model.User],
//	    NewRepository[model.Order],
//	)
//
// Injection then asks for the instantiated interface:
//
//	func NewUserService(users repository.IBaseRepository[model.User]) *UserService
//
// The connected handle is resolved when a query runs, after Fx startup.
func NewRepository[T any](m *manager.DBManager) repository.IBaseRepository[T] {
	return repository.NewBaseRepositoryWithResolver[T](m.Postgres)
}
