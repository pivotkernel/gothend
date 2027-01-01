// Package storage manages the lifecycle of the backing stores a service opts
// into.
//
// Nothing here knows about PostgreSQL or Redis. Each store lives in its own
// subpackage and contributes a Connection to the storage group only when the
// service includes that store's Module — a service that never calls
// gothend.Postgres() never needs a database to boot, and its readiness probe
// never pings one.
package storage

import (
	"context"

	"go.uber.org/fx"
)

// Database is the lifecycle every backing store implements.
type Database interface {
	// Connect opens the store. It runs once, in the Fx start hook, before any
	// transport starts accepting traffic.
	Connect(ctx context.Context) error
	Close() error
	Ping(ctx context.Context) error
}

// Connection names a Database for logs, readiness output and duplicate checks.
type Connection struct {
	Name string
	DB   Database
}

// TagConnection is the Fx value group connections are collected from.
const TagConnection = `group:"storage-connections"`

// Provide registers a Connection-returning constructor into the storage group.
// Store modules use it; services normally do not need to.
//
//	storage.Provide(func(p *PostgreSQL) storage.Connection {
//	    return storage.Connection{Name: "postgresql", DB: p}
//	})
func Provide(constructor any) fx.Option {
	return fx.Provide(fx.Annotate(constructor, fx.ResultTags(TagConnection)))
}
