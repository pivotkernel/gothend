package router

import (
	"go.uber.org/fx"
)

var _ interface{ ModuleRouter } = (*Router)(nil)

type Router struct {
	modules []ModuleRouter
}

func NewRouter(modules []ModuleRouter) *Router {
	return &Router{
		modules: modules,
	}
}

func (r *Router) Register(args ...any) {
	for _, r := range r.modules {
		r.Register(args...)
	}
}

func WithRouter(modules ...fx.Option) []fx.Option {
	app := append(modules, fx.Provide(
		// register as *Router
		fx.Annotate(NewRouter,
			// take group params from container => []ModuleRouter -> NewRouter
			fx.ParamTags(TagModule),
		),
	))

	return app
}
