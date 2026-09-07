package database

import (
	"context"
	"database/sql"
	"fmt"

	"reflect"
	"time"

	_ "github.com/lib/pq" // driver registration
	"github.com/pivotkernel/gothend/internal/config"

	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var _ Database = (*PostgreSQL)(nil)

type PostgreSQL struct {
	*gorm.DB

	log *zap.Logger
	cfg *config.Config
}

func NewPostgreSQL(cfg *config.Config, log *zap.Logger) (*PostgreSQL, error) {
	return &PostgreSQL{
		cfg: cfg,
		log: log.Named("PostgreSQL"),
		DB:  nil,
	}, nil
}

// Connect creates a new database connection
func (db *PostgreSQL) Connect() error {
	if db.DB != nil {
		return nil
	}
	cfg := db.cfg.DB.PostgreSQL

	dsn := fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		cfg.Host,
		cfg.Port,
		cfg.User,
		cfg.Password,
		cfg.Database,
		cfg.SSLMode,
	)
	drv, err := sql.Open("postgres", dsn)
	if err != nil {
		return err
	}

	gormdb, err := gorm.Open(postgres.New(postgres.Config{
		Conn: drv,
	}), &gorm.Config{
		TranslateError: true,
	})
	if err != nil {
		_ = drv.Close()
		return err
	}

	postgresql, err := gormdb.DB()
	if err != nil {
		_ = drv.Close()
		return err
	}

	postgresql.SetMaxIdleConns(cfg.MaxIdleConns)
	postgresql.SetMaxOpenConns(cfg.MaxOpenConns)
	postgresql.SetConnMaxLifetime(time.Second * time.Duration(cfg.MaxLifetimeConns))
	db.DB = gormdb

	return nil
}

func (db *PostgreSQL) Ping(ctx context.Context) error {
	if db.DB == nil {
		return fmt.Errorf("postgresql is not connected")
	}
	sqlDB, err := db.DB.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}

func (db *PostgreSQL) Close() error {
	defer db.log.Info("PostgreSQL connection closed")

	if db.DB == nil {
		return nil
	}

	sqlDB, err := db.DB.DB()
	if err != nil {
		return err
	}
	err = sqlDB.Close()
	db.DB = nil
	return err
}

func (db *PostgreSQL) SeedModels(ctx context.Context, seeder ...Seeder) {
	// if !db.cfg.Seed.Enable {
	// 	return
	// }

	for _, v := range seeder {
		seedType := reflect.TypeOf(v).Elem().Name()
		seedlog := db.log.With(
			zap.String("seeder", seedType),
			zap.String("name", v.Name()),
		)

		count, err := v.Count(ctx, db.DB)
		if err != nil {
			seedlog.Error("failed to count seed data", zap.Error(err))
			continue
		}

		if count > 0 {
			seedlog.Info("skip seeding data, already seeded", zap.Int("count", count))
			continue
		}

		if err := v.Seed(ctx, db.DB); err != nil {
			seedlog.Error("failed to seed data", zap.Error(err))
			continue
		}

		seedlog.Info("seeding data completed")
	}
}
