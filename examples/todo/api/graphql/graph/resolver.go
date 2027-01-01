package graph

import "github.com/pivotkernel/gothend/examples/todo/app/service"

// Resolver receives application services shared with REST and gRPC through Fx.
type Resolver struct {
	TodosService *service.TodoService
}

func NewResolver(todos *service.TodoService) *Resolver {
	return &Resolver{TodosService: todos}
}
