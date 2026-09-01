package server

import (
	"github.com/pivotkernel/gothend/internal/server/http"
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

	// Define http server
	http.Module,
)
