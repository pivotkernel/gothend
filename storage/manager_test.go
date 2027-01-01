package storage

import (
	"context"
	"errors"
	"slices"
	"testing"

	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"
	"go.uber.org/zap"
)

type fakeDB struct {
	name       string
	connectErr error
	closeErr   error
	pingErr    error
	events     *[]string
}

func (d *fakeDB) Connect(context.Context) error {
	*d.events = append(*d.events, "connect "+d.name)
	return d.connectErr
}
func (d *fakeDB) Close() error {
	*d.events = append(*d.events, "close "+d.name)
	return d.closeErr
}
func (d *fakeDB) Ping(context.Context) error { return d.pingErr }

func newManager(t *testing.T, dbs ...*fakeDB) *Manager {
	t.Helper()
	var conns []Connection
	for _, db := range dbs {
		conns = append(conns, Connection{Name: db.name, DB: db})
	}
	m, err := NewManager(ManagerParams{Log: zap.NewNop(), Connections: conns})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestConnectRollsBackInReverseOrder(t *testing.T) {
	var events []string
	m := newManager(t,
		&fakeDB{name: "c", connectErr: errors.New("boom"), events: &events},
		&fakeDB{name: "a", events: &events},
		&fakeDB{name: "b", events: &events},
	)
	if err := m.Connect(context.Background()); err == nil {
		t.Fatal("expected connect error")
	}
	want := []string{"connect a", "connect b", "connect c", "close b", "close a"}
	if !slices.Equal(events, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
}

func TestCloseAttemptsEveryConnection(t *testing.T) {
	var events []string
	failure := errors.New("close failed")
	m := newManager(t,
		&fakeDB{name: "a", closeErr: failure, events: &events},
		&fakeDB{name: "b", events: &events},
	)
	if err := m.Close(); !errors.Is(err, failure) {
		t.Fatalf("Close = %v, want %v", err, failure)
	}
	if want := []string{"close b", "close a"}; !slices.Equal(events, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
}

func TestPingReportsEveryFailure(t *testing.T) {
	var events []string
	errA, errB := errors.New("a down"), errors.New("b down")
	m := newManager(t,
		&fakeDB{name: "a", pingErr: errA, events: &events},
		&fakeDB{name: "b", pingErr: errB, events: &events},
	)
	err := m.Ping(context.Background())
	if !errors.Is(err, errA) || !errors.Is(err, errB) {
		t.Fatalf("Ping = %v, want both failures", err)
	}
}

func TestDuplicateNamesRejected(t *testing.T) {
	var events []string
	_, err := NewManager(ManagerParams{Log: zap.NewNop(), Connections: []Connection{
		{Name: "pg", DB: &fakeDB{events: &events}},
		{Name: "pg", DB: &fakeDB{events: &events}},
	}})
	if err == nil {
		t.Fatal("expected duplicate-name error")
	}
}

// With no stores registered the module must boot without touching anything:
// that is what lets a stateless service skip Postgres and Redis entirely.
func TestModuleWithoutConnections(t *testing.T) {
	app := fxtest.New(t, fx.Supply(zap.NewNop()), Module)
	app.RequireStart().RequireStop()
}

func TestModuleConnectsRegisteredStores(t *testing.T) {
	var events []string
	db := &fakeDB{name: "fake", events: &events}
	app := fxtest.New(t,
		fx.Supply(zap.NewNop()),
		Module,
		Provide(func() Connection { return Connection{Name: db.name, DB: db} }),
	)
	app.RequireStart().RequireStop()
	if want := []string{"connect fake", "close fake"}; !slices.Equal(events, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
}
