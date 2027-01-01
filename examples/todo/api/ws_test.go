package api

import (
	"context"
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/labstack/echo/v5"
	"github.com/pivotkernel/gothend/config"
	"github.com/pivotkernel/gothend/httpserver"
	"github.com/pivotkernel/gothend/httpserver/echomw"
	"github.com/pivotkernel/gothend/httpserver/router"
	"github.com/pivotkernel/gothend/policy"
	"github.com/pivotkernel/gothend/storage"
	"github.com/pivotkernel/gothend/wsserver"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

// A todo created over REST is pushed to WebSocket subscribers: the fourth
// transport shares the application service, and its events, with the others.
func TestTodoCreatedOverRESTIsPushedToSockets(t *testing.T) {
	cfg := &config.Config{
		App:       &config.App{Name: "ws-example", Environment: config.Testing},
		API:       config.APIConfig{BasePath: "/api"},
		WebSocket: config.WebSocketConfig{Enable: true, Path: "/ws"},
	}
	e := httpserver.NewEcho()
	var wired struct {
		fx.In
		Router *router.Router
		Chain  *policy.Chain
	}
	app := fx.New(fx.NopLogger,
		fx.Supply(e, cfg, zap.NewNop()),
		fx.Provide(router.NewRouter, storage.NewManager, policy.NewChain),
		fx.Options(Surfaces(cfg)...),
		fx.Populate(&wired),
	)
	if err := app.Err(); err != nil {
		t.Fatal(err)
	}
	echomw.NewMiddleware(e, cfg, zap.NewNop(), wired.Chain).Register()
	wired.Router.Register(context.Background())
	srv := httptest.NewServer(e)
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/api/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()

	read := func() wsserver.Message {
		t.Helper()
		_, data, err := ws.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var msg wsserver.Message
		if err := json.Unmarshal(data, &msg); err != nil {
			t.Fatal(err)
		}
		return msg
	}

	if err := ws.Write(ctx, websocket.MessageText, []byte(`{"id":"s","type":"todos.subscribe"}`)); err != nil {
		t.Fatal(err)
	}
	if got := read(); got.ID != "s" || got.Error != nil {
		t.Fatalf("subscribe reply = %+v", got)
	}

	res, err := http.Post(srv.URL+"/api/v1/todos", echo.MIMEApplicationJSON, strings.NewReader(`{"text":"from REST"}`))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("REST create = %d", res.StatusCode)
	}

	pushed := read()
	if pushed.Type != "todo.created" || !strings.Contains(string(pushed.Data), `"text":"from REST"`) {
		t.Fatalf("push = %+v (%s)", pushed, pushed.Data)
	}

	// Same validation as every other transport.
	if err := ws.Write(ctx, websocket.MessageText, []byte(`{"id":"bad","type":"todo.create","data":{"text":"  "}}`)); err != nil {
		t.Fatal(err)
	}
	if got := read(); got.Error == nil || got.Error.Code != -2 {
		t.Fatalf("blank text over ws = %+v", got)
	}
}
