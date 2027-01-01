package repository

import (
	"context"
	"errors"
	"fmt"
	"github.com/pivotkernel/gothend/internal/testenv"
	"os"
	"testing"
	"time"

	gormquery "github.com/pivotkernel/gothend/pkg/gorm/query"
	"github.com/pivotkernel/gothend/repository/dbtx"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// widget and gadget are throwaway models. Their tables are created and dropped
// per test. gadget exists only so the generic plumbing is exercised with more
// than one entity type.
type widget struct {
	ID        uint `gorm:"primaryKey"`
	Name      string
	Status    string
	Amount    int
	CreatedAt time.Time
}

type gadget struct {
	ID    uint `gorm:"primaryKey"`
	Label string
}

// Compile-time proof of the generic shape: the parameter sits on the struct, so
// *BaseRepository[T] satisfies IBaseRepository[T] once per entity. This is what
// makes the interface legal at all — an interface may not declare a method with
// its own type parameters, not even under Go 1.27's generic methods.
var (
	_ IBaseRepository[widget] = (*BaseRepository[widget])(nil)
	_ IBaseRepository[gadget] = (*BaseRepository[gadget])(nil)
)

// testDB opens the database named by the POSTGRESQL_DB_* environment (the same
// variables the service reads) and migrates models onto it.
//
// The test skips rather than fails when no database is reachable, so `go test
// ./...` stays green without infrastructure. Run `just up` to exercise it.
func testDB(t *testing.T, models ...any) *gorm.DB {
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
		testenv.Unavailable(t, "no database available: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		testenv.Unavailable(t, "no database available: %v", err)
	}
	if err := sqlDB.Ping(); err != nil {
		testenv.Unavailable(t, "no database available: %v", err)
	}

	if err := db.Migrator().DropTable(models...); err != nil {
		t.Fatalf("drop table: %v", err)
	}
	if err := db.AutoMigrate(models...); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Migrator().DropTable(models...)
		_ = sqlDB.Close()
	})

	return db
}

// testRepo returns a widget repository plus the handle behind it — the handle is
// needed for the transaction tests, which start the transaction themselves.
func testRepo(t *testing.T) (IBaseRepository[widget], *gorm.DB) {
	t.Helper()
	db := testDB(t, &widget{}, &gadget{})
	return NewBaseRepository[widget](db), db
}

func seed(t *testing.T, repo IBaseRepository[widget], widgets ...widget) []widget {
	t.Helper()

	created, err := repo.CreateMany(context.Background(), widgets)
	if err != nil {
		t.Fatalf("CreateMany: %v", err)
	}
	return created
}

func TestCreateAndGetById(t *testing.T) {
	repo, _ := testRepo(t)
	ctx := context.Background()

	created, err := repo.Create(ctx, &widget{Name: "alpha", Status: "open", Amount: 10})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.ID == 0 {
		t.Fatal("Create did not populate the generated primary key")
	}

	got, err := repo.GetById(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetById: %v", err)
	}
	if got.Name != "alpha" || got.Amount != 10 {
		t.Errorf("GetById = %+v, want name alpha amount 10", *got)
	}
}

// The repository returns GORM's own sentinels — it no longer maps them to app
// errors — so callers must translate ErrRecordNotFound into a 404 themselves.
func TestGetByIdNotFoundReturnsGormSentinel(t *testing.T) {
	repo, _ := testRepo(t)

	_, err := repo.GetById(context.Background(), 4242)
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("GetById error = %v, want gorm.ErrRecordNotFound", err)
	}
}

func TestGetOneWithOptions(t *testing.T) {
	repo, _ := testRepo(t)
	ctx := context.Background()

	seed(t,
		repo,
		widget{Name: "alpha", Status: "open", Amount: 1},
		widget{Name: "beta", Status: "closed", Amount: 2},
		widget{Name: "gamma", Status: "closed", Amount: 3},
	)

	got, err := repo.GetOne(ctx, gormquery.Equal("status", "closed"), gormquery.OrderBy("amount", true))
	if err != nil {
		t.Fatalf("GetOne: %v", err)
	}
	if got.Name != "gamma" {
		t.Errorf("GetOne name = %q, want gamma", got.Name)
	}

	if _, err := repo.GetOne(ctx, gormquery.Equal("status", "archived")); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Errorf("GetOne(archived) error = %v, want gorm.ErrRecordNotFound", err)
	}
}

// GetOneTo exists to scan into something other than T — a projection, or a
// caller-owned struct — so both shapes have to work.
func TestGetOneTo(t *testing.T) {
	repo, _ := testRepo(t)
	ctx := context.Background()

	seed(t, repo, widget{Name: "alpha", Status: "open", Amount: 7})

	var full widget
	if err := repo.GetOneTo(ctx, &full, gormquery.Equal("name", "alpha")); err != nil {
		t.Fatalf("GetOneTo(*widget): %v", err)
	}
	if full.Name != "alpha" || full.Amount != 7 {
		t.Errorf("GetOneTo(*widget) = %+v, want name alpha amount 7", full)
	}

	var projection struct {
		Name   string
		Amount int
	}
	if err := repo.GetOneTo(ctx, &projection, gormquery.Equal("name", "alpha")); err != nil {
		t.Fatalf("GetOneTo(projection): %v", err)
	}
	if projection.Name != "alpha" || projection.Amount != 7 {
		t.Errorf("GetOneTo(projection) = %+v, want name alpha amount 7", projection)
	}
}

func TestGetOneOrCreate(t *testing.T) {
	repo, _ := testRepo(t)
	ctx := context.Background()

	isNew, created, err := repo.GetOneOrCreate(ctx,
		&widget{Name: "alpha", Status: "open"},
		gormquery.Equal("name", "alpha"),
	)
	if err != nil {
		t.Fatalf("GetOneOrCreate (missing): %v", err)
	}
	if !isNew {
		t.Error("isNew = false on the first call, want true")
	}
	if created == nil || created.ID == 0 {
		t.Fatalf("GetOneOrCreate returned %+v, want a persisted record", created)
	}

	isNew, existing, err := repo.GetOneOrCreate(ctx,
		&widget{Name: "alpha", Status: "ignored"},
		gormquery.Equal("name", "alpha"),
	)
	if err != nil {
		t.Fatalf("GetOneOrCreate (existing): %v", err)
	}
	if isNew {
		t.Error("isNew = true on the second call, want false")
	}
	if existing.ID != created.ID {
		t.Errorf("second call ID = %d, want the existing %d", existing.ID, created.ID)
	}
	if existing.Status != "open" {
		t.Errorf("Status = %q, want the stored open (the record must not be overwritten)", existing.Status)
	}

	total, err := repo.Count(ctx)
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if total != 1 {
		t.Errorf("Count = %d, want 1 — GetOneOrCreate inserted twice", total)
	}
}

func TestCreateManyAndGetMany(t *testing.T) {
	repo, _ := testRepo(t)
	ctx := context.Background()

	created := seed(t,
		repo,
		widget{Name: "alpha", Status: "open", Amount: 1},
		widget{Name: "beta", Status: "open", Amount: 2},
		widget{Name: "gamma", Status: "closed", Amount: 3},
	)
	for i, w := range created {
		if w.ID == 0 {
			t.Fatalf("CreateMany[%d] has no primary key: %+v", i, w)
		}
	}

	open, err := repo.GetMany(ctx, gormquery.Equal("status", "open"), gormquery.OrderBy("amount", false))
	if err != nil {
		t.Fatalf("GetMany: %v", err)
	}
	if len(open) != 2 {
		t.Fatalf("GetMany(open) len = %d, want 2", len(open))
	}
	if open[0].Name != "alpha" || open[1].Name != "beta" {
		t.Errorf("GetMany(open) = %q, %q, want alpha, beta", open[0].Name, open[1].Name)
	}

	var names []struct{ Name string }
	if err := repo.GetManyTo(ctx, &names, gormquery.Gte("amount", 2), gormquery.OrderBy("amount", false)); err != nil {
		t.Fatalf("GetManyTo: %v", err)
	}
	if len(names) != 2 || names[0].Name != "beta" || names[1].Name != "gamma" {
		t.Errorf("GetManyTo = %+v, want beta then gamma", names)
	}
}

// GetManyAndCount has three legal call shapes; the fourth (both nil) is an
// error rather than a silent no-op.
func TestGetManyAndCount(t *testing.T) {
	repo, _ := testRepo(t)
	ctx := context.Background()

	seed(t,
		repo,
		widget{Name: "a", Status: "open", Amount: 1},
		widget{Name: "b", Status: "open", Amount: 2},
		widget{Name: "c", Status: "open", Amount: 3},
		widget{Name: "d", Status: "closed", Amount: 4},
	)

	t.Run("page and total", func(t *testing.T) {
		var (
			page  []widget
			total int64
		)
		err := repo.GetManyAndCount(ctx, &page, &total,
			gormquery.Equal("status", "open"),
			gormquery.OrderBy("amount", false),
			gormquery.WithPageAndLimit(1, 2),
		)
		if err != nil {
			t.Fatalf("GetManyAndCount: %v", err)
		}
		if len(page) != 2 {
			t.Errorf("page len = %d, want 2 (the limit)", len(page))
		}
		// The count must ignore the page window, not the filter.
		if total != 3 {
			t.Errorf("total = %d, want 3 (open rows, unpaginated)", total)
		}
	})

	t.Run("count only", func(t *testing.T) {
		var total int64
		if err := repo.GetManyAndCount(ctx, nil, &total, gormquery.Equal("status", "closed")); err != nil {
			t.Fatalf("GetManyAndCount: %v", err)
		}
		if total != 1 {
			t.Errorf("total = %d, want 1", total)
		}
	})

	t.Run("rows only", func(t *testing.T) {
		var rows []widget
		if err := repo.GetManyAndCount(ctx, &rows, nil, gormquery.Equal("status", "open")); err != nil {
			t.Fatalf("GetManyAndCount: %v", err)
		}
		if len(rows) != 3 {
			t.Errorf("rows len = %d, want 3", len(rows))
		}
	})

	t.Run("neither", func(t *testing.T) {
		if err := repo.GetManyAndCount(ctx, nil, nil); err == nil {
			t.Error("GetManyAndCount(nil, nil) error = nil, want an error")
		}
	})
}

func TestUpdateAndUpdateById(t *testing.T) {
	repo, _ := testRepo(t)
	ctx := context.Background()

	created := seed(t, repo, widget{Name: "alpha", Status: "open", Amount: 1})
	w := created[0]

	w.Status = "closed"
	if _, err := repo.Update(ctx, &w); err != nil {
		t.Fatalf("Update: %v", err)
	}

	got, err := repo.GetById(ctx, w.ID)
	if err != nil {
		t.Fatalf("GetById: %v", err)
	}
	if got.Status != "closed" {
		t.Errorf("Status = %q, want closed", got.Status)
	}

	if _, err := repo.UpdateById(ctx, w.ID, &widget{Amount: 99}); err != nil {
		t.Fatalf("UpdateById: %v", err)
	}

	got, err = repo.GetById(ctx, w.ID)
	if err != nil {
		t.Fatalf("GetById: %v", err)
	}
	if got.Amount != 99 {
		t.Errorf("Amount = %d, want 99", got.Amount)
	}
	// Updates with a struct skips zero values, so the untouched columns stay.
	if got.Name != "alpha" {
		t.Errorf("Name = %q, want alpha — a zero field overwrote a stored value", got.Name)
	}
}

func TestCreateOrUpdate(t *testing.T) {
	repo, _ := testRepo(t)
	ctx := context.Background()

	if _, err := repo.CreateOrUpdate(ctx,
		&widget{Name: "alpha", Status: "open", Amount: 1},
		gormquery.Equal("name", "alpha"),
	); err != nil {
		t.Fatalf("CreateOrUpdate (insert): %v", err)
	}

	if _, err := repo.CreateOrUpdate(ctx,
		&widget{Name: "alpha", Status: "closed", Amount: 2},
		gormquery.Equal("name", "alpha"),
	); err != nil {
		t.Fatalf("CreateOrUpdate (update): %v", err)
	}

	total, err := repo.Count(ctx)
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if total != 1 {
		t.Fatalf("Count = %d, want 1 — the second call inserted instead of updating", total)
	}

	got, err := repo.GetOne(ctx, gormquery.Equal("name", "alpha"))
	if err != nil {
		t.Fatalf("GetOne: %v", err)
	}
	if got.Status != "closed" || got.Amount != 2 {
		t.Errorf("record = %+v, want status closed amount 2", *got)
	}
}

func TestBuldUpdate(t *testing.T) {
	repo, _ := testRepo(t)
	ctx := context.Background()

	created := seed(t,
		repo,
		widget{Name: "alpha", Status: "open", Amount: 1},
		widget{Name: "beta", Status: "open", Amount: 2},
	)

	for i := range created {
		created[i].Status = "closed"
	}

	if err := repo.BuldUpdate(ctx, created); err != nil {
		t.Fatalf("BuldUpdate: %v", err)
	}

	closed, err := repo.Count(ctx, gormquery.Equal("status", "closed"))
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if closed != int64(len(created)) {
		t.Errorf("closed rows = %d, want %d", closed, len(created))
	}
}

func TestDeleteById(t *testing.T) {
	repo, _ := testRepo(t)
	ctx := context.Background()

	created := seed(t, repo, widget{Name: "alpha", Status: "open"})
	id := created[0].ID

	if err := repo.DeleteById(ctx, id); err != nil {
		t.Fatalf("DeleteById: %v", err)
	}

	if _, err := repo.GetById(ctx, id); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Errorf("GetById after delete error = %v, want gorm.ErrRecordNotFound", err)
	}

	total, err := repo.Count(ctx)
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if total != 0 {
		t.Errorf("Count = %d, want 0", total)
	}
}

func TestCountWithOptions(t *testing.T) {
	repo, _ := testRepo(t)
	ctx := context.Background()

	seed(t,
		repo,
		widget{Name: "a", Status: "open"},
		widget{Name: "b", Status: "open"},
		widget{Name: "c", Status: "closed"},
	)

	total, err := repo.Count(ctx)
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if total != 3 {
		t.Errorf("Count = %d, want 3", total)
	}

	open, err := repo.Count(ctx, gormquery.Equal("status", "open"))
	if err != nil {
		t.Fatalf("Count(open): %v", err)
	}
	if open != 2 {
		t.Errorf("Count(open) = %d, want 2", open)
	}

	// A paginated option set must not shrink the count.
	all, err := repo.Count(ctx, gormquery.WithPageAndLimit(1, 1), gormquery.WithoutLimitAndOffset())
	if err != nil {
		t.Fatalf("Count(unpaginated): %v", err)
	}
	if all != 3 {
		t.Errorf("Count(unpaginated) = %d, want 3", all)
	}
}

func TestWithTxRollsBackAndCommits(t *testing.T) {
	repo, db := testRepo(t)
	ctx := context.Background()

	sentinel := errors.New("boom")
	err := db.Transaction(func(tx *gorm.DB) error {
		if _, err := repo.WithTx(tx).Create(ctx, &widget{Name: "rolled-back"}); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("Transaction error = %v, want %v", err, sentinel)
	}

	total, err := repo.Count(ctx)
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if total != 0 {
		t.Fatalf("Count after rollback = %d, want 0", total)
	}

	if err := db.Transaction(func(tx *gorm.DB) error {
		_, err := repo.WithTx(tx).Create(ctx, &widget{Name: "committed"})
		return err
	}); err != nil {
		t.Fatalf("Transaction: %v", err)
	}

	total, err = repo.Count(ctx)
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if total != 1 {
		t.Errorf("Count after commit = %d, want 1", total)
	}
}

// UseTxIfExist is what lets a service pass one context down a call chain and
// have every repository join the same transaction without threading a handle.
func TestUseTxIfExist(t *testing.T) {
	repo, db := testRepo(t)
	ctx := context.Background()

	if got := repo.UseTxIfExist(ctx); got != repo {
		t.Errorf("UseTxIfExist without a transaction returned %p, want the receiver %p", got, repo)
	}

	sentinel := errors.New("boom")
	err := db.Transaction(func(tx *gorm.DB) error {
		txCtx := dbtx.WrapTxWithCtx(ctx, tx)

		if _, err := repo.UseTxIfExist(txCtx).Create(txCtx, &widget{Name: "in-tx"}); err != nil {
			return err
		}

		// Inside the transaction the write is visible…
		inTx, err := repo.UseTxIfExist(txCtx).Count(txCtx)
		if err != nil {
			return err
		}
		if inTx != 1 {
			t.Errorf("Count inside the transaction = %d, want 1", inTx)
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("Transaction error = %v, want %v", err, sentinel)
	}

	// …and gone once it rolls back.
	total, err := repo.Count(ctx)
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if total != 0 {
		t.Errorf("Count after rollback = %d, want 0", total)
	}
}

// Tx is implemented on the struct but left out of IBaseRepository, so it is
// only reachable through the concrete type.
func TestTxIsStructOnly(t *testing.T) {
	repo, _ := testRepo(t)
	ctx := context.Background()

	concrete, ok := repo.(*BaseRepository[widget])
	if !ok {
		t.Fatalf("NewBaseRepository returned %T, want *BaseRepository[widget]", repo)
	}

	sentinel := errors.New("boom")
	err := concrete.Tx(ctx, func(r IBaseRepository[widget]) error {
		if _, err := r.Create(ctx, &widget{Name: "in-tx"}); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("Tx error = %v, want %v", err, sentinel)
	}

	total, err := repo.Count(ctx)
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if total != 0 {
		t.Errorf("Count after rollback = %d, want 0", total)
	}
}

// The generic point of the type: one implementation, any entity. A generic
// helper drives both models through the same code path, which only compiles if
// every method signature is expressed in terms of T.
//
// The helper has to be a package-level function: Go 1.27 added type parameters
// on *methods*, but a function literal still may not declare any, so this can't
// be a closure inside the test.
func roundTripEntity[T any](t *testing.T, db *gorm.DB, record *T) {
	t.Helper()

	ctx := context.Background()
	repo := NewBaseRepository[T](db)

	created, err := repo.Create(ctx, record)
	if err != nil {
		t.Fatalf("Create[%T]: %v", record, err)
	}
	if created != record {
		t.Errorf("Create[%T] returned a different pointer than it was given", record)
	}

	rows, err := repo.GetMany(ctx)
	if err != nil {
		t.Fatalf("GetMany[%T]: %v", record, err)
	}
	if len(rows) != 1 {
		t.Errorf("GetMany[%T] len = %d, want 1", record, len(rows))
	}

	total, err := repo.Count(ctx)
	if err != nil {
		t.Fatalf("Count[%T]: %v", record, err)
	}
	if total != 1 {
		t.Errorf("Count[%T] = %d, want 1", record, total)
	}
}

func TestGenericAcrossEntities(t *testing.T) {
	db := testDB(t, &widget{}, &gadget{})

	roundTripEntity(t, db, &widget{Name: "alpha"})
	roundTripEntity(t, db, &gadget{Label: "beta"})
}
