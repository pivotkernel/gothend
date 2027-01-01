package repository_test

import (
	"context"
	"errors"
	"testing"

	"github.com/pivotkernel/gothend/config"
	"github.com/pivotkernel/gothend/repository"
	"github.com/pivotkernel/gothend/repository/dbtx"
	"github.com/pivotkernel/gothend/storage/postgres"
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
	var pg *postgres.PostgreSQL

	cfg := &config.Config{DB: &config.DB{PostgreSQL: &config.PostgreSQL{
		Host: "unused", User: "unused", Database: "unused",
	}}}
	app := fxtest.New(t,
		fx.Supply(cfg, zap.NewNop()),
		fx.Provide(postgres.New),
		fx.Provide(repository.NewPostgres[lifecycleRecord]),
		fx.Invoke(func(lc fx.Lifecycle, p *postgres.PostgreSQL) {
			pg = p
			lc.Append(fx.Hook{
				OnStart: func(context.Context) error {
					// Simulate PostgreSQL.Connect installing its handle.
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
					pg.SetHandle(db)
					return nil
				},
			})
		}),
		fx.Populate(&repo),
	)
	if repo == nil || pg == nil || pg.Handle() != nil {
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
					err = pg.Handle().Transaction(func(tx *gorm.DB) error {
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
