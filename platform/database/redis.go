package database

import (
	"context"
	"fmt"
	"time"

	"github.com/pivotkernel/gothend/internal/config"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

// Database is an interface for database connection
var _ Database = (*Redis)(nil)

type Redis struct {
	Client redis.UniversalClient

	log *zap.Logger
	cfg *config.Config
}

func NewRedis(cfg *config.Config, log *zap.Logger) (*Redis, error) {
	return &Redis{
		cfg: cfg,
		log: log.Named("Redis"),
	}, nil
}

func (rds *Redis) Connect() error {
	if rds.Client != nil {
		return nil
	}
	rclient := redis.NewUniversalClient(&redis.UniversalOptions{
		Addrs:           []string{fmt.Sprintf("%s:%d", rds.cfg.Redis.Host, rds.cfg.Redis.Port)},
		Password:        rds.cfg.Redis.Password,
		DB:              rds.cfg.Redis.DB,
		PoolSize:        rds.cfg.Redis.PoolSize,
		ConnMaxIdleTime: time.Duration(rds.cfg.Redis.IdleTimeout) * time.Second,
		MaxActiveConns:  rds.cfg.Redis.MaxActiveConns,
		MaxIdleConns:    rds.cfg.Redis.MaxIdleConns,
	})

	_, err := rclient.Ping(context.Background()).Result()
	if err != nil {
		_ = rclient.Close()
		rds.log.Error("failed to connect to redis", zap.Error(err))
		return err
	}

	rds.Client = rclient
	return nil
}

func (rdb *Redis) Ping(ctx context.Context) error {
	if rdb.Client == nil {
		return fmt.Errorf("redis is not connected")
	}
	_, err := rdb.Client.Ping(ctx).Result()
	if err != nil {
		rdb.log.Error("failed to ping redis", zap.Error(err))
		return err
	}

	return nil
}

func (rds *Redis) Close() error {
	if rds.Client == nil {
		rds.log.Warn("redis client is nil")
		return nil
	}

	err := rds.Client.Close()
	rds.Client = nil
	if err != nil {
		rds.log.Error("failed to close redis connection", zap.Error(err))
		return err
	}

	rds.log.Info("redis connection closed")
	return nil
}
