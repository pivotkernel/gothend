package admin

import (
	"github.com/pivotkernel/gothend/api/admin/debug"
	"github.com/pivotkernel/gothend/api/admin/health"
	"github.com/pivotkernel/gothend/app/router"
	"go.uber.org/fx"
)

func Module() fx.Option {
	return fx.Module("admin-module",
		// Handlers, tagged into the admin-handler group.
		router.ProvideAdminHandler(health.NewHandler),
		router.ProvideAdminHandler(debug.NewHandler),

		router.AddRouter(NewRouter),
	)
}
