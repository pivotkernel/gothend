package v1

import (
	"context"

	"github.com/pivotkernel/gothend/app/router"
	"github.com/pivotkernel/gothend/internal/config"
	"go.uber.org/fx"

	"github.com/labstack/echo/v5"
)

// Ensure *Router satisfies router.AppRouter at compile time.
var _ router.AppRouter = (*Router)(nil)

// RouterParam collects all v1 handlers from the fx container.
type RouterParam struct {
	fx.In
	App *echo.Echo
	Cfg *config.Config

	Handlers []router.AppHandler `group:"v1-handler"`
}

type Router struct {
	app      *echo.Echo
	cfg      *config.Config
	handlers []router.AppHandler
}

func NewRouter(p RouterParam) *Router {
	return &Router{
		app:      p.App,
		cfg:      p.Cfg,
		handlers: p.Handlers,
	}
}

func (r *Router) Register(_ context.Context) {
	// Full mount base: /api/v1  (API.BasePath + V1.BasePath)
	fullBase := r.cfg.API.BasePath + r.cfg.API.V1.BasePath

	// Mount all v1 handlers under /api/v1
	api := r.app.Group(fullBase)
	if err := router.RegisterEcho(api, r.handlers); err != nil {
		panic(err)
	}
}
