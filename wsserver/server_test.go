package wsserver_test

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	appctx "github.com/pivotkernel/gothend/appctx"
	"github.com/pivotkernel/gothend/apperror"
	"github.com/pivotkernel/gothend/config"
	"github.com/pivotkernel/gothend/httpserver"
	"github.com/pivotkernel/gothend/httpserver/echomw"
	"github.com/pivotkernel/gothend/policy"
	"github.com/pivotkernel/gothend/wsserver"
	"go.uber.org/zap"
)

// denyPolicy refuses any request carrying X-Deny — at the upgrade, and on
// every message, since the policy chain runs for both.
type denyPolicy struct{}

func (denyPolicy) Name() string { return "deny" }
func (denyPolicy) Apply(ctx context.Context, info appctx.RequestInfo) (context.Context, error) {
	if info.Param("X-Deny") != "" {
		return ctx, apperror.ErrUnauthenticated
	}
	return ctx, nil
}

type echoIn struct {
	Text string `json:"text" validate:"required,max=10"`
}

type testHandler struct {
	connected    chan string
	disconnected chan string
	rejectAll    bool
}

func (h *testHandler) Routes(r *wsserver.Routes) {
	r.On("echo", wsserver.Handle(func(ctx context.Context, c *wsserver.Conn, in echoIn) (echoIn, error) {
		return in, nil
	}))
	r.On("join", wsserver.Handle(func(ctx context.Context, c *wsserver.Conn, room string) (any, error) {
		c.Join(room)
		return nil, nil
	}))
	r.On("boom", func(context.Context, *wsserver.Conn, jsontext.Value) (any, error) {
		panic("handler exploded")
	})
	r.On("fail", func(context.Context, *wsserver.Conn, jsontext.Value) (any, error) {
		return nil, errors.New("pq: connection refused") // unclassified → must not leak
	})
	r.On("whoami", func(ctx context.Context, c *wsserver.Conn, _ jsontext.Value) (any, error) {
		return map[string]string{"conn": c.ID(), "request": appctx.RequestID(ctx)}, nil
	})
}

func (h *testHandler) OnConnect(_ context.Context, c *wsserver.Conn) error {
	if h.rejectAll {
		return apperror.ErrForbidden
	}
	if h.connected != nil {
		h.connected <- c.ID()
	}
	return nil
}

func (h *testHandler) OnDisconnect(_ context.Context, c *wsserver.Conn) {
	if h.disconnected != nil {
		h.disconnected <- c.ID()
	}
}

type harness struct {
	url string
	hub *wsserver.Hub
	srv *httptest.Server
}

func newHarness(t *testing.T, h *testHandler, mutate ...func(*config.Config)) *harness {
	t.Helper()
	cfg := &config.Config{
		App: &config.App{Name: "ws-test", Environment: config.Testing},
		API: config.APIConfig{BasePath: "/api"},
	}
	for _, m := range mutate {
		m(cfg)
	}
	chain := policy.NewChain(policy.ChainParams{Policies: []policy.Policy{denyPolicy{}}})
	e := httpserver.NewEcho()
	echomw.NewMiddleware(e, cfg, zap.NewNop(), chain).Register()

	hub := wsserver.NewHub(wsserver.HubParams{Log: zap.NewNop()})
	server, err := wsserver.NewServer(wsserver.Params{
		App: e, Cfg: cfg, Hub: hub, Chain: chain, Log: zap.NewNop(),
		Handlers: []wsserver.Handler{h},
	})
	if err != nil {
		t.Fatal(err)
	}
	server.Register(context.Background())

	srv := httptest.NewUnstartedServer(e)
	// Far shorter than any test's socket lifetime: proves the server's own
	// deadlines do not reach the hijacked connection.
	srv.Config.ReadTimeout = 300 * time.Millisecond
	srv.Config.WriteTimeout = 300 * time.Millisecond
	srv.Start()
	t.Cleanup(srv.Close)
	return &harness{url: "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/ws", hub: hub, srv: srv}
}

func (h *harness) dial(t *testing.T, header http.Header) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, h.url, &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.CloseNow() })
	return c
}

func send(t *testing.T, c *websocket.Conn, raw string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.Write(ctx, websocket.MessageText, []byte(raw)); err != nil {
		t.Fatal(err)
	}
}

func recv(t *testing.T, c *websocket.Conn) wsserver.Message {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, data, err := c.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var msg wsserver.Message
	if err := json.Unmarshal(data, &msg); err != nil {
		t.Fatalf("%s: %v", data, err)
	}
	return msg
}

func TestRequestReplyAndErrorClassification(t *testing.T) {
	h := newHarness(t, &testHandler{})
	c := h.dial(t, nil)

	send(t, c, `{"id":"1","type":"echo","data":{"text":"hi"}}`)
	if got := recv(t, c); got.ID != "1" || got.Error != nil || string(got.Data) != `{"text":"hi"}` {
		t.Fatalf("echo reply = %+v (%s)", got, got.Data)
	}

	for _, tt := range []struct {
		name, frame string
		code        int
	}{
		{"validation", `{"id":"2","type":"echo","data":{"text":""}}`, apperror.ErrValidationError.ErrorCode},
		{"bad data shape", `{"id":"3","type":"echo","data":[1]}`, apperror.ErrBadRequest.ErrorCode},
		{"unknown type", `{"id":"4","type":"nope"}`, apperror.ErrRouteNotFound.ErrorCode},
		{"not an envelope", `[]`, apperror.ErrBadRequest.ErrorCode},
		{"panic", `{"id":"5","type":"boom"}`, apperror.ErrUnknownError.ErrorCode},
		{"unclassified", `{"id":"6","type":"fail"}`, apperror.ErrUnknownError.ErrorCode},
		{"policy per message", `{"id":"7","type":"echo","data":{"text":"x"}}`, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			send(t, c, tt.frame)
			got := recv(t, c)
			if tt.code == 0 {
				if got.Error != nil {
					t.Fatalf("unexpected error %+v", got.Error)
				}
				return
			}
			if got.Error == nil || got.Error.Code != tt.code {
				t.Fatalf("reply = %+v, want error code %d", got, tt.code)
			}
			if strings.Contains(got.Error.Message, "pq:") || strings.Contains(got.Error.Message, "exploded") {
				t.Fatalf("internal detail leaked: %q", got.Error.Message)
			}
		})
	}

	// The connection survives every failure above.
	send(t, c, `{"id":"8","type":"echo","data":{"text":"still"}}`)
	if got := recv(t, c); got.Error != nil {
		t.Fatalf("connection degraded: %+v", got)
	}
}

// Every message is its own request: a fresh request ID, distinct from the
// connection's, even when the upgrade carried an inbound X-Request-Id.
func TestEachMessageGetsItsOwnRequestID(t *testing.T) {
	h := newHarness(t, &testHandler{})
	c := h.dial(t, http.Header{appctx.HeaderRequestID: {"01234567-89ab-7def-8000-000000000000"}})

	ids := map[string]bool{}
	var conn string
	for i := range 2 {
		send(t, c, `{"id":"x","type":"whoami"}`)
		var who map[string]string
		if err := json.Unmarshal(recv(t, c).Data, &who); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			conn = who["conn"]
		}
		ids[who["request"]] = true
		if who["request"] == who["conn"] {
			t.Fatal("message reused the connection's request id")
		}
	}
	if conn != "01234567-89ab-7def-8000-000000000000" {
		t.Fatalf("connection id = %q, want the adopted upgrade id", conn)
	}
	if len(ids) != 2 {
		t.Fatalf("message ids not unique: %v", ids)
	}
}

func TestBroadcastReachesOnlyRoomMembers(t *testing.T) {
	h := newHarness(t, &testHandler{})
	member, other := h.dial(t, nil), h.dial(t, nil)

	send(t, member, `{"id":"j","type":"join","data":"news"}`)
	recv(t, member) // join ack

	if err := h.hub.Broadcast(context.Background(), "news", "headline", map[string]string{"t": "hello"}); err != nil {
		t.Fatal(err)
	}
	if got := recv(t, member); got.Type != "headline" || got.ID != "" || string(got.Data) != `{"t":"hello"}` {
		t.Fatalf("member got %+v", got)
	}

	// The other connection must see its own reply next, not the broadcast.
	send(t, other, `{"id":"o","type":"echo","data":{"text":"mine"}}`)
	if got := recv(t, other); got.ID != "o" {
		t.Fatalf("non-member received %+v", got)
	}
}

// The HTTP server's 300ms Read/WriteTimeout must not reach the socket.
func TestSocketOutlivesHTTPServerDeadlines(t *testing.T) {
	h := newHarness(t, &testHandler{})
	c := h.dial(t, nil)
	time.Sleep(800 * time.Millisecond)
	send(t, c, `{"id":"late","type":"echo","data":{"text":"alive"}}`)
	if got := recv(t, c); got.ID != "late" || got.Error != nil {
		t.Fatalf("after server deadlines: %+v", got)
	}
}

func TestHandshakeRefusals(t *testing.T) {
	h := newHarness(t, &testHandler{})
	ctx := context.Background()

	// Policies run in the HTTP chain before the upgrade, so refusal is a plain
	// HTTP status and no socket is ever opened.
	_, resp, err := websocket.Dial(ctx, h.url, &websocket.DialOptions{HTTPHeader: http.Header{"X-Deny": {"1"}}})
	if err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("denied upgrade: err=%v resp=%v", err, resp)
	}

	// Cross-origin browsers are refused unless the origin is allowed.
	_, resp, err = websocket.Dial(ctx, h.url, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"https://evil.example"}}})
	if err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("foreign origin: err=%v resp=%v", err, resp)
	}

	allowed := newHarness(t, &testHandler{}, func(cfg *config.Config) {
		cfg.WebSocket.AllowedOrigins = []string{"app.example"}
	})
	allowed.dial(t, http.Header{"Origin": {"https://app.example"}})

	// A plain GET is not an upgrade.
	plain, err := http.Get(h.srv.URL + "/api/ws")
	if err != nil {
		t.Fatal(err)
	}
	plain.Body.Close()
	if plain.StatusCode != http.StatusUpgradeRequired {
		t.Fatalf("plain GET = %d", plain.StatusCode)
	}
}

func TestConnectHooksAndShutdown(t *testing.T) {
	handler := &testHandler{connected: make(chan string, 1), disconnected: make(chan string, 1)}
	h := newHarness(t, handler)
	c := h.dial(t, nil)

	id := <-handler.connected
	if h.hub.Connections() != 1 {
		t.Fatalf("connections = %d", h.hub.Connections())
	}

	// Shutdown tells clients to reconnect elsewhere rather than dropping them.
	// The client reads concurrently, as a real one would, so the close
	// handshake completes instead of waiting out its timeout.
	readErr := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _, err := c.Read(ctx)
		readErr <- err
	}()
	started := time.Now()
	if err := wsserver.StopHub(h.hub)(context.Background()); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("shutdown took %v with a responsive client", elapsed)
	}
	if err := <-readErr; websocket.CloseStatus(err) != websocket.StatusGoingAway {
		t.Fatalf("close status = %v (%v)", websocket.CloseStatus(err), err)
	}
	select {
	case got := <-handler.disconnected:
		if got != id {
			t.Fatalf("disconnect hook for %q, want %q", got, id)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("disconnect hook did not run")
	}
}

func TestConnectHookRejection(t *testing.T) {
	h := newHarness(t, &testHandler{rejectAll: true})
	c := h.dial(t, nil)
	if got := recv(t, c); got.Error == nil || got.Error.Code != apperror.ErrForbidden.ErrorCode {
		t.Fatalf("rejection frame = %+v", got)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, _, err := c.Read(ctx); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("close status = %v", websocket.CloseStatus(err))
	}
}

func TestDuplicateMessageTypeFailsStartup(t *testing.T) {
	_, err := wsserver.NewServer(wsserver.Params{
		Cfg: &config.Config{}, Log: zap.NewNop(),
		Handlers: []wsserver.Handler{&testHandler{}, &testHandler{}},
	})
	if err == nil {
		t.Fatal("expected duplicate registration error")
	}
}
