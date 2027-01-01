package storage

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.uber.org/fx"
	"go.uber.org/zap"
)

// Manager owns every registered Connection: it connects them at startup,
// closes them at shutdown, and answers readiness pings.
//
// It is always present, even with no stores registered, so components such as
// the readiness probe can depend on it unconditionally.
type Manager struct {
	conns []Connection
	log   *zap.Logger
}

type ManagerParams struct {
	fx.In
	Log         *zap.Logger
	Connections []Connection `group:"storage-connections"`
}

// NewManager rejects duplicate names. Connections are kept in name order so
// start-up, shutdown and logs are deterministic regardless of Fx group order.
func NewManager(p ManagerParams) (*Manager, error) {
	conns := slices.Clone(p.Connections)
	slices.SortFunc(conns, func(a, b Connection) int { return strings.Compare(a.Name, b.Name) })
	for i := 1; i < len(conns); i++ {
		if conns[i].Name == conns[i-1].Name {
			return nil, fmt.Errorf("storage connection %q registered twice", conns[i].Name)
		}
	}
	return &Manager{conns: conns, log: p.Log.Named("storage")}, nil
}

// Names lists the registered connections.
func (m *Manager) Names() []string {
	names := make([]string, len(m.conns))
	for i, c := range m.conns {
		names[i] = c.Name
	}
	return names
}

// Connect opens every connection in order. If one fails, those already opened
// are closed again so a failed start leaves nothing behind.
func (m *Manager) Connect(ctx context.Context) error {
	for i, c := range m.conns {
		if err := c.DB.Connect(ctx); err != nil {
			err = fmt.Errorf("connect %s: %w", c.Name, err)
			for _, opened := range slices.Backward(m.conns[:i]) {
				err = errors.Join(err, opened.DB.Close())
			}
			return err
		}
	}
	return nil
}

// Close closes every connection in reverse order, attempting all of them even
// when some fail.
func (m *Manager) Close() error {
	var errs []error
	for _, c := range slices.Backward(m.conns) {
		if err := c.DB.Close(); err != nil {
			errs = append(errs, fmt.Errorf("close %s: %w", c.Name, err))
		}
	}
	return errors.Join(errs...)
}

// Ping checks every connection and reports all failures, not just the first,
// so a readiness failure names each dependency that is down.
//
// Success is not logged: this runs on every readiness probe.
func (m *Manager) Ping(ctx context.Context) error {
	var errs []error
	for _, c := range m.conns {
		if err := c.DB.Ping(ctx); err != nil {
			m.log.Warn("ping failed", zap.String("name", c.Name), zap.Error(err))
			errs = append(errs, fmt.Errorf("ping %s: %w", c.Name, err))
		}
	}
	return errors.Join(errs...)
}

// Module provides the Manager and ties it to the Fx lifecycle. gothend.New
// includes it ahead of every transport, so stores are connected before traffic
// is accepted and closed only after transports have drained.
var Module = fx.Module("storage",
	fx.Provide(NewManager),
	fx.Invoke(func(lc fx.Lifecycle, m *Manager) {
		lc.Append(fx.Hook{
			OnStart: func(ctx context.Context) error {
				if len(m.conns) == 0 {
					return nil
				}
				if err := m.Connect(ctx); err != nil {
					return err
				}
				if err := m.Ping(ctx); err != nil {
					return errors.Join(err, m.Close())
				}
				m.log.Info("storage connected", zap.Strings("connections", m.Names()))
				return nil
			},
			OnStop: func(context.Context) error { return m.Close() },
		})
	}),
)
