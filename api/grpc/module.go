package grpc

import (
	"github.com/pivotkernel/gothend/api/grpc/greeter"
	appgrpc "github.com/pivotkernel/gothend/app/grpc"
	"go.uber.org/fx"
)

var Module = fx.Module("grpc-api", appgrpc.ProvideHandler(greeter.NewHandler))
