package admin

import (
	"context"

	"github.com/pivotkernel/gothend/app/router"
	"github.com/pivotkernel/gothend/internal/config"
	"go.uber.org/fx"

	"github.com/labstack/echo/v5"
)

// Ensure *Router satisfies router.AppRouter at compile time.
var _ router.AppRouter = (*Router)(nil)

// RouterParam collects all admin handlers from the fx container.
type RouterParam struct {
	fx.In
	App *echo.Echo
	Cfg *config.Config

	Handlers []router.AppHandler `group:"admin-handler"`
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

// Register mounts handlers during HTTP startup. Registration is synchronous
// and does not retain the startup context after routes have been mounted.
func (r *Router) Register(_ context.Context) {
	// Full mount base: /api/admin  (API.BasePath + Admin.BasePath)
	fullBase := r.cfg.API.BasePath + r.cfg.API.Admin.BasePath

	// Mount all admin handlers under /api/admin
	api := r.app.Group(fullBase)
	if err := router.RegisterEcho(api, r.handlers); err != nil {
		panic(err)
	}
}
