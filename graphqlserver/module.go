// Package graphqlserver mounts a gqlgen schema on the shared HTTP server.
//
// The schema itself is the service's: gqlgen generates it from the service's
// .graphqls files. The framework owns everything around it — the endpoint, the
// complexity limit, error presentation through apperror.Resolve, panic
// recovery and the operation name on the shared log line — so every service's
// GraphQL behaves the same way.
//
//	gothend.GraphQL(),
//	fx.Provide(func(r *graph.Resolver) graphql.ExecutableSchema {
//	    return graph.NewExecutableSchema(graph.Config{Resolvers: r})
//	}),
//
// Requires gothend.HTTP().
package graphqlserver

import (
	"context"
	"net/http"

	"github.com/99designs/gqlgen/graphql"
	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/extension"
	"github.com/99designs/gqlgen/graphql/handler/lru"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"github.com/99designs/gqlgen/graphql/playground"
	"github.com/labstack/echo/v5"
	"github.com/pivotkernel/gothend/config"
	"github.com/pivotkernel/gothend/graphqlserver/gqlmw"
	"github.com/pivotkernel/gothend/httpserver/router"
	"github.com/vektah/gqlparser/v2/ast"
	"go.uber.org/fx"
)

// ComplexityLimit caps the work a single operation may request. It is the
// per-operation counterpart of the HTTP edge's BodyLimit: a 1 MiB body cap says
// nothing about how much work the query inside it asks for.
const ComplexityLimit = 100

// maxBodyBytes bounds a GraphQL request body.
const maxBodyBytes = 1 << 20

// Module mounts the provided graphql.ExecutableSchema at
// cfg.API.BasePath + "/graphql", plus the playground when enabled.
func Module() fx.Option {
	return fx.Module("graphql",
		router.AddRouter(NewRouter),
	)
}

type Router struct {
	app    *echo.Echo
	cfg    *config.Config
	schema graphql.ExecutableSchema
}

var _ router.AppRouter = (*Router)(nil)

func NewRouter(app *echo.Echo, cfg *config.Config, schema graphql.ExecutableSchema) *Router {
	return &Router{app: app, cfg: cfg, schema: schema}
}

// NewServer builds the gqlgen handler with the framework's defaults. It is
// exported for tests and for services that mount GraphQL somewhere custom.
func NewServer(schema graphql.ExecutableSchema, introspection bool) *handler.Server {
	srv := handler.New(schema)
	srv.AddTransport(transport.Options{})
	srv.AddTransport(transport.GET{})
	srv.AddTransport(transport.POST{})
	srv.SetQueryCache(lru.New[*ast.QueryDocument](1000))

	// GraphQL rides the Echo chain, so it already has the shared request
	// context, request ID, security headers, rate limit and log line. What it
	// does not inherit is granularity — one POST is N operations over M
	// resolvers — so operation-level concerns are wired here instead.
	srv.Use(extension.FixedComplexityLimit(ComplexityLimit))

	// Names the operation on the shared request, so the HTTP log line reads
	// `path=query Todos` rather than `path=/api/graphql` for every call.
	srv.Use(gqlmw.Extension{})

	// Routes resolver errors through apperror.Resolve, so `extensions.code`
	// here means exactly what `code` means in the REST envelope, and the
	// failure lands on the same structured log line.
	srv.SetErrorPresenter(gqlmw.ErrorPresenter)
	srv.SetRecoverFunc(gqlmw.Recover)
	if introspection {
		srv.Use(extension.Introspection{})
	}
	return srv
}

func (r *Router) Register(_ context.Context) {
	srv := NewServer(r.schema, r.cfg.GraphQL.Playground)
	endpoint := r.cfg.API.BasePath + "/graphql"
	serve := func(c *echo.Context) error {
		c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, maxBodyBytes)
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
