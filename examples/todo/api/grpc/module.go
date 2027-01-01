package grpc

import (
	"github.com/pivotkernel/gothend/examples/todo/api/grpc/greeter"
	"github.com/pivotkernel/gothend/examples/todo/api/grpc/todo"
	"github.com/pivotkernel/gothend/grpcserver"
	"go.uber.org/fx"
	// #inject:moduleImport (do not remove this comment, it is used by the code generator)
)

func Module() fx.Option {
	return fx.Module("grpc-api",
		grpcserver.ProvideHandler(greeter.NewHandler),
		grpcserver.ProvideHandler(todo.NewHandler),
		// #inject:module (do not remove this comment, it is used by the code generator)
	)
}
