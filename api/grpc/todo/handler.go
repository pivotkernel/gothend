package todo

import (
	"context"
	"errors"

	"github.com/pivotkernel/gothend/app/dto"
	appgrpc "github.com/pivotkernel/gothend/app/grpc"
	"github.com/pivotkernel/gothend/app/service"
	pb "github.com/pivotkernel/gothend/proto/todo/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var _ appgrpc.Handler = (*Handler)(nil)

type Handler struct {
	pb.UnimplementedTodoServiceServer
	todos *service.TodoService
}

func NewHandler(todos *service.TodoService) *Handler { return &Handler{todos: todos} }

func (h *Handler) Register(s grpc.ServiceRegistrar) { pb.RegisterTodoServiceServer(s, h) }

func (h *Handler) CreateTodo(ctx context.Context, req *pb.CreateTodoRequest) (*pb.Todo, error) {
	item, err := h.todos.Create(ctx, dto.NewTodo{Text: req.GetText()})
	if err != nil {
		return nil, toStatus(err)
	}
	return toProto(item), nil
}

func (h *Handler) ListTodos(ctx context.Context, _ *pb.ListTodosRequest) (*pb.ListTodosResponse, error) {
	items, err := h.todos.List(ctx)
	if err != nil {
		return nil, toStatus(err)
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

func toStatus(err error) error {
	switch {
	case errors.Is(err, service.ErrInvalidTodoText):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return status.FromContextError(err).Err()
	default:
		return status.Error(codes.Internal, "todo operation failed")
	}
}
