package manager

import (
	"context"
	"errors"
	"github.com/pivotkernel/gothend/platform/database"
	"go.uber.org/zap"
	"testing"
)

type fakeDB struct {
	connectErr, closeErr error
	closed               int
}

func (d *fakeDB) Connect() error             { return d.connectErr }
func (d *fakeDB) Close() error               { d.closed++; return d.closeErr }
func (d *fakeDB) Ping(context.Context) error { return nil }

func TestCloseAttemptsEveryConnection(t *testing.T) {
	failure := errors.New("close failed")
	a, b := &fakeDB{closeErr: failure}, &fakeDB{}
	m := &DBManager{log: zap.NewNop(), connections: map[string]database.Database{"a": a, "b": b}}
	if err := m.Close(); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if a.closed != 1 || b.closed != 1 {
		t.Fatalf("close counts: %d %d", a.closed, b.closed)
	}
}

// Fail the second connection regardless of map iteration order.
type secondFails struct {
	fakeDB
	attempts *int
}

func (d *secondFails) Connect() error {
	*d.attempts++
	if *d.attempts == 2 {
		return errors.New("connect failed")
	}
	return nil
}
func TestConnectRollsBack(t *testing.T) {
	attempts := 0
	a, b := &secondFails{attempts: &attempts}, &secondFails{attempts: &attempts}
	m := &DBManager{log: zap.NewNop(), connections: map[string]database.Database{"a": a, "b": b}}
	if err := m.Connect(); err == nil {
		t.Fatal("expected connection error")
	}
	if a.closed+b.closed != 1 {
		t.Fatalf("successful connection was not rolled back: %d %d", a.closed, b.closed)
	}
}
