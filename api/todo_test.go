package api

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	graphqlapi "github.com/pivotkernel/gothend/api/graphql"
	grpcapi "github.com/pivotkernel/gothend/api/grpc"
	v1 "github.com/pivotkernel/gothend/api/v1"
	appctx "github.com/pivotkernel/gothend/app/context"
	"github.com/pivotkernel/gothend/app/dto"
	apperror "github.com/pivotkernel/gothend/app/errors"
	appgrpc "github.com/pivotkernel/gothend/app/grpc"
	"github.com/pivotkernel/gothend/app/middleware"
	"github.com/pivotkernel/gothend/app/middleware/echomw"
	"github.com/pivotkernel/gothend/app/middleware/grpcmw"
	"github.com/pivotkernel/gothend/app/router"
	"github.com/pivotkernel/gothend/app/service"
	"github.com/pivotkernel/gothend/internal/config"
	httpecho "github.com/pivotkernel/gothend/internal/server/http/echo"
	pb "github.com/pivotkernel/gothend/proto/todo/v1"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// Exercise real Fx modules and protobuf serialization, without external storage
// or TCP ports, to prove that all transports share one application service —
// and one request pipeline. Both halves are wired exactly as production wires
// them: echomw and grpcmw over a single middleware.Chain.
func TestSharedTodosAcrossTransports(t *testing.T) {
	cfg := &config.Config{
		App:     &config.App{Name: "todo-test", Environment: config.Testing},
		API:     config.APIConfig{BasePath: "/api", V1: config.APIVersioning{Enable: true, BasePath: "/v1"}},
		GraphQL: config.GraphQLConfig{Enable: true},
	}

	// One chain, two adapters. Anything registered here reaches REST, GraphQL
	// and gRPC alike.
	chain := middleware.NewChain(middleware.ChainParams{
		Policies: []middleware.Policy{middleware.NewDatetimePolicy(zap.NewNop(), cfg)},
	})

	e := httpecho.New()
	echomw.NewMiddleware(e, cfg, zap.NewNop(), chain).Register()

	transport := grpc.NewServer(grpcmw.NewInterceptor(cfg, zap.NewNop(), chain).ServerOptions()...)
	defer transport.Stop()
	type params struct {
		fx.In
		Router   *router.Router
		Handlers []appgrpc.Handler `group:"grpc-handlers"`
	}
	a := fx.New(fx.NopLogger, fx.Supply(e, cfg), fx.Provide(router.NewRouter),
		service.Module(), v1.Module(), graphqlapi.Module(), grpcapi.Module(),
		fx.Invoke(func(p params) {
			p.Router.Register(context.Background())
			for _, handler := range p.Handlers {
				handler.Register(transport)
			}
		}),
	)
	if err := a.Err(); err != nil {
		t.Fatal(err)
	}
	lis := bufconn.Listen(1 << 20)
	defer lis.Close()
	go func() { _ = transport.Serve(lis) }()
	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client := pb.NewTodoServiceClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	request := func(method, path, body string, target any) int {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if target != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), target); err != nil {
				t.Fatalf("decode %s: %v", rec.Body, err)
			}
		}
		return rec.Code
	}
	var rest struct {
		Data dto.Todo `json:"data"`
	}
	if code := request(http.MethodPost, "/api/v1/todos", `{"text":" REST todo "}`, &rest); code != 201 || rest.Data.Text != "REST todo" || rest.Data.ID == "" {
		t.Fatalf("REST create: %d %+v", code, rest)
	}
	var graph struct {
		Data struct {
			CreateTodo dto.Todo   `json:"createTodo"`
			Todos      []dto.Todo `json:"todos"`
		} `json:"data"`
		Errors []json.RawMessage `json:"errors"`
	}
	request(http.MethodPost, "/api/graphql", `{"query":"{ todos { id text done } }"}`, &graph)
	if len(graph.Errors) != 0 || len(graph.Data.Todos) != 1 || graph.Data.Todos[0] != rest.Data {
		t.Fatalf("REST -> GraphQL: %+v", graph)
	}
	request(http.MethodPost, "/api/graphql", `{"query":"mutation { createTodo(input: {text: \"GraphQL todo\"}) { id text done } }"}`, &graph)
	if len(graph.Errors) != 0 || graph.Data.CreateTodo.ID == "" {
		t.Fatalf("GraphQL create: %+v", graph)
	}
	grpcTodo, err := client.CreateTodo(ctx, &pb.CreateTodoRequest{Text: "gRPC todo"})
	if err != nil || grpcTodo.GetId() == "" {
		t.Fatalf("gRPC create: %v %v", grpcTodo, err)
	}
	list, err := client.ListTodos(ctx, &pb.ListTodosRequest{})
	if err != nil || len(list.GetTodos()) != 3 {
		t.Fatalf("gRPC list: %v %v", list, err)
	}
	var all struct {
		Data []dto.Todo `json:"data"`
	}
	request(http.MethodGet, "/api/v1/todos", "", &all)
	if len(all.Data) != 3 {
		t.Fatalf("REST list: %+v", all)
	}
	for i, item := range all.Data {
		got := list.Todos[i]
		if got.GetId() != item.ID || got.GetText() != item.Text || got.GetDone() != item.Done {
			t.Fatalf("protobuf mapping mismatch: %v %+v", got, item)
		}
	}
	request(http.MethodPost, "/api/graphql", `{"query":"{ todos { id text done } }"}`, &graph)
	if len(graph.Errors) != 0 || len(graph.Data.Todos) != 3 || graph.Data.Todos[2].ID != grpcTodo.GetId() {
		t.Fatalf("gRPC -> GraphQL: %+v", graph)
	}

	// One classification, three renderings. service.ErrInvalidTodoText is
	// declared once as an *apperror.Error; nothing in any handler maps it. Each
	// transport must still report the same application error code, or the
	// shared pipeline is not actually shared.
	wantCode := apperror.ErrValidationError.ErrorCode

	var restErr struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if code := request(http.MethodPost, "/api/v1/todos", `{"text":" "}`, &restErr); code != http.StatusBadRequest {
		t.Fatalf("REST validation status: %d", code)
	}
	if restErr.Code != wantCode {
		t.Fatalf("REST error code = %d, want %d", restErr.Code, wantCode)
	}

	var graphErr struct {
		Errors []struct {
			Extensions struct {
				Code   int `json:"code"`
				Status int `json:"status"`
			} `json:"extensions"`
		} `json:"errors"`
	}
	request(http.MethodPost, "/api/graphql", `{"query":"mutation { createTodo(input: {text: \" \"}) { id } }"}`, &graphErr)
	if len(graphErr.Errors) == 0 {
		t.Fatal("GraphQL accepted blank text")
	}
	if got := graphErr.Errors[0].Extensions.Code; got != wantCode {
		t.Fatalf("GraphQL error code = %d, want %d", got, wantCode)
	}
	if got := graphErr.Errors[0].Extensions.Status; got != http.StatusBadRequest {
		t.Fatalf("GraphQL error status = %d, want %d", got, http.StatusBadRequest)
	}

	var trailer metadata.MD
	if _, err := client.CreateTodo(ctx, &pb.CreateTodoRequest{Text: " "}, grpc.Trailer(&trailer)); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("gRPC validation: %v", err)
	}
	if got := trailer.Get("x-error-code"); len(got) == 0 || got[0] != strconv.Itoa(wantCode) {
		t.Fatalf("gRPC error code trailer = %v, want [%d]", got, wantCode)
	}
}

// Correlation is the other half of a shared pipeline: a request ID must be
// issued on both transports, and an inbound one adopted rather than replaced,
// so one filter follows a call across them.
func TestRequestIDSpansTransports(t *testing.T) {
	cfg := &config.Config{
		App: &config.App{Name: "id-test", Environment: config.Testing},
		API: config.APIConfig{BasePath: "/api", V1: config.APIVersioning{Enable: true, BasePath: "/v1"}},
	}
	chain := middleware.NewChain(middleware.ChainParams{})

	e := httpecho.New()
	echomw.NewMiddleware(e, cfg, zap.NewNop(), chain).Register()
	e.GET("/echo-id", func(c *echo.Context) error {
		return c.String(http.StatusOK, appctx.RequestID(c.Request().Context()))
	})

	const inbound = "01234567-89ab-7def-8000-000000000000"

	// Generated when absent, and surfaced to the caller.
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/echo-id", nil))
	if rec.Body.String() == "" {
		t.Fatal("no request id in handler context")
	}
	if got := rec.Header().Get(appctx.HeaderRequestID); got != rec.Body.String() {
		t.Fatalf("response header %q != handler id %q", got, rec.Body.String())
	}

	// Adopted when supplied.
	req := httptest.NewRequest(http.MethodGet, "/echo-id", nil)
	req.Header.Set(appctx.HeaderRequestID, inbound)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Body.String() != inbound {
		t.Fatalf("http id = %q, want the inbound %q", rec.Body.String(), inbound)
	}

	// The gRPC adapter reads the same key out of metadata.
	interceptor := grpcmw.NewInterceptor(cfg, zap.NewNop(), chain)
	grpcCtx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(appctx.HeaderRequestID, inbound))

	var seen string
	if _, err := interceptor.Unary()(grpcCtx, nil,
		&grpc.UnaryServerInfo{FullMethod: "/todo.v1.TodoService/ListTodos"},
		func(ctx context.Context, _ any) (any, error) {
			seen = appctx.RequestID(ctx)
			return nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	if seen != inbound {
		t.Fatalf("grpc id = %q, want the inbound %q", seen, inbound)
	}
}
