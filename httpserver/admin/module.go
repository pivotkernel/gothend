package admin

import (
	"github.com/pivotkernel/gothend/httpserver/admin/debug"
	"github.com/pivotkernel/gothend/httpserver/admin/health"
	"github.com/pivotkernel/gothend/httpserver/router"
	"go.uber.org/fx"
	// #inject:moduleImport (do not remove this comment, it is used by the code generator)
)

func Module() fx.Option {
	return fx.Module("admin-module",
		// Handlers, tagged into the admin-handler group.
		router.ProvideAdminHandler(health.NewHandler),
		router.ProvideAdminHandler(debug.NewHandler),

		router.AddRouter(NewRouter),
		// #inject:module (do not remove this comment, it is used by the code generator)
	)
}
