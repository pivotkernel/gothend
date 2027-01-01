package service

import (
	"context"
	"strings"
	"sync"
	"unicode/utf8"
	"uuid"

	apperror "github.com/pivotkernel/gothend/apperror"
	"github.com/pivotkernel/gothend/examples/todo/app/dto"
)

// ErrInvalidTodoText is an *apperror.Error rather than a bare errors.New so its
// classification travels with it. Every transport resolves it through
// apperror.Resolve, so this one declaration is what makes the same failure a
// 400 over REST, codes.InvalidArgument over gRPC, and `extensions.code: -2`
// over GraphQL — with no per-handler mapping anywhere.
//
// errors.Is still matches it, so callers that need to branch on it can.
var ErrInvalidTodoText = apperror.NewError(
	apperror.ErrValidationError,
	apperror.Message("text must contain between 1 and 256 characters"),
)

// TodoService is the shared application example. Fx provides one instance to
// all transports. Its in-memory state resets on restart; replace it with a
// repository for persistent storage.
type TodoService struct {
	mu        sync.RWMutex
	todos     []dto.Todo
	listeners []func(dto.Todo)
}

// OnCreate registers a listener called after every successful Create,
// whichever transport the todo arrived on. The WebSocket surface uses it to
// push todo.created to subscribers. Listeners run synchronously and must not
// block.
func (s *TodoService) OnCreate(fn func(dto.Todo)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listeners = append(s.listeners, fn)
}

func NewTodoService() *TodoService { return &TodoService{} }

func (s *TodoService) Create(ctx context.Context, input dto.NewTodo) (*dto.Todo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	text := strings.TrimSpace(input.Text)
	if text == "" || utf8.RuneCountInString(text) > 256 {
		return nil, ErrInvalidTodoText
	}
	todo := dto.Todo{ID: uuid.NewV7().String(), Text: text}
	s.mu.Lock()
	s.todos = append(s.todos, todo)
	listeners := s.listeners
	s.mu.Unlock()
	for _, fn := range listeners {
		fn(todo)
	}
	return &todo, nil
}

func (s *TodoService) List(ctx context.Context) ([]*dto.Todo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]*dto.Todo, 0, len(s.todos))
	for _, todo := range s.todos {
		// Return copies so callers cannot mutate shared state or race with readers.
		result = append(result, &todo)
	}
	return result, nil
}
