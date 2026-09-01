package admin

import (
	"github.com/pivotkernel/gothend/app/router"
	"github.com/pivotkernel/gothend/internal/config"

	"github.com/labstack/echo/v5"
)

type Router struct {
	handlers []router.Registrar
}

func NewRouter(handlers []router.Registrar) *Router {
	return &Router{handlers}
}

func (r *Router) Register(args ...any) {
	base := args[0].(*echo.Group)
	cfg := args[1].(*config.Config)

	api := base.Group(cfg.API.Admin.BasePath)
	if err := router.RegisterEcho(api, r.handlers); err != nil {
		panic(err)
	}
}
