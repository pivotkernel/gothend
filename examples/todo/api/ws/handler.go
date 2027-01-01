// Package ws is the todo service's WebSocket surface.
//
//	→ {"id":"1","type":"todos.subscribe"}                      join the live feed; replies with the current list
//	→ {"id":"2","type":"todo.create","data":{"text":"milk"}}   same rules as REST, gRPC and GraphQL
//	← {"type":"todo.created","data":{...}}                     pushed for todos created on any transport
package ws

import (
	"context"

	"github.com/pivotkernel/gothend/examples/todo/app/dto"
	"github.com/pivotkernel/gothend/examples/todo/app/service"
	"github.com/pivotkernel/gothend/wsserver"
)

// Room is the broadcast room for the live todo feed.
const Room = "todos"

var _ wsserver.Handler = (*Handler)(nil)

type Handler struct{ todos *service.TodoService }

func NewHandler(todos *service.TodoService) *Handler { return &Handler{todos: todos} }

func (h *Handler) Routes(r *wsserver.Routes) {
	r.On("todos.subscribe", wsserver.Handle(h.subscribe))
	r.On("todo.create", wsserver.Handle(h.create))
	r.On("todo.list", wsserver.Handle(h.list))
}

func (h *Handler) subscribe(ctx context.Context, c *wsserver.Conn, _ struct{}) ([]*dto.Todo, error) {
	c.Join(Room)
	return h.todos.List(ctx)
}

// create returns service errors unchanged: wsserver classifies them through
// apperror.Resolve, so blank text is a validation_error (-2) here as it is on
// every other transport.
func (h *Handler) create(ctx context.Context, _ *wsserver.Conn, in dto.NewTodo) (*dto.Todo, error) {
	return h.todos.Create(ctx, in)
}

func (h *Handler) list(ctx context.Context, _ *wsserver.Conn, _ struct{}) ([]*dto.Todo, error) {
	return h.todos.List(ctx)
}
