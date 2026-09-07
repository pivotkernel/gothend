package service

import "go.uber.org/fx"

// NewModule registers application services once, shared by every transport.
func NewModule() fx.Option {
	return fx.Module("service-module", fx.Provide(NewTodoService))
}
