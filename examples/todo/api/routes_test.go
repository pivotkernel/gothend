package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/pivotkernel/gothend/config"
	"github.com/pivotkernel/gothend/grpcserver"
	"github.com/pivotkernel/gothend/httpserver/router"
	"github.com/pivotkernel/gothend/storage"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

// Use the production module selection and real routers without opening listeners
// or connecting storage. Each surface must be independently selectable.
func TestEnabledRouteMounting(t *testing.T) {
	for flags := range 8 {
		t.Run(fmt.Sprintf("admin=%t/graphql=%t/grpc=%t", flags&1 != 0, flags&2 != 0, flags&4 != 0), func(t *testing.T) {
			cfg := &config.Config{
				App: &config.App{Name: "route-test"},
				API: config.APIConfig{
					BasePath: "/custom",
					Admin:    config.AdminConfig{Enable: flags&1 != 0, BasePath: "/ops", Pprof: true},
				},
				GraphQL: config.GraphQLConfig{Enable: flags&2 != 0, Playground: true},
				GRPC:    config.GRPCConfig{Enable: flags&4 != 0},
			}
			e := echo.New()
			var registered struct {
				fx.In
				Router   *router.Router
				Handlers []grpcserver.Handler `group:"grpc-handlers"`
			}
			a := fx.New(
				fx.NopLogger,
				fx.Supply(e, cfg, zap.NewNop()),
				fx.Provide(router.NewRouter, storage.NewManager),
				fx.Options(Surfaces(cfg)...),
				fx.Populate(&registered),
			)
			if err := a.Err(); err != nil {
				t.Fatal(err)
			}

			routes := []struct {
				path    string
				enabled bool
			}{
				{"/custom/ops/health", cfg.API.Admin.Enable},
				{"/custom/ops/health/livez", cfg.API.Admin.Enable},
				{"/custom/ops/health/readyz", cfg.API.Admin.Enable},
				{"/custom/ops/debug/pprof/", cfg.API.Admin.Enable},
				{"/custom/v1/todos", true},
				{"/custom/graphql?query={hello}", cfg.GraphQL.Enable},
				{"/custom/graphql/playground", cfg.GraphQL.Enable},
				{"/api/admin/health", false},
				{"/api/v1/todos", false},
				{"/api/graphql", false},
			}
			check := func(path string, want int) {
				t.Helper()
				rec := httptest.NewRecorder()
				e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
				if rec.Code != want {
					t.Errorf("GET %s: got %d, want %d: %s", path, rec.Code, want, rec.Body)
				}
			}
			for _, route := range routes {
				check(route.path, http.StatusNotFound)
			}

			ctx, cancel := context.WithCancel(context.Background())
			registered.Router.Register(ctx)
			cancel() // Mounted routes outlive the startup context.
			for _, route := range routes {
				want := http.StatusNotFound
				if route.enabled {
					// Includes /readyz: no stores are registered, so it is ready.
					want = http.StatusOK
				}
				check(route.path, want)
			}

			transport := grpc.NewServer()
			defer transport.Stop()
			for _, handler := range registered.Handlers {
				handler.Register(transport)
			}
			services := transport.GetServiceInfo()
			for _, name := range []string{"greeter.v1.Greeter", "todo.v1.TodoService"} {
				if _, mounted := services[name]; mounted != cfg.GRPC.Enable {
					t.Errorf("gRPC %s: mounted=%t, want %t", name, mounted, cfg.GRPC.Enable)
				}
			}
		})
	}
}
