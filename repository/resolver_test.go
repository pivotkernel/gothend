package repository

import (
	"context"
	"errors"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"testing"
)

func TestResolverAndTransaction(t *testing.T) {
	var handle *gorm.DB
	repo := NewBaseRepositoryWithResolver[widget](func() *gorm.DB { return handle })
	var err error
	handle, err = gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := handle.DB()
	defer sqlDB.Close()
	if err := handle.AutoMigrate(&widget{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := repo.Create(ctx, &widget{Name: "connected later"}); err != nil {
		t.Fatal(err)
	}
	rollback := errors.New("rollback")
	err = handle.Transaction(func(tx *gorm.DB) error {
		if _, err := repo.WithTx(tx).Create(ctx, &widget{Name: "rolled back"}); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	count, err := repo.Count(ctx)
	if err != nil || count != 1 {
		t.Fatalf("count=%d err=%v", count, err)
	}
}
