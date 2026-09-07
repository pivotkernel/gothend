package server

import (
	"github.com/pivotkernel/gothend/internal/server/grpc"
	"github.com/pivotkernel/gothend/internal/server/http"
	"github.com/pivotkernel/gothend/platform/manager"
	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"
	"go.uber.org/zap"
)

var Module = fx.Module("server",
	// Define logger
	fx.Provide(NewLogger),

	// Set fxevent logger with custom logger
	fx.WithLogger(func(logger *zap.Logger) fxevent.Logger {
		return &fxevent.ZapLogger{Logger: logger}
	}),

	// Storage starts before transports and closes after they drain.
	manager.Module,

	// Define http server
	http.Module,
	grpc.Module,
)
