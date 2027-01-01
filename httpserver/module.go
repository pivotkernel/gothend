package httpserver

import (
	"github.com/pivotkernel/gothend/httpserver/echomw"
	"github.com/pivotkernel/gothend/httpserver/router"
	"go.uber.org/fx"
)

var Module = fx.Module("http",
	fx.Provide(NewEcho),

	// The HTTP end of the shared pipeline, plus the HTTP-only edge stack.
	fx.Provide(echomw.NewMiddleware),

	fx.Provide(router.NewRouter, NewServer),
	fx.Invoke(func(s *Server) {
		s.SetupLifecycle()
	}),
)
