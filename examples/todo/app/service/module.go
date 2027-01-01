package service

import "go.uber.org/fx"

// Module registers application services once, shared by every transport.
func Module() fx.Option {
	return fx.Module("service-module", fx.Provide(NewTodoService))
}
