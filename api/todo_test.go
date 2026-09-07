package api

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	graphqlapi "github.com/pivotkernel/gothend/api/graphql"
	grpcapi "github.com/pivotkernel/gothend/api/grpc"
	v1 "github.com/pivotkernel/gothend/api/v1"
	"github.com/pivotkernel/gothend/app/dto"
	appgrpc "github.com/pivotkernel/gothend/app/grpc"
	"github.com/pivotkernel/gothend/app/router"
	"github.com/pivotkernel/gothend/app/service"
	"github.com/pivotkernel/gothend/internal/config"
	pb "github.com/pivotkernel/gothend/proto/todo/v1"
	"go.uber.org/fx"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// Exercise real Fx modules and protobuf serialization, without external storage
// or TCP ports, to prove that all transports share one application service.
func TestSharedTodosAcrossTransports(t *testing.T) {
	e := echo.New()
	transport := grpc.NewServer()
	defer transport.Stop()
	cfg := &config.Config{
		API:     config.APIConfig{BasePath: "/api", V1: config.APIVersioning{Enable: true, BasePath: "/v1"}},
		GraphQL: config.GraphQLConfig{Enable: true},
	}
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

	// All transports reject the same invalid application input.
	if code := request(http.MethodPost, "/api/v1/todos", `{"text":" "}`, nil); code != 400 {
		t.Fatalf("REST validation status: %d", code)
	}
	request(http.MethodPost, "/api/graphql", `{"query":"mutation { createTodo(input: {text: \" \"}) { id } }"}`, &graph)
	if len(graph.Errors) == 0 {
		t.Fatal("GraphQL accepted blank text")
	}
	if _, err := client.CreateTodo(ctx, &pb.CreateTodoRequest{Text: " "}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("gRPC validation: %v", err)
	}
}
