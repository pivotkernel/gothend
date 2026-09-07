package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	appgrpc "github.com/pivotkernel/gothend/app/grpc"
	"github.com/pivotkernel/gothend/app/router"
	"github.com/pivotkernel/gothend/app/service"
	"github.com/pivotkernel/gothend/internal/config"
	"github.com/pivotkernel/gothend/platform/manager"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

// Use the production module selection and real routers without opening listeners
// or connecting storage. Each surface must be independently selectable.
func TestEnabledRouteMounting(t *testing.T) {
	for flags := range 16 {
		t.Run(fmt.Sprintf("admin=%t/v1=%t/graphql=%t/grpc=%t", flags&1 != 0, flags&2 != 0, flags&4 != 0, flags&8 != 0), func(t *testing.T) {
			cfg := &config.Config{
				App: &config.App{Name: "route-test"},
				API: config.APIConfig{
					BasePath: "/custom",
					Admin:    config.AdminConfig{Enable: flags&1 != 0, BasePath: "/ops", Pprof: true},
					V1:       config.APIVersioning{Enable: flags&2 != 0, BasePath: "/v2"},
				},
				GraphQL: config.GraphQLConfig{Enable: flags&4 != 0, Playground: true},
				GRPC:    config.GRPCConfig{Enable: flags&8 != 0},
			}
			e := echo.New()
			var registered struct {
				fx.In
				Router   *router.Router
				Handlers []appgrpc.Handler `group:"grpc-handlers"`
			}
			a := fx.New(
				fx.NopLogger,
				fx.Supply(e, cfg, zap.NewNop()),
				fx.Provide(router.NewRouter, manager.NewDBManager),
				service.Module(),
				fx.Options(enabledModules(cfg)...),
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
				{"/custom/ops/debug/pprof/", cfg.API.Admin.Enable},
				{"/custom/v2/todos", cfg.API.V1.Enable},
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
					want = http.StatusOK
					if route.path == "/custom/ops/health" {
						// Storage is intentionally unconnected in this mounting test.
						want = http.StatusServiceUnavailable
					}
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
