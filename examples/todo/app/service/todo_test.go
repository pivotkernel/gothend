package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/pivotkernel/gothend/examples/todo/app/dto"
)

func TestTodoValidationAndIsolation(t *testing.T) {
	s := NewTodoService()
	ctx := context.Background()
	for _, text := range []string{"", " \t\n", strings.Repeat("界", 257)} {
		if _, err := s.Create(ctx, dto.NewTodo{Text: text}); !errors.Is(err, ErrInvalidTodoText) {
			t.Fatalf("validation: %v", err)
		}
	}
	created, err := s.Create(ctx, dto.NewTodo{Text: strings.Repeat("界", 256)})
	if err != nil {
		t.Fatal(err)
	}
	original := *created
	created.Text = "mutated by caller"
	list, err := s.List(ctx)
	if err != nil || len(list) != 1 || *list[0] != original {
		t.Fatalf("create leaked internal state: %v %v", list, err)
	}
	list[0].Text = "mutated list"
	again, _ := s.List(ctx)
	if *again[0] != original {
		t.Fatal("list leaked internal state")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.Create(canceled, dto.NewTodo{Text: "todo"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("create cancellation: %v", err)
	}
	if _, err := s.List(canceled); !errors.Is(err, context.Canceled) {
		t.Fatalf("list cancellation: %v", err)
	}
}
