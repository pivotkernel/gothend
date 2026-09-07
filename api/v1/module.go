package v1

import (
	"github.com/pivotkernel/gothend/api/v1/example"
	"github.com/pivotkernel/gothend/api/v1/todo"
	"github.com/pivotkernel/gothend/app/router"
	"go.uber.org/fx"
)

// Module is the /api/v1 surface.
//
// Adding a resource takes two lines: provide whatever it depends on, then
// register its Registrar with router.ProvideV1Handler.
func Module() fx.Option {
	return fx.Module("v1-module",
		// Dependencies of the v1 handlers.
		// fx.As binds the concrete *example.MemoryRepository to example.Repository,
		// so swapping in a database-backed store is a one-line change here.
		fx.Provide(
			fx.Annotate(
				example.NewMemoryRepository,
				fx.As(new(example.Repository)),
			),
		),

		// Handlers tagged into the v1-handler group.
		router.ProvideV1Handler(example.NewHandler),
		router.ProvideV1Handler(todo.NewHandler),

		// Aggregate all AppHandler into a single ModuleRouter mounted at /api/v1.
		router.AddRouter(NewRouter),
	)
}
