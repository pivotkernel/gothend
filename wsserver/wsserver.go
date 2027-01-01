// Package wsserver adds a WebSocket transport to the shared HTTP server.
//
// One endpoint — API_BASE_PATH + WS_PATH, "/api/ws" by default — carries JSON
// messages routed by type:
//
//	→ {"id": "1", "type": "todo.create", "data": {"text": "hi"}}
//	← {"id": "1", "type": "todo.create", "data": {"id": "…", "text": "hi"}}
//	← {"id": "2", "type": "todo.create", "error": {"code": -2, "message": "…"}}
//	← {"type": "todo.created", "data": {…}}          server push: no id
//
// The transport follows the same contract as HTTP, gRPC and GraphQL:
//
//   - The upgrade is an ordinary HTTP request, so it passes through the whole
//     HTTP chain first. CORS, rate limiting and every policy (authentication,
//     tenancy) can refuse the handshake with a normal HTTP error before a
//     socket exists.
//   - Each message then gets its own request context: a fresh request ID, the
//     policy chain re-applied, the shared request timeout, panic recovery,
//     error classification through apperror.Resolve, and one structured log
//     line. A validation error is code -2 here exactly as it is over REST.
//
// Messages on one connection are handled in order, one at a time. A handler
// that needs to do slow work should reply quickly and push the result later
// with Conn.Send or Hub.Broadcast.
//
// Requires gothend.HTTP(). Broadcasts stay within one process unless a
// cross-replica Broker is provided — see RedisBroker.
package wsserver

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"reflect"
	"sync"

	"github.com/go-playground/validator/v10"
	"github.com/pivotkernel/gothend/apperror"
	"go.uber.org/fx"
)

// Message is the wire envelope in both directions.
type Message struct {
	// ID correlates a reply with its request. Clients set it when they want a
	// reply; server pushes leave it empty.
	ID string `json:"id,omitzero"`

	// Type routes the message to a handler, and names a pushed event.
	Type string `json:"type"`

	Data  jsontext.Value `json:"data,omitzero"`
	Error *Error         `json:"error,omitzero"`
}

// Error is the failure half of a reply. Code is the application error code —
// the same number REST puts in its envelope and gRPC in x-error-code.
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// HandlerFunc handles one message type. A non-nil result is sent back as the
// reply's data when the client supplied an id; an error is always sent back.
type HandlerFunc func(ctx context.Context, c *Conn, data jsontext.Value) (any, error)

// Handler declares the message types a feature handles.
//
//	func (h *Handler) Routes(r *wsserver.Routes) {
//	    r.On("todo.create", wsserver.Handle(h.create))
//	}
//
// A Handler may also implement ConnectHook and DisconnectHook.
type Handler interface {
	Routes(r *Routes)
}

// ConnectHook runs once a socket is open, before any message is read.
// Returning an error sends it as an error frame and closes the connection.
type ConnectHook interface {
	OnConnect(ctx context.Context, c *Conn) error
}

// DisconnectHook runs after a connection has closed, for cleanup.
type DisconnectHook interface {
	OnDisconnect(ctx context.Context, c *Conn)
}

// TagHandler is the Fx group handlers are collected from.
const TagHandler = `group:"ws-handlers"`

// ProvideHandler registers a Handler constructor, mirroring
// router.ProvideFor and grpcserver.ProvideHandler.
func ProvideHandler(constructor any) fx.Option {
	return fx.Provide(fx.Annotate(constructor, fx.As(new(Handler)), fx.ResultTags(TagHandler)))
}

// Routes collects message-type handlers.
type Routes struct {
	handlers map[string]HandlerFunc
	err      error
}

// On registers fn for a message type. Registering a type twice is a startup
// error — two features silently fighting over one type is never intended.
func (r *Routes) On(msgType string, fn HandlerFunc) {
	if r.handlers == nil {
		r.handlers = map[string]HandlerFunc{}
	}
	if _, exists := r.handlers[msgType]; exists && r.err == nil {
		r.err = fmt.Errorf("wsserver: message type %q registered twice", msgType)
	}
	r.handlers[msgType] = fn
}

var validate = sync.OnceValue(func() *validator.Validate {
	return validator.New(validator.WithRequiredStructEnabled())
})

// Handle adapts a typed function into a HandlerFunc: it decodes data into In,
// runs `validate` struct tags on it, and returns Out as the reply. Decoding
// and validation failures classify as bad_request and validation_error, the
// same codes REST returns for the same mistakes.
func Handle[In, Out any](fn func(ctx context.Context, c *Conn, in In) (Out, error)) HandlerFunc {
	return func(ctx context.Context, c *Conn, data jsontext.Value) (any, error) {
		var in In
		if len(data) > 0 {
			if err := json.Unmarshal(data, &in); err != nil {
				return nil, apperror.NewError(apperror.ErrBadRequest,
					apperror.Message("data does not match the expected shape"), apperror.Join(err))
			}
		}
		if isStruct(in) {
			if err := validate().Struct(in); err != nil {
				return nil, err
			}
		}
		return fn(ctx, c, in)
	}
}

func isStruct(v any) bool {
	t := reflect.TypeOf(v)
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t != nil && t.Kind() == reflect.Struct
}

func encode(msg Message) ([]byte, error) {
	return json.Marshal(msg)
}

func encodeData(v any) (jsontext.Value, error) {
	if v == nil {
		return nil, nil
	}
	return json.Marshal(v)
}
