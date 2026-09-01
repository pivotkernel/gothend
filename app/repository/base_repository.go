package repository

import (
	"context"
	"errors"

	apperror "github.com/pivotkernel/gothend/app/errors"
	"gorm.io/gorm"
)

// Scope narrows a query. It is GORM's own idiom, so any existing scope helper
// drops straight in.
type Scope = func(*gorm.DB) *gorm.DB

// Base is a GORM-backed repository shared by every entity in the service.
//
// Its methods are *generic methods*, new in Go 1.27: the type parameter lives
// on the method rather than the struct. Before 1.27 a generic repository had to
// be declared Base[T], which meant one instantiation — and one fx provider —
// for every entity. Now a single *Base is provided once and serves all of them:
//
//	user, err := repo.FindByID[User](ctx, id)
//	orders, err := repo.List[Order](ctx, WhereEq("status", "open"))
//	total, err := repo.Count[Order](ctx)
//
// One restriction carries over from the spec: interface methods may not declare
// type parameters, so *Base cannot be hidden behind an interface. Depend on it
// concretely, or wrap it in a narrow per-entity port — see example.Repository —
// when you want a fake in tests.
type Base struct {
	db      *gorm.DB        // fixed handle: transactions and tests
	resolve func() *gorm.DB // lazy handle: the container-provided instance
}

// New is the fx constructor.
//
// It takes a resolver rather than a *gorm.DB because the pool is opened in the
// fx start hook, after providers have run — PostgreSQL.Connect replaces its
// embedded handle at that point, so a *gorm.DB captured here would be the
// pre-connect placeholder.
func New(resolve func() *gorm.DB) *Base {
	return &Base{resolve: resolve}
}

// NewWithDB builds a Base around an already-open handle, for tests and for the
// transaction-scoped instances handed to Transaction.
func NewWithDB(db *gorm.DB) *Base {
	return &Base{db: db}
}

func (r *Base) handle() *gorm.DB {
	if r.db != nil {
		return r.db
	}
	return r.resolve()
}

// DB exposes the underlying handle for queries the helpers below do not cover.
// Prefer adding a method here over reaching for this at the call site.
func (r *Base) DB(ctx context.Context) *gorm.DB {
	return r.handle().WithContext(ctx)
}

// Page is one page of results.
type Page[T any] struct {
	Items []*T  `json:"items"`
	Total int64 `json:"total"`
	Page  int   `json:"page"`
	Size  int   `json:"size"`
}

// Create inserts entity.
func (r *Base) Create[T any](ctx context.Context, entity *T) error {
	return wrap(r.handle().WithContext(ctx).Create(entity).Error)
}

// FindByID returns the record with the given primary key, or ErrNotFound.
func (r *Base) FindByID[T any](ctx context.Context, id any) (*T, error) {
	var out T
	if err := r.handle().WithContext(ctx).First(&out, "id = ?", id).Error; err != nil {
		return nil, wrap(err)
	}
	return &out, nil
}

// Find returns the first record matching scopes, or ErrNotFound.
func (r *Base) Find[T any](ctx context.Context, scopes ...Scope) (*T, error) {
	var out T
	if err := r.query(ctx, scopes...).First(&out).Error; err != nil {
		return nil, wrap(err)
	}
	return &out, nil
}

// List returns every record matching scopes.
func (r *Base) List[T any](ctx context.Context, scopes ...Scope) ([]*T, error) {
	var out []*T
	if err := r.query(ctx, scopes...).Find(&out).Error; err != nil {
		return nil, wrap(err)
	}
	return out, nil
}

// Paginate returns one page of records plus the unpaginated total.
// page is 1-based; size is clamped to [1, 100].
func (r *Base) Paginate[T any](ctx context.Context, page, size int, scopes ...Scope) (Page[T], error) {
	page = max(page, 1)
	size = min(max(size, 1), 100)

	total, err := r.Count[T](ctx, scopes...)
	if err != nil {
		return Page[T]{}, err
	}

	var items []*T
	err = r.query(ctx, scopes...).
		Offset((page - 1) * size).
		Limit(size).
		Find(&items).Error
	if err != nil {
		return Page[T]{}, wrap(err)
	}

	return Page[T]{Items: items, Total: total, Page: page, Size: size}, nil
}

// Update persists every field of entity, which must carry its primary key.
func (r *Base) Update[T any](ctx context.Context, entity *T) error {
	return wrap(r.handle().WithContext(ctx).Save(entity).Error)
}

// Delete removes the record with the given primary key.
func (r *Base) Delete[T any](ctx context.Context, id any) error {
	var zero T
	return wrap(r.handle().WithContext(ctx).Delete(&zero, "id = ?", id).Error)
}

// Count returns how many records match scopes.
func (r *Base) Count[T any](ctx context.Context, scopes ...Scope) (int64, error) {
	var n int64
	var zero T
	if err := r.query(ctx, scopes...).Model(&zero).Count(&n).Error; err != nil {
		return 0, wrap(err)
	}
	return n, nil
}

// Exists reports whether any record matches scopes.
func (r *Base) Exists[T any](ctx context.Context, scopes ...Scope) (bool, error) {
	n, err := r.Count[T](ctx, scopes...)
	return n > 0, err
}

// Transaction runs fn inside a database transaction, rolling back on error.
//
// Note this method is *not* generic — a transaction spans entities, so it has
// no single T. It is the counterpart to the methods above: put the type
// parameter on the method only where the method actually needs it.
//
//	err := repo.Transaction(ctx, func(tx *repository.Base) error {
//	    if err := tx.Create[Order](ctx, order); err != nil {
//	        return err
//	    }
//	    return tx.Update[Account](ctx, account)
//	})
func (r *Base) Transaction(ctx context.Context, fn func(tx *Base) error) error {
	return wrap(r.handle().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(NewWithDB(tx))
	}))
}

func (r *Base) query(ctx context.Context, scopes ...Scope) *gorm.DB {
	q := r.handle().WithContext(ctx)
	for _, s := range scopes {
		q = s(q)
	}
	return q
}

// wrap translates GORM sentinels into app errors so handlers can return the
// result directly and get the right status code.
func wrap(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, gorm.ErrRecordNotFound):
		return apperror.ErrNotFound
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return apperror.NewError(apperror.ErrBadRequest,
			apperror.Message("record already exists"))
	default:
		return err
	}
}

// ─── Common scopes ────────────────────────────────────────────────────────────

// WhereEq matches column = value.
func WhereEq(column string, value any) Scope {
	return func(db *gorm.DB) *gorm.DB { return db.Where(column+" = ?", value) }
}

// OrderBy sorts by an expression, e.g. OrderBy("created_at DESC").
func OrderBy(expr string) Scope {
	return func(db *gorm.DB) *gorm.DB { return db.Order(expr) }
}

// Limit caps the number of rows returned.
func Limit(n int) Scope {
	return func(db *gorm.DB) *gorm.DB { return db.Limit(n) }
}

// Preload eager-loads an association.
func Preload(assoc string, args ...any) Scope {
	return func(db *gorm.DB) *gorm.DB { return db.Preload(assoc, args...) }
}
