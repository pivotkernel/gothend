package v1

import (
	"github.com/pivotkernel/gothend/examples/todo/api/v1/example"
	"github.com/pivotkernel/gothend/examples/todo/api/v1/todo"
	"github.com/pivotkernel/gothend/httpserver/router"
	"go.uber.org/fx"
	// #inject:moduleImport (do not remove this comment, it is used by the code generator)
)

// Module is the /api/v1 surface.
//
// Adding a resource takes two lines: provide whatever it depends on, then
// register its handler with router.ProvideFor("v1", ...).
func Module() fx.Option {
	return router.APIModule("v1", "/v1",
		// fx.As binds the concrete *example.MemoryRepository to example.Repository,
		// so swapping in a database-backed store is a one-line change here.
		fx.Provide(
			fx.Annotate(
				example.NewMemoryRepository,
				fx.As(new(example.Repository)),
			),
		),

		router.ProvideFor("v1", example.NewHandler),
		router.ProvideFor("v1", todo.NewHandler),
		// #inject:module (do not remove this comment, it is used by the code generator)
	)
}
