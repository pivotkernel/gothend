package graphql

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/labstack/echo/v5"
	echomiddleware "github.com/labstack/echo/v5/middleware"
	"github.com/pivotkernel/gothend/config"
	"github.com/pivotkernel/gothend/examples/todo/api/graphql/graph"
	"github.com/pivotkernel/gothend/examples/todo/app/service"
	"github.com/pivotkernel/gothend/graphqlserver"
)

func testServer(enabled, playground bool) *echo.Echo {
	e := echo.New()
	cfg := &config.Config{API: config.APIConfig{BasePath: "/custom"}, GraphQL: config.GraphQLConfig{Enable: enabled, Playground: playground}}
	// Including the module is what enables GraphQL; "disabled" means not mounted.
	if enabled {
		schema := NewSchema(graph.NewResolver(service.NewTodoService()))
		graphqlserver.NewRouter(e, cfg, schema).Register(context.Background())
	}
	return e
}

type response struct {
	Data struct {
		Hello      string `json:"hello"`
		CreateTodo struct {
			ID, Text string
			Done     bool
		} `json:"createTodo"`
		Todos []struct {
			ID, Text string
			Done     bool
		} `json:"todos"`
	} `json:"data"`
	Errors []json.RawMessage `json:"errors"`
}

func execute(t *testing.T, e *echo.Echo, query string, variables map[string]any) response {
	t.Helper()
	body, err := json.Marshal(map[string]any{"query": query, "variables": variables})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/custom/graphql", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	var result response
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("status %d: %s: %v", rec.Code, rec.Body, err)
	}
	return result
}

func TestQueriesAndMutation(t *testing.T) {
	e := testServer(true, false)
	res := execute(t, e, `query($name: String!) { hello(name: $name) todos { id } }`, map[string]any{"name": "Gothend"})
	if len(res.Errors) != 0 || res.Data.Hello != "Hello, Gothend!" || res.Data.Todos == nil || len(res.Data.Todos) != 0 {
		t.Fatalf("unexpected result: %+v", res)
	}
	res = execute(t, e, `mutation($input: NewTodo!) { createTodo(input: $input) { id text done } }`, map[string]any{"input": map[string]any{"text": " Try gqlgen "}})
	todo := res.Data.CreateTodo
	if len(res.Errors) != 0 || todo.ID == "" || todo.Text != "Try gqlgen" || todo.Done {
		t.Fatalf("unexpected mutation: %+v", res)
	}
	res = execute(t, e, `{ todos { id text done } }`, nil)
	if len(res.Errors) != 0 || len(res.Data.Todos) != 1 || res.Data.Todos[0].ID != todo.ID {
		t.Fatalf("unexpected todos: %+v", res)
	}
	for _, query := range []string{`{ missingField }`, `mutation { createTodo(input: {text:" "}) { id } }`, `{ __schema { queryType { name } } }`} {
		if res := execute(t, e, query, nil); len(res.Errors) == 0 {
			t.Fatalf("expected errors for %s", query)
		}
	}
	res = execute(t, e, `mutation($input: NewTodo!) { createTodo(input: $input) { id } }`, map[string]any{"input": map[string]any{"text": strings.Repeat("x", 257)}})
	if len(res.Errors) == 0 {
		t.Fatal("expected oversized text validation error")
	}
}

func TestRouteFlagsAndGET(t *testing.T) {
	for _, tt := range []struct {
		enabled, playground bool
		path                string
		status              int
	}{
		{false, false, "/custom/graphql", 404},
		{false, true, "/custom/graphql/playground", 404},
		{true, false, "/custom/graphql/playground", 404},
		{true, true, "/custom/graphql/playground", 200},
		{true, false, "/custom/graphql?query=" + url.QueryEscape(`{ hello }`), 200},
		{true, false, "/custom/graphql?query=" + url.QueryEscape(`mutation { createTodo(input: {text:"bad"}) { id } }`), 406},
	} {
		e := testServer(tt.enabled, tt.playground)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
		if rec.Code != tt.status {
			t.Errorf("%+v: got %d: %s", tt, rec.Code, rec.Body)
		}
	}
	if res := execute(t, testServer(true, true), `{ __schema { queryType { name } } }`, nil); len(res.Errors) != 0 {
		t.Fatalf("introspection: %+v", res)
	}
}

func TestConcurrentTodos(t *testing.T) {
	e := testServer(true, false)
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if res := execute(t, e, `mutation { createTodo(input: {text:"todo"}) { id } }`, nil); len(res.Errors) != 0 {
				t.Errorf("mutation: %+v", res)
			}
			execute(t, e, `{ todos { id text done } }`, nil)
		})
	}
	wg.Wait()
	if res := execute(t, e, `{ todos { id } }`, nil); len(res.Data.Todos) != 20 {
		t.Fatalf("expected 20 todos: %+v", res)
	}
}

func TestPlaygroundSecurityPolicy(t *testing.T) {
	e := testServer(true, true)
	e.Use(echomiddleware.SecureWithConfig(echomiddleware.SecureConfig{ContentSecurityPolicy: "default-src 'self'"}))
	for _, path := range []string{"/custom/graphql/playground", "/custom/graphql?query=" + url.QueryEscape(`{ hello }`)} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		policy := rec.Header().Get("Content-Security-Policy")
		if strings.HasSuffix(path, "/playground") {
			if !strings.Contains(policy, "https://cdn.jsdelivr.net") || !strings.Contains(policy, "'unsafe-inline'") {
				t.Fatalf("playground assets blocked: %s", policy)
			}
		} else if policy != "default-src 'self'" {
			t.Fatalf("endpoint policy changed: %s", policy)
		}
	}
}

func TestRequestLimits(t *testing.T) {
	e := testServer(true, false)
	var query strings.Builder
	query.WriteString("{")
	for i := range 101 {
		fmt.Fprintf(&query, "g%d: hello ", i)
	}
	query.WriteString("}")
	if res := execute(t, e, query.String(), nil); len(res.Errors) == 0 {
		t.Fatal("expected complexity error")
	}
	if res := execute(t, e, `query($name: String!) { hello(name: $name) }`, map[string]any{"name": strings.Repeat("x", 1<<20)}); len(res.Errors) == 0 {
		t.Fatal("expected body size error")
	}
}

func TestProtocolErrorDiagnostics(t *testing.T) {
	for _, tt := range []struct{ query, code, message string }{
		{"{", "GRAPHQL_PARSE_FAILED", "Expected"},
		{"{ missingField }", "GRAPHQL_VALIDATION_FAILED", "Cannot query field"},
	} {
		t.Run(tt.code, func(t *testing.T) {
			body, err := json.Marshal(map[string]string{"query": tt.query})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/custom/graphql", strings.NewReader(string(body)))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			testServer(true, false).ServeHTTP(rec, req)
			var result struct {
				Errors []struct {
					Message    string
					Locations  []json.RawMessage
					Extensions struct {
						Code   string
						Status int
					}
				}
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusUnprocessableEntity || len(result.Errors) == 0 {
				t.Fatalf("status %d: %s", rec.Code, rec.Body)
			}
			got := result.Errors[0]
			if got.Extensions.Code != tt.code || got.Extensions.Status != http.StatusUnprocessableEntity || !strings.Contains(got.Message, tt.message) || len(got.Locations) == 0 {
				t.Fatalf("protocol diagnostic lost: %s", rec.Body)
			}
		})
	}
}
