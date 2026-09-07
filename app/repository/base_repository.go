package repository

import (
	"context"
	"errors"

	"github.com/pivotkernel/gothend/app/repository/dbtx"
	gormquery "github.com/pivotkernel/gothend/pkg/gorm/query"
	"gorm.io/gorm"
)

type IBaseRepository[T any] interface {
	// Single fetch options
	Create(ctx context.Context, record *T) (*T, error)
	GetById(ctx context.Context, id uint, opts ...gormquery.Option) (*T, error)
	GetOne(ctx context.Context, opts ...gormquery.Option) (*T, error)
	GetOneTo(ctx context.Context, result interface{}, opts ...gormquery.Option) error
	GetOneOrCreate(ctx context.Context, record *T, options ...gormquery.Option) (isNew bool, resource *T, err error)
	Update(ctx context.Context, record *T, opts ...gormquery.Option) (*T, error)
	UpdateById(ctx context.Context, id uint, record *T, opts ...gormquery.Option) (*T, error)
	CreateOrUpdate(ctx context.Context, record *T, opts ...gormquery.Option) (*T, error)

	// Multiple fetch options
	CreateMany(ctx context.Context, record []T) ([]T, error)
	GetMany(ctx context.Context, opts ...gormquery.Option) ([]T, error)
	GetManyAndCount(ctx context.Context, result interface{}, totalCount *int64, opts ...gormquery.Option) error
	GetManyTo(ctx context.Context, result interface{}, opts ...gormquery.Option) error
	BuldUpdate(ctx context.Context, updates []T, opts ...gormquery.Option) error

	// GetOrCreate & Updates & Delete
	// GetOrCreate(ctx context.Context, record *T) error
	DeleteById(ctx context.Context, id uint, opts ...gormquery.Option) error

	// Count
	Count(ctx context.Context, opts ...gormquery.Option) (int64, error)

	// transaction
	WithTx(tx *gorm.DB) IBaseRepository[T]
	// Tx(ctx context.Context, fn func(r IBaseRepository[T]) error) error
	UseTxIfExist(ctx context.Context) IBaseRepository[T]
}

type BaseRepository[T any] struct {
	db      *gorm.DB
	resolve func() *gorm.DB
	model   *T
}

func NewBaseRepository[T any](db *gorm.DB) IBaseRepository[T] {
	var model T
	return &BaseRepository[T]{db: db, model: &model}
}

// NewBaseRepositoryWithResolver resolves the connected handle at query time.
func NewBaseRepositoryWithResolver[T any](resolve func() *gorm.DB) IBaseRepository[T] {
	return &BaseRepository[T]{resolve: resolve, model: new(T)}
}

func (r *BaseRepository[T]) database() *gorm.DB {
	if r.resolve != nil {
		return r.resolve()
	}
	return r.db
}

func applyOptions(q *gorm.DB, options []gormquery.Option) *gorm.DB {
	for _, opt := range options {
		q = opt(q)
	}
	return q
}

func (r *BaseRepository[T]) WithTx(tx *gorm.DB) IBaseRepository[T] {
	return &BaseRepository[T]{db: tx, model: r.model}
}

func (r *BaseRepository[T]) Tx(ctx context.Context, fn func(IBaseRepository[T]) error) error {
	return r.database().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(r.WithTx(tx))
	})
}

func (r *BaseRepository[T]) UseTxIfExist(ctx context.Context) IBaseRepository[T] {
	tx := dbtx.GetTxFromCtx(ctx)
	if tx == nil {
		return r
	}

	return r.WithTx(tx)
}

func (r *BaseRepository[T]) GetById(ctx context.Context, id uint, opts ...gormquery.Option) (*T, error) {
	var resource T
	gormq := r.database().WithContext(ctx).Model(r.model).Where("id = ?", id)
	gormq = applyOptions(gormq, opts)
	if err := gormq.First(&resource).Error; err != nil {
		return nil, err
	}
	return &resource, nil
}

func (r *BaseRepository[T]) GetMany(ctx context.Context, opts ...gormquery.Option) ([]T, error) {
	var resources []T
	gormq := r.database().WithContext(ctx).Model(r.model)
	gormq = applyOptions(gormq, opts)
	if err := gormq.Find(&resources).Error; err != nil {
		return nil, err
	}
	return resources, nil
}

func (r *BaseRepository[T]) GetManyTo(ctx context.Context, result interface{}, opts ...gormquery.Option) error {
	gormq := r.database().WithContext(ctx).Model(r.model)
	gormq = applyOptions(gormq, opts)
	return gormq.Find(result).Error
}

func (r *BaseRepository[T]) GetOneOrCreate(ctx context.Context, record *T, opts ...gormquery.Option) (isNew bool, resource *T, err error) {
	resource, err = r.GetOne(ctx, gormquery.WithMulti(opts...))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			resource, err = r.Create(ctx, record)
			if err != nil {
				return false, nil, err
			}

			return true, resource, nil
		}
	}

	return false, resource, err
}

func (r *BaseRepository[T]) Create(ctx context.Context, record *T) (*T, error) {
	err := r.database().WithContext(ctx).Create(record).Error
	if err != nil {
		return nil, err
	}
	return record, nil
}

func (r *BaseRepository[T]) CreateMany(ctx context.Context, records []T) ([]T, error) {
	err := r.database().WithContext(ctx).Create(&records).Error
	if err != nil {
		return nil, err
	}

	return records, nil
}

func (r *BaseRepository[T]) UpdateById(ctx context.Context, id uint, record *T, opts ...gormquery.Option) (*T, error) {
	gormq := r.database().WithContext(ctx).Model(record).Where("id = ?", id)
	gormq = applyOptions(gormq, opts)
	if err := gormq.Updates(record).Error; err != nil {
		return nil, err
	}
	return record, nil
}

func (r *BaseRepository[T]) Update(ctx context.Context, record *T, opts ...gormquery.Option) (*T, error) {
	gormq := r.database().WithContext(ctx).Model(record)
	gormq = applyOptions(gormq, opts)
	if err := gormq.Updates(record).Error; err != nil {
		return nil, err
	}
	return record, nil
}

func (r *BaseRepository[T]) CreateOrUpdate(ctx context.Context, record *T, opts ...gormquery.Option) (*T, error) {
	_, err := r.GetOne(ctx, gormquery.WithMulti(opts...))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return r.Create(ctx, record)
		}
		return nil, err
	}

	return r.Update(ctx, record, opts...)
}

// BuldUpdate applies one Updates per record inside a single transaction, so
// either every row lands or none does. Each record is matched by its own
// primary key — Updates skips zero fields, as everywhere else — and any extra
// options narrow each statement further.
func (r *BaseRepository[T]) BuldUpdate(ctx context.Context, updates []T, params ...gormquery.Option) error {
	if len(updates) == 0 {
		return nil
	}

	return r.database().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for i := range updates {
			gormq := applyOptions(tx.Model(&updates[i]), params)
			if err := gormq.Updates(&updates[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteById will soft delete the record, If you want to hard delete, use WithHardDelete option
// Example: DeleteById(ctx, id, &model.User{}, WithHardDelete())
func (r *BaseRepository[T]) DeleteById(ctx context.Context, id uint, opts ...gormquery.Option) error {
	gormq := r.database().WithContext(ctx).Model(r.model).Where("id = ?", id)
	gormq = applyOptions(gormq, opts)
	return gormq.Delete(id).Error
}

func (r *BaseRepository[T]) GetOne(ctx context.Context, opts ...gormquery.Option) (*T, error) {
	var resource T
	gormq := r.database().WithContext(ctx).Model(r.model)
	gormq = applyOptions(gormq, opts)
	if err := gormq.First(&resource).Error; err != nil {
		return nil, err
	}

	return &resource, nil
}

func (r *BaseRepository[T]) GetOneTo(ctx context.Context, result interface{}, opts ...gormquery.Option) error {
	gormq := r.database().WithContext(ctx).Model(r.model)
	gormq = applyOptions(gormq, opts)
	if err := gormq.First(&result).Error; err != nil {
		return err
	}

	return nil
}

func (r *BaseRepository[T]) Count(ctx context.Context, opts ...gormquery.Option) (int64, error) {
	var total int64
	gormq := r.database().WithContext(ctx).Model(r.model)
	gormq = applyOptions(gormq, opts)
	if err := gormq.Count(&total).Error; err != nil {
		return 0, err
	}
	return total, nil
}

func (r *BaseRepository[T]) GetManyAndCount(ctx context.Context, result interface{}, totalCount *int64, opts ...gormquery.Option) error {
	isGetManyOnly := result != nil
	isGetCountOnly := totalCount != nil
	isGetManyOnlyAndCount := result != nil && totalCount != nil

	if isGetManyOnlyAndCount {
		return r.GetManyTo(ctx, result, gormquery.WithMulti(opts...), gormquery.WithCount(totalCount, gormquery.WithModel(r.model)))
	}

	if isGetCountOnly {
		total, err := r.Count(ctx, gormquery.WithMulti(opts...), gormquery.WithoutLimitAndOffset())
		if err != nil {
			return err
		}
		*totalCount = total
		return nil
	}

	if isGetManyOnly {
		return r.GetManyTo(ctx, result, gormquery.WithModel(r.model), gormquery.WithMulti(opts...))
	}

	return errors.New("unsupport operation resp or count must not be nil")
}
