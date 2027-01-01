package repository

import "github.com/pivotkernel/gothend/storage/postgres"

// NewPostgres provides the PostgreSQL-backed repository for one entity.
//
// BaseRepository is generic in its entity — the type parameter is on the
// struct, not on the methods — so each model is registered on its own line:
//
//	fx.Provide(
//	    repository.NewPostgres[model.User],
//	    repository.NewPostgres[model.Order],
//	)
//
// and injected as the instantiated interface:
//
//	func NewUserService(users repository.IBaseRepository[model.User]) *UserService
//
// The handle is resolved when a query runs, after the Fx start hook has
// connected PostgreSQL. Requires gothend.Postgres().
func NewPostgres[T any](pg *postgres.PostgreSQL) IBaseRepository[T] {
	return NewBaseRepositoryWithResolver[T](pg.Handle)
}
