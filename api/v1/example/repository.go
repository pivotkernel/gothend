package example

import (
	"context"
	"sync"
	"time"
	"uuid"

	apperror "github.com/pivotkernel/gothend/app/errors"
)

// Repository is the storage port for Example.
//
// The handler depends on this interface, never on a concrete type, so swapping
// the in-memory implementation for a GORM- or Redis-backed one is a change to
// api/v1/module.go alone. See platform/manager for the live DB connections.
type Repository interface {
	Create(ctx context.Context, e *Example) error
	Get(ctx context.Context, id string) (*Example, error)
	List(ctx context.Context) ([]*Example, error)
}

var _ Repository = (*MemoryRepository)(nil)

// MemoryRepository is a process-local stand-in so the template runs without a
// database. Replace it in real services.
type MemoryRepository struct {
	mu    sync.RWMutex
	items map[string]*Example
	order []string
}

// NewMemoryRepository is the fx constructor for MemoryRepository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{items: make(map[string]*Example)}
}

func (r *MemoryRepository) Create(_ context.Context, e *Example) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if e.ID == "" {
		e.ID = newID()
	}
	if e.CreatedAt.IsZero() {
		e.CreatedAt = time.Now()
	}

	r.items[e.ID] = e
	r.order = append(r.order, e.ID)
	return nil
}

func (r *MemoryRepository) Get(_ context.Context, id string) (*Example, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	e, ok := r.items[id]
	if !ok {
		return nil, apperror.NewError(apperror.ErrNotFound,
			apperror.Message("example not found"),
		)
	}
	return e, nil
}

func (r *MemoryRepository) List(_ context.Context) ([]*Example, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]*Example, 0, len(r.order))
	for _, id := range r.order {
		out = append(out, r.items[id])
	}
	return out, nil
}

// newID returns a time-ordered identifier.
//
// uuid joined the standard library in Go 1.27. V7 puts a 48-bit timestamp in
// the leading bits, so generated keys are monotonic — inserts land at the right
// edge of a B-tree index instead of scattering across it the way V4 does.
func newID() string {
	return uuid.NewV7().String()
}
