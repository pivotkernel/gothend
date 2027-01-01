package grpcserver

import (
	"go.uber.org/fx"
	"google.golang.org/grpc"
)

// Handler registers a feature's generated protobuf service with the transport.
type Handler interface {
	Register(grpc.ServiceRegistrar)
}

const TagHandler = `group:"grpc-handlers"`

// ProvideHandler follows the HTTP handler convention for Fx registration.
func ProvideHandler(constructor any) fx.Option {
	return fx.Provide(fx.Annotate(constructor, fx.As(new(Handler)), fx.ResultTags(TagHandler)))
}
