package http

import (
	httpecho "github.com/pivotkernel/gothend/internal/server/http/echo"
	"github.com/pivotkernel/gothend/platform/manager"
	"go.uber.org/fx"
)

var Module = fx.Module("http",
	fx.Provide(httpecho.New),

	// Database manager
	fx.Provide(manager.NewDBManager),

	fx.Provide(NewServer),
	fx.Invoke(func(s *Server) {
		s.SetupLifecycle()
	}),
)
