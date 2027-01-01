package wsserver

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/labstack/echo/v5"
	appctx "github.com/pivotkernel/gothend/appctx"
	"github.com/pivotkernel/gothend/apperror"
	"github.com/pivotkernel/gothend/config"
	"github.com/pivotkernel/gothend/httpserver/echomw"
	"github.com/pivotkernel/gothend/httpserver/router"
	"github.com/pivotkernel/gothend/policy"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

// protocol is the value reported in the shared log line's protocol field.
const protocol = "websocket"

// Module mounts the endpoint and provides the *Hub. Requires gothend.HTTP().
func Module() fx.Option {
	return fx.Module("websocket",
		fx.Provide(NewHub),
		router.AddRouter(NewServer),
		fx.Invoke(func(lc fx.Lifecycle, hub *Hub) {
			lc.Append(fx.Hook{OnStart: hub.start, OnStop: hub.stop})
		}),
	)
}

type Params struct {
	fx.In
	App   *echo.Echo
	Cfg   *config.Config
	Hub   *Hub
	Chain *policy.Chain
	Log   *zap.Logger

	Handlers []Handler `group:"ws-handlers"`
}

// Server is the endpoint: it upgrades requests and runs each message through
// the shared pipeline.
type Server struct {
	app   *echo.Echo
	cfg   *config.Config
	hub   *Hub
	chain *policy.Chain
	log   *zap.Logger

	routes     map[string]HandlerFunc
	connect    []ConnectHook
	disconnect []DisconnectHook
}

var _ router.AppRouter = (*Server)(nil)

// NewServer collects every handler's routes. A message type registered by two
// handlers fails startup.
func NewServer(p Params) (*Server, error) {
	routes := &Routes{}
	s := &Server{app: p.App, cfg: p.Cfg, hub: p.Hub, chain: p.Chain, log: p.Log.Named("websocket")}
	for _, h := range p.Handlers {
		h.Routes(routes)
		if hook, ok := h.(ConnectHook); ok {
			s.connect = append(s.connect, hook)
		}
		if hook, ok := h.(DisconnectHook); ok {
			s.disconnect = append(s.disconnect, hook)
		}
	}
	if routes.err != nil {
		return nil, routes.err
	}
	s.routes = routes.handlers
	return s, nil
}

// Endpoint is the path the socket is served on.
func (s *Server) Endpoint() string {
	path := s.cfg.WebSocket.Path
	if path == "" {
		path = "/ws"
	}
	return s.cfg.API.BasePath + path
}

func (s *Server) Register(context.Context) {
	s.app.GET(s.Endpoint(), s.serve)
}

func (s *Server) serve(c *echo.Context) error {
	req := c.Request()

	// The HTTP server's Read/WriteTimeout do not reach the socket: net/http
	// clears connection deadlines when it is hijacked. The middleware that
	// would otherwise bound it (ContextTimeout, gzip) skips upgrades — see
	// echomw.IsWebSocketUpgrade. TestSocketOutlivesHTTPServerDeadlines pins both.
	ws, err := websocket.Accept(c.Response(), req, &websocket.AcceptOptions{
		// Empty means same-origin only.
		OriginPatterns: s.cfg.WebSocket.AllowedOrigins,
	})
	if err != nil {
		// Accept has already written the HTTP error (403 for a foreign origin,
		// 426 for a request that is not an upgrade).
		s.log.Debug("upgrade refused", zap.Error(err))
		return nil
	}
	ws.SetReadLimit(MaxMessageBytes)

	conn := newConn(req.Context(), ws, s.hub, s.messageInfo(c))
	defer conn.Close(websocket.StatusNormalClosure, "")

	for _, hook := range s.connect {
		if err := hook.OnConnect(conn.ctx, conn); err != nil {
			perr := apperror.Resolve(err)
			conn.replyError("", "", perr)
			s.flush(conn)
			conn.Close(websocket.StatusPolicyViolation, perr.Message)
			return nil
		}
	}

	s.hub.add(conn)
	defer s.hub.remove(conn)

	go conn.writeLoop()
	s.readLoop(conn)

	for _, hook := range s.disconnect {
		hook.OnDisconnect(context.WithoutCancel(conn.ctx), conn)
	}
	// The connection's own log line is the upgrade request's, emitted by the
	// HTTP pipeline when this handler returns: status 101, with the
	// connection's lifetime as its latency.
	return nil
}

// messageInfo snapshots the upgrade request for the per-message pipeline.
// Headers and query are copied: the Echo context is recycled after the
// handler returns. The inbound X-Request-Id is hidden so every message gets
// its own ID instead of all adopting the connection's.
func (s *Server) messageInfo(c *echo.Context) appctx.RequestInfo {
	info := echomw.RequestInfo(c)
	header := c.Request().Header.Clone()
	query := c.Request().URL.Query()
	info.Header = func(key string) string {
		if strings.EqualFold(key, appctx.HeaderRequestID) {
			return ""
		}
		return header.Get(key)
	}
	info.Query = query.Get
	info.Method = "MESSAGE"
	info.Protocol = protocol
	return info
}

func (s *Server) readLoop(conn *Conn) {
	for {
		typ, data, err := conn.ws.Read(conn.ctx)
		if err != nil {
			// A close frame, a vanished peer, an oversized message (which
			// coder/websocket answers with 1009 itself) or shutdown.
			return
		}
		if typ != websocket.MessageText {
			conn.replyError("", "", apperror.NewError(apperror.ErrBadRequest,
				apperror.Message("binary frames are not supported; send JSON text")))
			continue
		}
		s.dispatch(conn, data)
	}
}

// dispatch runs one message through the same sequence every adapter uses:
// Start, policies, handler with recover, Fail, render, Finish.
func (s *Server) dispatch(conn *Conn, data []byte) {
	var msg Message
	if err := json.Unmarshal(data, &msg); err != nil || msg.Type == "" {
		conn.replyError("", "", apperror.NewError(apperror.ErrBadRequest,
			apperror.Message(`message must be a JSON object with a "type"`)))
		return
	}

	handler, known := s.routes[msg.Type]
	info := conn.info
	// Path is a log dimension: only registered types, never client-chosen
	// strings, may reach it.
	info.Path = msg.Type
	if !known {
		info.Path = "unknown"
	}

	rctx, ctx := appctx.Start(conn.ctx, s.cfg, info)
	ctx, cancel := context.WithTimeout(ctx, policy.DefaultRequestTimeout)
	defer cancel()

	out, err := s.call(ctx, rctx, conn, info, handler, known, msg)
	if err != nil {
		conn.replyError(msg.ID, msg.Type, rctx.Fail(err))
	} else if msg.ID != "" {
		conn.reply(msg.ID, msg.Type, out)
	}
	rctx.Finish()
}

func (s *Server) call(ctx context.Context, rctx *appctx.RequestContext, conn *Conn, info appctx.RequestInfo,
	handler HandlerFunc, known bool, msg Message) (out any, err error) {
	// recover() only reports a panic when called directly by the deferred
	// function, which is why it stays in the adapter.
	defer func() {
		if rvr := recover(); rvr != nil {
			out, err = nil, rctx.Panic(rvr)
		}
	}()
	if !known {
		return nil, apperror.NewError(apperror.ErrRouteNotFound,
			apperror.Message("unknown message type"))
	}
	// Policies run again per message, not only at the upgrade: a connection
	// can outlive a token, and a request clock must not freeze at connect time.
	pctx, err := s.chain.Apply(ctx, info)
	if err != nil {
		return nil, err
	}
	return handler(pctx, conn, jsontext.Value(msg.Data))
}

// flush gives queued frames a moment to reach the peer before a close.
func (s *Server) flush(conn *Conn) {
	deadline := time.After(writeTimeout)
	for {
		select {
		case frame := <-conn.send:
			ctx, cancel := context.WithTimeout(conn.ctx, writeTimeout)
			_ = conn.ws.Write(ctx, websocket.MessageText, frame)
			cancel()
		case <-deadline:
			return
		default:
			return
		}
	}
}
