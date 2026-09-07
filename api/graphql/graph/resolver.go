package graph

import (
	"sync"

	"github.com/pivotkernel/gothend/api/graphql/graph/model"
)

// Resolver holds dependencies shared by all GraphQL resolvers. Replace the
// process-local todo store with an injected service for persistent storage.
type Resolver struct {
	mu    sync.RWMutex
	todos []*model.Todo
}

func NewResolver() *Resolver { return &Resolver{} }
