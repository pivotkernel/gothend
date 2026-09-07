package graphql

import (
	"github.com/pivotkernel/gothend/api/graphql/graph"
	"github.com/pivotkernel/gothend/app/router"
	"go.uber.org/fx"
)

func Module() fx.Option {
	return fx.Module("graphql-api",
		fx.Provide(graph.NewResolver),
		router.AddRouter(NewRouter),
	)
}
