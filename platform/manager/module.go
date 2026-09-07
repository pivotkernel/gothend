package manager

import (
	"context"
	"errors"
	"go.uber.org/fx"
)

var Module = fx.Module("storage",
	fx.Provide(NewDBManager),
	fx.Invoke(func(lc fx.Lifecycle, m *DBManager) {
		lc.Append(fx.Hook{
			OnStart: func(ctx context.Context) error {
				if err := m.Connect(); err != nil {
					return err
				}
				if err := m.Ping(ctx); err != nil {
					return errors.Join(err, m.Close())
				}
				return nil
			},
			OnStop: func(context.Context) error { return m.Close() },
		})
	}),
)
