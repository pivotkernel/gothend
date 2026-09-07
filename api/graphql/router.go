package graphql

import (
	"context"
	"net/http"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/extension"
	"github.com/99designs/gqlgen/graphql/handler/lru"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"github.com/99designs/gqlgen/graphql/playground"
	"github.com/labstack/echo/v5"
	"github.com/pivotkernel/gothend/api/graphql/graph"
	"github.com/pivotkernel/gothend/app/router"
	"github.com/pivotkernel/gothend/internal/config"
	"github.com/vektah/gqlparser/v2/ast"
	"go.uber.org/fx"
)

var Module = fx.Module("graphql-api",
	fx.Provide(graph.NewResolver),
	router.AddRouter(NewRouter),
)

type Router struct {
	app      *echo.Echo
	cfg      *config.Config
	resolver *graph.Resolver
}

var _ router.AppRouter = (*Router)(nil)

func NewRouter(app *echo.Echo, cfg *config.Config, resolver *graph.Resolver) *Router {
	return &Router{app: app, cfg: cfg, resolver: resolver}
}

func (r *Router) Register(_ context.Context) {
	if !r.cfg.GraphQL.Enable {
		return
	}
	srv := handler.New(graph.NewExecutableSchema(graph.Config{Resolvers: r.resolver}))
	srv.AddTransport(transport.Options{})
	srv.AddTransport(transport.GET{})
	srv.AddTransport(transport.POST{})
	srv.SetQueryCache(lru.New[*ast.QueryDocument](1000))
	srv.Use(extension.FixedComplexityLimit(100))
	if r.cfg.GraphQL.Playground {
		srv.Use(extension.Introspection{})
	}
	endpoint := r.cfg.API.BasePath + "/graphql"
	serve := func(c *echo.Context) error {
		c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, 1<<20)
		srv.ServeHTTP(c.Response(), c.Request())
		return nil
	}
	r.app.Match([]string{http.MethodGet, http.MethodPost, http.MethodOptions}, endpoint, serve)
	if r.cfg.GraphQL.Playground {
		ui := playground.Handler("GraphQL", endpoint)
		r.app.GET(endpoint+"/playground", func(c *echo.Context) error {
			// GraphiQL uses inline scripts/styles and pinned CDN assets. Override the
			// global default-src policy only on this explicitly enabled UI route.
			c.Response().Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline' https://cdn.jsdelivr.net; style-src 'self' 'unsafe-inline' https://cdn.jsdelivr.net; img-src 'self' data:; font-src 'self' https://cdn.jsdelivr.net; connect-src 'self'")
			ui.ServeHTTP(c.Response(), c.Request())
			return nil
		})
	}
}
