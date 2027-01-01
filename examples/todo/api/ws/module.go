package ws

import (
	"context"

	"github.com/pivotkernel/gothend/examples/todo/app/dto"
	"github.com/pivotkernel/gothend/examples/todo/app/service"
	"github.com/pivotkernel/gothend/wsserver"
	"go.uber.org/fx"
	"go.uber.org/zap"
	// #inject:moduleImport (do not remove this comment, it is used by the code generator)
)

// Module registers the WebSocket handlers and bridges TodoService events to
// the live feed. Requires gothend.WebSocket().
func Module() fx.Option {
	return fx.Module("ws-api",
		wsserver.ProvideHandler(NewHandler),
		fx.Invoke(publishCreated),
		// #inject:module (do not remove this comment, it is used by the code generator)
	)
}

// publishCreated pushes every new todo to the feed, whichever transport
// created it — a REST POST shows up on sockets immediately.
func publishCreated(todos *service.TodoService, hub *wsserver.Hub, log *zap.Logger) {
	todos.OnCreate(func(todo dto.Todo) {
		if err := hub.Broadcast(context.Background(), Room, "todo.created", todo); err != nil {
			log.Warn("broadcast todo.created", zap.Error(err))
		}
	})
}
