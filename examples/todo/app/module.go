package app

import (
	"github.com/pivotkernel/gothend/examples/todo/app/service"
	"go.uber.org/fx"
	// #inject:moduleImport (do not remove this comment, it is used by the code generator)
)

// Module holds the service's transport-independent application code. Every
// API surface — REST, gRPC, GraphQL — injects from here, so a rule lives in
// exactly one place.
func Module() fx.Option {
	return fx.Module("app",
		service.Module(),
		// #inject:module (do not remove this comment, it is used by the code generator)
	)
}
