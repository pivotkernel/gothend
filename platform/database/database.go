package database

import (
	"context"

	"gorm.io/gorm"
)

type Database interface {
	Connect() error
	Close() error
	Ping(ctx context.Context) error
}

type Seeder interface {
	Name() string
	Count(ctx context.Context, conn *gorm.DB) (int, error)
	Seed(ctx context.Context, conn *gorm.DB) error
}
