package example

import (
	"context"
	"errors"
	"testing"

	apperror "github.com/pivotkernel/gothend/app/errors"
)

func TestMemoryRepositoryCreateAssignsIDAndTimestamp(t *testing.T) {
	repo := NewMemoryRepository()
	ctx := context.Background()

	item := &Example{Name: "alpha"}
	if err := repo.Create(ctx, item); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if item.ID == "" {
		t.Error("Create() did not assign an ID")
	}
	if item.CreatedAt.IsZero() {
		t.Error("Create() did not assign CreatedAt")
	}
}

func TestMemoryRepositoryGet(t *testing.T) {
	repo := NewMemoryRepository()
	ctx := context.Background()

	item := &Example{Name: "alpha"}
	if err := repo.Create(ctx, item); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	got, err := repo.Get(ctx, item.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got.Name != "alpha" {
		t.Errorf("Get() Name = %q, want %q", got.Name, "alpha")
	}
}

// A missing record must surface as ErrNotFound so the handler renders a 404
// rather than falling through to the 500 catch-all.
func TestMemoryRepositoryGetMissing(t *testing.T) {
	repo := NewMemoryRepository()

	_, err := repo.Get(context.Background(), "does-not-exist")
	if err == nil {
		t.Fatal("Get() error = nil, want not-found")
	}

	var appErr *apperror.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("Get() error = %T, want *apperror.Error", err)
	}
	if appErr.ErrorCode != apperror.ErrNotFound.ErrorCode {
		t.Errorf("ErrorCode = %d, want %d", appErr.ErrorCode, apperror.ErrNotFound.ErrorCode)
	}
}

func TestMemoryRepositoryListPreservesInsertionOrder(t *testing.T) {
	repo := NewMemoryRepository()
	ctx := context.Background()

	for _, name := range []string{"first", "second", "third"} {
		if err := repo.Create(ctx, &Example{Name: name}); err != nil {
			t.Fatalf("Create(%q) error = %v", name, err)
		}
	}

	items, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("List() len = %d, want 3", len(items))
	}

	for i, want := range []string{"first", "second", "third"} {
		if items[i].Name != want {
			t.Errorf("List()[%d].Name = %q, want %q", i, items[i].Name, want)
		}
	}
}

// List must not hand out the slice the repository keeps mutating.
func TestMemoryRepositoryListIsASnapshot(t *testing.T) {
	repo := NewMemoryRepository()
	ctx := context.Background()

	if err := repo.Create(ctx, &Example{Name: "first"}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	items, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if err := repo.Create(ctx, &Example{Name: "second"}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if len(items) != 1 {
		t.Errorf("earlier List() result grew to %d, want 1", len(items))
	}
}
