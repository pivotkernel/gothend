package http

import (
	"github.com/pivotkernel/gothend/app/router"
	httpecho "github.com/pivotkernel/gothend/internal/server/http/echo"
	"go.uber.org/fx"
)

var Module = fx.Module("http",
	fx.Provide(httpecho.New),

	fx.Provide(router.NewRouter, NewServer),
	fx.Invoke(func(s *Server) {
		s.SetupLifecycle()
	}),
)
