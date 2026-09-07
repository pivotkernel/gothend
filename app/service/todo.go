package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"unicode/utf8"
	"uuid"

	"github.com/pivotkernel/gothend/app/dto"
)

var ErrInvalidTodoText = errors.New("text must contain between 1 and 256 characters")

// TodoService is the shared application example. Fx provides one instance to
// all transports. Its in-memory state resets on restart; replace it with a
// repository for persistent storage.
type TodoService struct {
	mu    sync.RWMutex
	todos []dto.Todo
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
	s.mu.Unlock()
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
