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
	"github.com/pivotkernel/gothend/app/middleware/gqlmw"
	"github.com/pivotkernel/gothend/app/router"
	"github.com/pivotkernel/gothend/internal/config"
	"github.com/vektah/gqlparser/v2/ast"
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

	// GraphQL rides the Echo chain, so it already has the shared request
	// context, request ID, security headers, rate limit and log line. What it
	// does not inherit is granularity — one POST is N operations over M
	// resolvers — so operation-level concerns are wired here instead.
	//
	// FixedComplexityLimit is the per-operation counterpart of the HTTP edge's
	// BodyLimit: a 1 MiB body cap says nothing about how much work the query
	// inside it asks for.
	srv.Use(extension.FixedComplexityLimit(100))

	// Names the operation on the shared request, so the HTTP log line reads
	// `path=query Todos` rather than `path=/api/graphql` for every call.
	srv.Use(gqlmw.Extension{})

	// Routes resolver errors through apperror.Resolve, so `extensions.code`
	// here means exactly what `code` means in the REST envelope, and the
	// failure lands on the same structured log line.
	srv.SetErrorPresenter(gqlmw.ErrorPresenter)
	srv.SetRecoverFunc(gqlmw.Recover)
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
