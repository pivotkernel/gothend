// Package api composes the todo service: which framework pieces it opts into,
// and which of its own API surfaces it mounts.
package api

import (
	"github.com/pivotkernel/gothend"
	"github.com/pivotkernel/gothend/config"
	graphqlapi "github.com/pivotkernel/gothend/examples/todo/api/graphql"
	grpcapi "github.com/pivotkernel/gothend/examples/todo/api/grpc"
	v1 "github.com/pivotkernel/gothend/examples/todo/api/v1"
	wsapi "github.com/pivotkernel/gothend/examples/todo/api/ws"
	"github.com/pivotkernel/gothend/examples/todo/app"
	"go.uber.org/fx"
)

// Modules is everything passed to gothend.New: transports plus Surfaces.
//
// No store is included — this service keeps its state in memory — so it boots
// with no Postgres or Redis running, and /readyz has nothing to ping. Add
// gothend.Postgres() here when a repository needs one.
func Modules(cfg *config.Config) []fx.Option {
	return append([]fx.Option{
		gothend.HTTP(),
		gothend.If(cfg.GRPC.Enable, gothend.GRPC()),
	}, Surfaces(cfg)...)
}

// Surfaces is the application and its API modules, without any server. Tests
// mount these on a bare Echo instance to check routing without listeners.
func Surfaces(cfg *config.Config) []fx.Option {
	return []fx.Option{
		app.Module(),
		gothend.If(cfg.API.Admin.Enable, gothend.Admin()),
		v1.Module(),
		gothend.If(cfg.GraphQL.Enable, gothend.GraphQL(), graphqlapi.Module()),
		gothend.If(cfg.GRPC.Enable, grpcapi.Module()),
		gothend.If(cfg.WebSocket.Enable, gothend.WebSocket(), wsapi.Module()),
		// #inject:module (do not remove this comment, it is used by the code generator)
	}
}
