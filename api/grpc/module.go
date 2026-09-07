package grpc

import (
	"github.com/pivotkernel/gothend/api/grpc/greeter"
	"github.com/pivotkernel/gothend/api/grpc/todo"
	appgrpc "github.com/pivotkernel/gothend/app/grpc"
	"go.uber.org/fx"
)

var Module = fx.Module("grpc-api", appgrpc.ProvideHandler(greeter.NewHandler), appgrpc.ProvideHandler(todo.NewHandler))
