// Package redis is the opt-in Redis store.
//
//	gothend.New(cfg, gothend.Redis(), ...)
package redis

import (
	"context"
	"errors"
	"net"
	"strconv"
	"time"

	"github.com/pivotkernel/gothend/config"
	"github.com/pivotkernel/gothend/storage"
	goredis "github.com/redis/go-redis/v9"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

// Name identifies this store in the storage manager, logs and readiness.
const Name = "redis"

var _ storage.Database = (*Redis)(nil)

type Redis struct {
	client goredis.UniversalClient
	log    *zap.Logger
	cfg    *config.Redis
}

func New(cfg *config.Config, log *zap.Logger) (*Redis, error) {
	if cfg.Redis == nil || cfg.Redis.Host == "" {
		return nil, errors.New("redis: required configuration not set: [REDIS_HOST]")
	}
	return &Redis{cfg: cfg.Redis, log: log.Named("Redis")}, nil
}

// Module provides *Redis and registers it with the storage manager.
func Module() fx.Option {
	return fx.Module("redis",
		fx.Provide(New),
		storage.Provide(func(r *Redis) storage.Connection {
			return storage.Connection{Name: Name, DB: r}
		}),
	)
}

// Client returns the live client, or nil before Connect. Resolve it at call
// time rather than capturing it in a constructor.
func (r *Redis) Client() goredis.UniversalClient { return r.client }

func (r *Redis) Connect(ctx context.Context) error {
	if r.client != nil {
		return nil
	}
	cfg := r.cfg
	client := goredis.NewUniversalClient(&goredis.UniversalOptions{
		Addrs:           []string{net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))},
		Password:        cfg.Password,
		DB:              cfg.DB,
		PoolSize:        cfg.PoolSize,
		ConnMaxIdleTime: time.Duration(cfg.IdleTimeout) * time.Second,
		MaxActiveConns:  cfg.MaxActiveConns,
		MaxIdleConns:    cfg.MaxIdleConns,
	})
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return err
	}
	r.client = client
	return nil
}

func (r *Redis) Ping(ctx context.Context) error {
	if r.client == nil {
		return errors.New("redis is not connected")
	}
	return r.client.Ping(ctx).Err()
}

func (r *Redis) Close() error {
	if r.client == nil {
		return nil
	}
	err := r.client.Close()
	r.client = nil
	r.log.Info("redis connection closed")
	return err
}
