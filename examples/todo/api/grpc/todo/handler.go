package todo

import (
	"context"

	"github.com/pivotkernel/gothend/examples/todo/app/dto"
	"github.com/pivotkernel/gothend/examples/todo/app/service"
	pb "github.com/pivotkernel/gothend/examples/todo/proto/todo/v1"
	"github.com/pivotkernel/gothend/grpcserver"
	"google.golang.org/grpc"
)

var _ grpcserver.Handler = (*Handler)(nil)

type Handler struct {
	pb.UnimplementedTodoServiceServer
	todos *service.TodoService
}

func NewHandler(todos *service.TodoService) *Handler { return &Handler{todos: todos} }

func (h *Handler) Register(s grpc.ServiceRegistrar) { pb.RegisterTodoServiceServer(s, h) }

// Errors are returned unchanged: grpcmw.Resolve maps them to gRPC codes on the
// way out, the same way echomw renders them as the REST envelope. A handler
// that reaches for status.Error is duplicating that mapping — and, as this file
// used to demonstrate, will drift from the REST answer for the same failure.

func (h *Handler) CreateTodo(ctx context.Context, req *pb.CreateTodoRequest) (*pb.Todo, error) {
	item, err := h.todos.Create(ctx, dto.NewTodo{Text: req.GetText()})
	if err != nil {
		return nil, err
	}
	return toProto(item), nil
}

func (h *Handler) ListTodos(ctx context.Context, _ *pb.ListTodosRequest) (*pb.ListTodosResponse, error) {
	items, err := h.todos.List(ctx)
	if err != nil {
		return nil, err
	}
	result := &pb.ListTodosResponse{Todos: make([]*pb.Todo, 0, len(items))}
	for _, item := range items {
		result.Todos = append(result.Todos, toProto(item))
	}
	return result, nil
}

// Keep protobuf conversion at the transport boundary; services use plain DTOs.
func toProto(item *dto.Todo) *pb.Todo {
	return &pb.Todo{Id: item.ID, Text: item.Text, Done: item.Done}
}
