package graphql

import (
	gqlgraphql "github.com/99designs/gqlgen/graphql"
	"github.com/pivotkernel/gothend/examples/todo/api/graphql/graph"
	"go.uber.org/fx"
)

// Module provides this service's schema. gothend.GraphQL() mounts whatever
// graphql.ExecutableSchema is in the container, with the framework's limits,
// error presenter and logging already applied.
func Module() fx.Option {
	return fx.Module("graphql-api",
		fx.Provide(graph.NewResolver, NewSchema),
	)
}

func NewSchema(r *graph.Resolver) gqlgraphql.ExecutableSchema {
	return graph.NewExecutableSchema(graph.Config{Resolvers: r})
}
