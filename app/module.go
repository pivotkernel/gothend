package app

import (
	"github.com/pivotkernel/gothend/app/middleware"
	"github.com/pivotkernel/gothend/app/repository"
	"github.com/pivotkernel/gothend/app/service"
	"github.com/pivotkernel/gothend/platform/manager"
	"go.uber.org/fx"
	"gorm.io/gorm"
)

var Module = fx.Module("app-module",
	fx.Provide(middleware.NewMiddleware),
	fx.Provide(NewBaseRepository),

	// Service layer — wired in empty so adding a service is a one-line change
	// in app/service/module.go alone.
	service.Module,
)

// NewBaseRepository provides the shared generic repository.
//
// Because repository.Base uses Go 1.27 generic methods rather than a generic
// struct, one instance serves every entity — there is no per-model provider to
// add as the service grows.
func NewBaseRepository(m *manager.DBManager) *repository.Base {
	return repository.New(func() *gorm.DB { return m.Postgres() })
}
