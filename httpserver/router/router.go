package router

import (
	"context"

	"go.uber.org/fx"
)

var _ interface{ AppRouter } = (*Router)(nil)

type Router struct {
	modules []AppRouter
}

type RouterParams struct {
	fx.In
	Modules []AppRouter `group:"modules"`
}

func NewRouter(p RouterParams) *Router {
	return &Router{
		modules: p.Modules,
	}
}

func (r *Router) Register(ctx context.Context) {
	for _, r := range r.modules {
		r.Register(ctx)
	}
}

// WithRouter returns the passed modules unchanged.
// It is a convenience for fx.Options() to collect multiple module-router constructors
// into a single fx.Option, e.g.:
//
//	fx.Options(
//		router.WithRouter(
//			v1.NewRouter,
//			v2.NewRouter,
//		),
//	)
func WithRouter(modules ...fx.Option) []fx.Option {
	return modules
}

// AddRouter registers the given module-router constructor as an AppRouter
// in the TagModule group, where the top-level NewRouter can collect it.
func AddRouter(r any) fx.Option {
	return fx.Provide(
		fx.Annotate(r,
			// expose as router.AppRouter so NewRouter can call Register on it
			fx.As(new(AppRouter)),

			// tag into the same group the top-level RouterParam collects from
			fx.ResultTags(TagModule),
		),
	)
}
