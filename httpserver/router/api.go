package router

import (
	"context"

	"github.com/labstack/echo/v5"
	"github.com/pivotkernel/gothend/config"
	"go.uber.org/fx"
)

// APIModule declares an HTTP API surface mounted at
// cfg.API.BasePath + basePath, and collects every handler registered into it
// with ProvideFor(name, ...).
//
//	func Module() fx.Option {
//	    return router.APIModule("v1", "/v1",
//	        fx.Provide(NewInvoiceService),
//	        router.ProvideFor("v1", invoices.NewHandler),
//	    )
//	}
//
// Versioning is just a second module: APIModule("v2", "/v2", ...). Each keeps
// its own handler group, so the two never mix.
func APIModule(name, basePath string, opts ...fx.Option) fx.Option {
	return fx.Module(name+"-api", append(opts,
		fx.Provide(fx.Annotate(
			func(app *echo.Echo, cfg *config.Config, handlers []AppHandler) *apiRouter {
				return &apiRouter{app: app, cfg: cfg, base: basePath, handlers: handlers}
			},
			fx.ParamTags(``, ``, HandlerTag(name)),
			fx.As(new(AppRouter)),
			fx.ResultTags(TagModule),
		)),
	)...)
}

type apiRouter struct {
	app      *echo.Echo
	cfg      *config.Config
	base     string
	handlers []AppHandler
}

func (r *apiRouter) Register(_ context.Context) {
	if err := RegisterEcho(r.app.Group(r.cfg.API.BasePath+r.base), r.handlers); err != nil {
		panic(err)
	}
}
