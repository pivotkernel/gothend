package admin

import (
	"github.com/pivotkernel/gothend/api/admin/debug"
	"github.com/pivotkernel/gothend/api/admin/health"
	"github.com/pivotkernel/gothend/app/router"
	"go.uber.org/fx"
)

var Module = fx.Module("admin-module",
	// Handlers, tagged into the admin-handler group.
	router.ProvideAdminHandler(health.NewHandler),
	router.ProvideAdminHandler(debug.NewHandler),

	fx.Provide(
		fx.Annotate(NewRouter,
			// convert type *Router => router.ModuleRouter
			fx.As(new(router.ModuleRouter)),

			// take group params from container => []handler.Registrar -> NewRouter
			fx.ParamTags(router.TagAdminHandler),

			// register to container as member of module group
			fx.ResultTags(router.TagModule),
		),
	),
)
