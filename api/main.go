package api

import (
	"github.com/pivotkernel/gothend/api/admin"
	v1 "github.com/pivotkernel/gothend/api/v1"
	"github.com/pivotkernel/gothend/app"
	"github.com/pivotkernel/gothend/app/router"
	"github.com/pivotkernel/gothend/internal/config"
)

var cfg = config.New()

func Run() {
	modules := router.WithRouter()

	if cfg.API.Admin.Enable {
		modules = append(modules, admin.Module)
	}

	if cfg.API.V1.Enable {
		modules = append(modules, v1.Module)
	}

	app.PrintMemUsage()
	app.New(cfg, modules...).Run()
}
