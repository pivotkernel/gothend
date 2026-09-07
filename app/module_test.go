package app

import (
	"context"
	"errors"
	"testing"

	"github.com/pivotkernel/gothend/app/repository"
	"github.com/pivotkernel/gothend/app/repository/dbtx"
	"github.com/pivotkernel/gothend/internal/config"
	"github.com/pivotkernel/gothend/platform/database"
	"github.com/pivotkernel/gothend/platform/manager"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"
	"go.uber.org/zap"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type lifecycleRecord struct {
	ID   uint `gorm:"primaryKey"`
	Name string
}

func TestNewRepositoryResolvesHandleAfterFxStart(t *testing.T) {
	ctx := context.Background()
	var repo repository.IBaseRepository[lifecycleRecord]
	var pg *database.PostgreSQL

	app := fxtest.New(t,
		fx.Provide(func() (*manager.DBManager, error) {
			return manager.NewDBManager(&config.Config{}, zap.NewNop())
		}),
		fx.Provide(NewRepository[lifecycleRecord]),
		fx.Invoke(func(lc fx.Lifecycle, m *manager.DBManager) {
			conn, err := m.Get(m.GetPostgreSQLConnName())
			if err != nil {
				t.Fatal(err)
			}
			pg = conn.(*database.PostgreSQL)
			lc.Append(fx.Hook{
				OnStart: func(context.Context) error {
					// Simulate PostgreSQL.Connect replacing its embedded handle.
					// SQLite keeps this lifecycle regression independent of services.
					db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
					if err != nil {
						return err
					}
					sqlDB, err := db.DB()
					if err != nil {
						return err
					}
					t.Cleanup(func() { _ = sqlDB.Close() })
					if err := db.AutoMigrate(&lifecycleRecord{}); err != nil {
						return err
					}
					pg.DB = db
					return nil
				},
			})
		}),
		fx.Populate(&repo),
	)
	if repo == nil || pg == nil || pg.DB != nil {
		t.Fatal("expected repository construction before PostgreSQL connects")
	}
	app.RequireStart()
	t.Cleanup(func() { app.RequireStop() })

	created, err := repo.Create(ctx, &lifecycleRecord{Name: "after start"})
	if err != nil {
		t.Fatalf("Create after Fx start: %v", err)
	}
	got, err := repo.GetById(ctx, created.ID)
	if err != nil || got.Name != created.Name {
		t.Fatalf("GetById after Fx start = %+v, %v", got, err)
	}
	if repo.UseTxIfExist(ctx) != repo {
		t.Fatal("UseTxIfExist without a transaction should retain the resolver")
	}

	for _, mode := range []string{"WithTx", "UseTxIfExist", "Tx"} {
		t.Run(mode, func(t *testing.T) {
			for _, commit := range []bool{false, true} {
				before, err := repo.Count(ctx)
				if err != nil {
					t.Fatal(err)
				}
				rollback := errors.New("rollback")
				write := func(r repository.IBaseRepository[lifecycleRecord]) error {
					if _, err := r.Create(ctx, &lifecycleRecord{Name: mode}); err != nil {
						return err
					}
					count, err := r.Count(ctx)
					if err != nil {
						return err
					}
					if count != before+1 {
						t.Errorf("count inside transaction = %d, want %d", count, before+1)
					}
					if !commit {
						return rollback
					}
					return nil
				}
				if mode == "Tx" {
					err = repo.(*repository.BaseRepository[lifecycleRecord]).Tx(ctx, write)
				} else {
					err = pg.DB.Transaction(func(tx *gorm.DB) error {
						if mode == "UseTxIfExist" {
							return write(repo.UseTxIfExist(dbtx.WrapTxWithCtx(ctx, tx)))
						}
						return write(repo.WithTx(tx))
					})
				}
				if (commit && err != nil) || (!commit && !errors.Is(err, rollback)) {
					t.Fatalf("transaction (commit=%v): %v", commit, err)
				}
				want := before
				if commit {
					want++
				}
				count, err := repo.Count(ctx)
				if err != nil || count != want {
					t.Fatalf("count after transaction = %d, %v; want %d", count, err, want)
				}
			}
		})
	}
}
