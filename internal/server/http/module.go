package http

import (
	"github.com/pivotkernel/gothend/app/middleware/echomw"
	"github.com/pivotkernel/gothend/app/router"
	httpecho "github.com/pivotkernel/gothend/internal/server/http/echo"
	"go.uber.org/fx"
)

var Module = fx.Module("http",
	fx.Provide(httpecho.New),

	// The HTTP end of the shared pipeline, plus the HTTP-only edge stack.
	fx.Provide(echomw.NewMiddleware),

	fx.Provide(router.NewRouter, NewServer),
	fx.Invoke(func(s *Server) {
		s.SetupLifecycle()
	}),
)
