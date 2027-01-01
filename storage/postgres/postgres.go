// Package postgres is the opt-in PostgreSQL store, exposed through GORM on pgx.
//
//	gothend.New(cfg, gothend.Postgres(), ...)
//
// Repositories resolve the handle at query time through Handle, because the
// connection only opens in the Fx start hook — after constructors have run.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"reflect"
	"strconv"
	"time"

	"github.com/pivotkernel/gothend/config"
	"github.com/pivotkernel/gothend/storage"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Name identifies this store in the storage manager, logs and readiness.
const Name = "postgresql"

var _ storage.Database = (*PostgreSQL)(nil)

type PostgreSQL struct {
	db  *gorm.DB
	log *zap.Logger
	cfg *config.PostgreSQL
}

// New validates the configuration eagerly, so a missing variable fails the
// service at boot with a readable message rather than as a driver error.
func New(cfg *config.Config, log *zap.Logger) (*PostgreSQL, error) {
	if cfg.DB == nil || cfg.DB.PostgreSQL == nil {
		return nil, errors.New("postgres: configuration missing")
	}
	pg := cfg.DB.PostgreSQL
	var missing []string
	for _, required := range []struct{ key, value string }{
		{"POSTGRESQL_DB_HOST", pg.Host},
		{"POSTGRESQL_DB_USER", pg.User},
		{"POSTGRESQL_DB_NAME", pg.Database},
	} {
		if required.value == "" {
			missing = append(missing, required.key)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("postgres: required configuration not set: %v", missing)
	}
	return &PostgreSQL{cfg: pg, log: log.Named("PostgreSQL")}, nil
}

// Module provides *PostgreSQL and registers it with the storage manager.
func Module() fx.Option {
	return fx.Module("postgres",
		fx.Provide(New),
		storage.Provide(func(p *PostgreSQL) storage.Connection {
			return storage.Connection{Name: Name, DB: p}
		}),
	)
}

// Handle returns the live GORM handle, or nil before Connect.
//
// Call it at query time, not at construction time: a value captured in a
// constructor is the pre-connect nil.
func (db *PostgreSQL) Handle() *gorm.DB { return db.db }

// SetHandle installs an already-open handle. Tests use it to substitute
// SQLite or a transaction-scoped database without a running server.
func (db *PostgreSQL) SetHandle(h *gorm.DB) { db.db = h }

func (db *PostgreSQL) Connect(ctx context.Context) error {
	if db.db != nil {
		return nil
	}
	cfg := db.cfg

	// gorm.io/driver/postgres opens through pgx. Staying on pgx matters beyond
	// dropping a dependency: GORM's error translator only recognises
	// *pgconn.PgError, so TranslateError (gorm.ErrDuplicatedKey,
	// gorm.ErrForeignKeyViolated, …) is a silent no-op under any other driver.
	gormdb, err := gorm.Open(postgres.Open(DSN(cfg)), &gorm.Config{
		TranslateError: true,
	})
	if err != nil {
		return err
	}

	sqlDB, err := gormdb.DB()
	if err != nil {
		return err
	}
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetConnMaxLifetime(time.Second * time.Duration(cfg.MaxLifetimeConns))

	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return err
	}

	db.db = gormdb
	return nil
}

// DSN renders the connection settings as a postgres:// URL.
//
// A URL rather than a key=value string so credentials are escaped: a password
// containing a space, quote, '@' or '/' would otherwise break or silently
// truncate the DSN.
func DSN(cfg *config.PostgreSQL) string {
	u := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(cfg.User, cfg.Password),
		Host:   net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
		Path:   "/" + cfg.Database,
	}
	if cfg.SSLMode != "" {
		u.RawQuery = url.Values{"sslmode": {cfg.SSLMode}}.Encode()
	}
	return u.String()
}

func (db *PostgreSQL) Ping(ctx context.Context) error {
	if db.db == nil {
		return errors.New("postgresql is not connected")
	}
	sqlDB, err := db.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}

func (db *PostgreSQL) Close() error {
	if db.db == nil {
		return nil
	}
	sqlDB, err := db.db.DB()
	if err != nil {
		return err
	}
	err = sqlDB.Close()
	db.db = nil
	db.log.Info("PostgreSQL connection closed")
	return err
}

// Seeder populates a table once, when it is empty.
type Seeder interface {
	Name() string
	Count(ctx context.Context, conn *gorm.DB) (int, error)
	Seed(ctx context.Context, conn *gorm.DB) error
}

// SeedModels runs each seeder whose table is still empty. Failures are logged
// and skipped so one bad seeder does not block the rest.
func (db *PostgreSQL) SeedModels(ctx context.Context, seeder ...Seeder) {
	for _, v := range seeder {
		seedType := reflect.TypeOf(v).Elem().Name()
		seedlog := db.log.With(
			zap.String("seeder", seedType),
			zap.String("name", v.Name()),
		)

		count, err := v.Count(ctx, db.db)
		if err != nil {
			seedlog.Error("failed to count seed data", zap.Error(err))
			continue
		}

		if count > 0 {
			seedlog.Info("skip seeding data, already seeded", zap.Int("count", count))
			continue
		}

		if err := v.Seed(ctx, db.db); err != nil {
			seedlog.Error("failed to seed data", zap.Error(err))
			continue
		}

		seedlog.Info("seeding data completed")
	}
}
