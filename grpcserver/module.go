package grpcserver

import (
	"github.com/pivotkernel/gothend/grpcserver/grpcmw"
	"go.uber.org/fx"
)

var Module = fx.Module("grpc",
	// The gRPC end of the shared pipeline, plus the gRPC-only transport limits.
	fx.Provide(grpcmw.NewInterceptor),

	fx.Provide(NewServer),
	fx.Invoke(func(s *Server) { s.SetupLifecycle() }),
)
