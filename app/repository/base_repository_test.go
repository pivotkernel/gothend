package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
	"uuid"

	apperror "github.com/pivotkernel/gothend/app/errors"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// widget is a throwaway model. Its table is created and dropped per test run.
type widget struct {
	ID        string `gorm:"primaryKey"`
	Name      string
	Status    string
	CreatedAt time.Time
}

// testRepo opens the database named by the POSTGRESQL_DB_* environment (the
// same variables the service reads) and returns a Base bound to it.
//
// The test skips rather than fails when no database is reachable, so `go test
// ./...` stays green without infrastructure. Run `just up` to exercise it.
func testRepo(t *testing.T) *Base {
	t.Helper()

	env := func(key, fallback string) string {
		if v := os.Getenv(key); v != "" {
			return v
		}
		return fallback
	}

	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		env("POSTGRESQL_DB_HOST", "localhost"),
		env("POSTGRESQL_DB_PORT", "55432"),
		env("POSTGRESQL_DB_USER", "gothend"),
		env("POSTGRESQL_DB_PASSWORD", "gothend"),
		env("POSTGRESQL_DB_NAME", "gothend"),
	)

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		TranslateError: true,
		Logger:         logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Skipf("no database available: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		t.Skipf("no database available: %v", err)
	}
	if err := sqlDB.Ping(); err != nil {
		t.Skipf("no database available: %v", err)
	}

	if err := db.Migrator().DropTable(&widget{}); err != nil {
		t.Fatalf("drop table: %v", err)
	}
	if err := db.AutoMigrate(&widget{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Migrator().DropTable(&widget{})
		_ = sqlDB.Close()
	})

	return NewWithDB(db)
}

func newWidget(name, status string) *widget {
	return &widget{ID: uuid.NewV7().String(), Name: name, Status: status}
}

// The generic methods are the point of this file: one *Base, many entity types,
// no Base[T] instantiation.
func TestBaseCreateAndFindByID(t *testing.T) {
	repo := testRepo(t)
	ctx := context.Background()

	w := newWidget("alpha", "open")
	if err := repo.Create[widget](ctx, w); err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := repo.FindByID[widget](ctx, w.ID)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if got.Name != "alpha" {
		t.Errorf("Name = %q, want %q", got.Name, "alpha")
	}
}

// A missing row must arrive as ErrNotFound, not raw gorm.ErrRecordNotFound,
// so handlers can return it straight through and get a 404.
func TestBaseFindByIDMissingMapsToNotFound(t *testing.T) {
	repo := testRepo(t)

	_, err := repo.FindByID[widget](context.Background(), uuid.NewV7().String())
	if err == nil {
		t.Fatal("FindByID error = nil, want not-found")
	}

	var appErr *apperror.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("error = %T, want *apperror.Error", err)
	}
	if appErr.ErrorCode != apperror.ErrNotFound.ErrorCode {
		t.Errorf("ErrorCode = %d, want %d", appErr.ErrorCode, apperror.ErrNotFound.ErrorCode)
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		t.Error("raw gorm sentinel leaked through wrap()")
	}
}

func TestBaseListCountExistsWithScopes(t *testing.T) {
	repo := testRepo(t)
	ctx := context.Background()

	for _, s := range []string{"open", "open", "closed"} {
		if err := repo.Create[widget](ctx, newWidget("w-"+s, s)); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}

	open, err := repo.List[widget](ctx, WhereEq("status", "open"))
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(open) != 2 {
		t.Errorf("List(open) len = %d, want 2", len(open))
	}

	total, err := repo.Count[widget](ctx)
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if total != 3 {
		t.Errorf("Count = %d, want 3", total)
	}

	closed, err := repo.Count[widget](ctx, WhereEq("status", "closed"))
	if err != nil {
		t.Fatalf("Count(closed): %v", err)
	}
	if closed != 1 {
		t.Errorf("Count(closed) = %d, want 1", closed)
	}

	ok, err := repo.Exists[widget](ctx, WhereEq("status", "open"))
	if err != nil {
		t.Fatalf("Exists: %v", err)
	}
	if !ok {
		t.Error("Exists(open) = false, want true")
	}

	ok, err = repo.Exists[widget](ctx, WhereEq("status", "archived"))
	if err != nil {
		t.Fatalf("Exists: %v", err)
	}
	if ok {
		t.Error("Exists(archived) = true, want false")
	}
}

func TestBasePaginate(t *testing.T) {
	repo := testRepo(t)
	ctx := context.Background()

	for i := range 5 {
		if err := repo.Create[widget](ctx, newWidget(fmt.Sprintf("w%d", i), "open")); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}

	page, err := repo.Paginate[widget](ctx, 2, 2, OrderBy("name ASC"))
	if err != nil {
		t.Fatalf("Paginate: %v", err)
	}

	if page.Total != 5 {
		t.Errorf("Total = %d, want 5", page.Total)
	}
	if len(page.Items) != 2 {
		t.Fatalf("Items len = %d, want 2", len(page.Items))
	}
	if page.Items[0].Name != "w2" {
		t.Errorf("Items[0].Name = %q, want %q", page.Items[0].Name, "w2")
	}

	// size is clamped, so an absurd request cannot ask for the whole table.
	page, err = repo.Paginate[widget](ctx, 0, 10_000)
	if err != nil {
		t.Fatalf("Paginate: %v", err)
	}
	if page.Page != 1 {
		t.Errorf("Page = %d, want 1 (clamped)", page.Page)
	}
	if page.Size != 100 {
		t.Errorf("Size = %d, want 100 (clamped)", page.Size)
	}
}

func TestBaseUpdateAndDelete(t *testing.T) {
	repo := testRepo(t)
	ctx := context.Background()

	w := newWidget("alpha", "open")
	if err := repo.Create[widget](ctx, w); err != nil {
		t.Fatalf("Create: %v", err)
	}

	w.Status = "closed"
	if err := repo.Update[widget](ctx, w); err != nil {
		t.Fatalf("Update: %v", err)
	}

	got, err := repo.FindByID[widget](ctx, w.ID)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if got.Status != "closed" {
		t.Errorf("Status = %q, want %q", got.Status, "closed")
	}

	if err := repo.Delete[widget](ctx, w.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := repo.FindByID[widget](ctx, w.ID); err == nil {
		t.Error("FindByID after Delete succeeded, want not-found")
	}
}

// Transaction is deliberately non-generic; the tx it hands back still exposes
// the generic methods.
func TestBaseTransactionRollsBack(t *testing.T) {
	repo := testRepo(t)
	ctx := context.Background()

	sentinel := errors.New("boom")

	err := repo.Transaction(ctx, func(tx *Base) error {
		if err := tx.Create[widget](ctx, newWidget("committed", "open")); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("Transaction error = %v, want %v", err, sentinel)
	}

	n, err := repo.Count[widget](ctx)
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if n != 0 {
		t.Errorf("Count after rollback = %d, want 0", n)
	}
}

func TestBaseTransactionCommits(t *testing.T) {
	repo := testRepo(t)
	ctx := context.Background()

	err := repo.Transaction(ctx, func(tx *Base) error {
		return tx.Create[widget](ctx, newWidget("committed", "open"))
	})
	if err != nil {
		t.Fatalf("Transaction: %v", err)
	}

	n, err := repo.Count[widget](ctx)
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if n != 1 {
		t.Errorf("Count after commit = %d, want 1", n)
	}
}

// The lazy resolver exists because the pool is opened after providers run.
func TestNewResolvesHandleLazily(t *testing.T) {
	calls := 0
	repo := New(func() *gorm.DB {
		calls++
		return nil
	})

	if calls != 0 {
		t.Errorf("resolver called %d times during New, want 0", calls)
	}

	_ = repo.handle()
	if calls != 1 {
		t.Errorf("resolver called %d times, want 1", calls)
	}
}
