// Package context carries the per-request state that every transport shares.
// The transport-shaped wrappers live in
// app/middleware/echomw,
// app/middleware/grpcmw
// app/middleware/gqlmw, and they are deliberately
// thin — they translate their framework's primitives into a RequestInfo
package context

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"runtime/debug"
	"sync"
	"time"
	"uuid"

	apperror "github.com/pivotkernel/gothend/app/errors"
	"github.com/pivotkernel/gothend/internal/config"
	"github.com/pivotkernel/gothend/internal/logger"

	"go.uber.org/zap"
)

// HeaderRequestID is the header (HTTP) or metadata key (gRPC) an inbound
// request may use to supply its own correlation ID. Spelled out rather than
// taken from echo.HeaderXRequestID so this package stays transport-free.
const HeaderRequestID = "X-Request-Id"

// RequestInfo is the transport-shaped half of a request, reduced to the facts
// every protocol can answer. Each adapter builds one of these and hands it to
// Start; everything downstream sees the same shape whether the call arrived
// over HTTP, gRPC or as a GraphQL operation.
type RequestInfo struct {
	// Method is the verb-ish identifier: "POST" for HTTP, the full RPC name for
	// gRPC, the operation type for GraphQL.
	Method string

	// Path is the low-cardinality route identity — an HTTP route template
	// ("/api/v1/examples/:id"), an RPC method, a GraphQL operation name. It is
	// used as a log dimension and a pprof label, so it must never carry
	// per-request values.
	Path string

	// Protocol names the transport: "http/1.1", "grpc", "graphql".
	Protocol string

	RemoteIP string
	Host     string

	// Header looks up an inbound header or metadata value
	Header func(key string) string

	// Query looks up a request-scoped parameter that is not a header — an HTTP
	// query-string value. nil where the transport has no equivalent, which is
	// why policies should read through Param rather than touching this
	// directly.
	Query func(key string) string
}

// Param resolves a request-scoped input from wherever the transport puts it:
// the query string first, then headers/metadata. Policies use this so one
// implementation serves both an HTTP `?mock_date=` and a gRPC `mock_date`
// metadata entry.
func (i RequestInfo) Param(key string) string {
	if i.Query != nil {
		if v := i.Query(key); v != "" {
			return v
		}
	}
	return i.header(key)
}

func (i RequestInfo) header(key string) string {
	if i.Header == nil {
		return ""
	}
	return i.Header(key)
}

// logFields holds per-request observability data accumulated during the
// request lifecycle and flushed in a single log line on completion.
type logFields struct {
	ID        string
	RemoteIP  string
	Host      string
	Method    string
	Path      string
	Protocol  string
	HTTPCode  int
	Status    string
	ErrorCode int
	Latency   time.Duration
	Error     error
	Stack     []byte
}

func (f *logFields) toZapFields() []zap.Field {
	fields := []zap.Field{
		zap.String("id", f.ID),
		zap.String("remote_ip", f.RemoteIP),
		zap.String("host", f.Host),
		zap.String("method", f.Method),
		zap.String("path", f.Path),
		zap.String("protocol", f.Protocol),
		zap.Int("http_code", f.HTTPCode),
		zap.Duration("latency", f.Latency),
	}
	// Present only where the transport has a native status vocabulary of its
	// own — gRPC codes, for instance. HTTP is fully described by http_code.
	if f.Status != "" {
		fields = append(fields, zap.String("status", f.Status))
	}
	if f.ErrorCode != 0 {
		fields = append(fields, zap.Int("error_code", f.ErrorCode))
	}
	if f.Error != nil {
		fields = append(fields, zap.Error(f.Error))
	}
	if len(f.Stack) > 0 {
		fields = append(fields, zap.ByteString("stack", f.Stack))
	}
	return fields
}

type (
	RequestContextKey    struct{}
	RequestContextOption func(*RequestContext)
)

// RequestContext enriches a standard context.Context with per-request state:
// timing, structured log fields, and environment metadata.
type RequestContext struct {
	context.Context
	mu        sync.Mutex // guards mutable log fields
	startTime time.Time
	logFields *logFields
	appEnv    string
}

// Start opens a request: it assigns or adopts a correlation ID, seeds the log
// fields from info, and returns both the RequestContext and a context.Context
// carrying it for handlers to use.
//
// Adapters are expected to defer a closure that recovers, calls Fail on any
// error, and ends with Finish. Recovery deliberately stays in the adapter:
// Go's recover only reports a panic when called directly by the deferred
// function, so it cannot be hidden behind a helper here.
func Start(ctx context.Context, cfg *config.Config, info RequestInfo) (*RequestContext, context.Context) {
	id := info.header(HeaderRequestID)
	if id == "" {
		id = newRequestID()
	}

	rctx := &RequestContext{
		startTime: time.Now(),
		logFields: &logFields{
			ID:       id,
			RemoteIP: info.RemoteIP,
			Host:     info.Host,
			Method:   info.Method,
			Path:     info.Path,
			Protocol: info.Protocol,
		},
	}
	if cfg != nil && cfg.App != nil {
		rctx.appEnv = cfg.App.Environment
	}

	rctx.Context = context.WithValue(ctx, RequestContextKey{}, rctx)
	return rctx, rctx
}

// ID returns the correlation ID for this request. Adapters echo it back to the
// caller — as the X-Request-Id response header over HTTP, as trailing metadata
// over gRPC.
func (ctx *RequestContext) ID() string { return ctx.logFields.ID }

// Panic records a recovered panic value and normalises it into an error.
//
// Call it from the adapter's deferred closure, where recover() actually works:
//
//	defer func() {
//	    if rvr := recover(); rvr != nil {
//	        err = rctx.Panic(rvr)
//	    }
//	    ...
//	}()
func (ctx *RequestContext) Panic(rvr any) error {
	// Capture the stack only on genuine panics — a plain error return should not
	// drag a traceback into the log line.
	stack := debug.Stack()
	ctx.mu.Lock()
	ctx.logFields.Stack = stack
	ctx.mu.Unlock()

	if err, ok := rvr.(error); ok {
		return err
	}
	return fmt.Errorf("panic: %v", rvr)
}

// Fail classifies err, records it on the request, and returns the resolved
// *apperror.Error for the adapter to render in its own wire format.
//
// Every transport funnels its errors through here, which is what keeps error
// codes, HTTP statuses and log shape identical across them.
func (ctx *RequestContext) Fail(err error) *apperror.Error {
	return ctx.FailWith(apperror.Resolve(err), err)
}

// FailWith is Fail for adapters that classify an error themselves.
//
// gRPC needs this: an error already carrying a *status.Status is authoritative
// about its own code, and re-running it through apperror.Resolve would flatten
// an InvalidArgument into an unknown 500. The adapter derives the *apperror.Error
// from the status and passes both halves in, so the log line still gets an HTTP
// code and an error code.
func (ctx *RequestContext) FailWith(perr *apperror.Error, cause error) *apperror.Error {
	if perr == nil {
		return nil
	}

	ctx.mu.Lock()
	defer ctx.mu.Unlock()
	// Keep the first failure in the highest status class. Parallel resolvers
	// must not downgrade a server failure to a later client error.
	if ctx.logFields.Error != nil && ctx.logFields.HTTPCode/100 >= perr.HTTPCode/100 {
		return perr
	}
	ctx.logFields.HTTPCode = perr.HTTPCode
	ctx.logFields.ErrorCode = perr.ErrorCode

	// An unknown error tells the operator nothing on its own, so keep the raw
	// cause attached for the log line. Everything else is already specific, and
	// re-joining would only duplicate the message.
	if perr.ErrorCode == apperror.ErrUnknownError.ErrorCode && cause != nil {
		ctx.logFields.Error = apperror.NewError(perr, apperror.Join(cause))
	} else {
		ctx.logFields.Error = perr
	}

	return perr
}

// HTTPCode reports the status recorded so far, or 0 if nothing has set one yet.
// Adapters use it to tell "the handler succeeded" from "Fail already ran".
func (ctx *RequestContext) HTTPCode() int {
	ctx.mu.Lock()
	defer ctx.mu.Unlock()
	return ctx.logFields.HTTPCode
}

// SetHTTPCode records the status the transport actually resolved to. On success
// paths, where Fail never runs, the adapter supplies it so the request does not
// log as "unknown status".
func (ctx *RequestContext) SetHTTPCode(code int) {
	ctx.mu.Lock()
	defer ctx.mu.Unlock()
	ctx.logFields.HTTPCode = code
}

// SetStatus records a transport-native status alongside the HTTP code — a gRPC
// code string, say. Optional; HTTP leaves it empty.
func (ctx *RequestContext) SetStatus(status string) {
	ctx.mu.Lock()
	defer ctx.mu.Unlock()
	ctx.logFields.Status = status
}

// SetPath overwrites the route identity. Useful where the adapter only learns
// it after Start — a GraphQL operation name is not known until the query is
// parsed, well after the HTTP request began.
func (ctx *RequestContext) SetPath(path string) {
	ctx.mu.Lock()
	defer ctx.mu.Unlock()
	ctx.logFields.Path = path
}

// Finish stamps the latency and emits the request's single log line.
func (ctx *RequestContext) Finish() {
	ctx.mu.Lock()
	if ctx.logFields.HTTPCode == 0 {
		ctx.logFields.HTTPCode = http.StatusOK
	}
	ctx.logFields.Latency = time.Since(ctx.startTime)
	ctx.mu.Unlock()
	ctx.PrintLog()
}

// PrintLog emits a single structured log line whose level reflects the
// response status code (or panic, if recovery occurred).
func (ctx *RequestContext) PrintLog() {
	ctx.mu.Lock()
	snapshot := *ctx.logFields
	ctx.mu.Unlock()
	log := logger.G().Named("request")
	fields := snapshot.toZapFields()

	switch {
	case len(snapshot.Stack) != 0:
		log.Error("panic recover", fields...)
	case snapshot.HTTPCode >= 500:
		log.Error("server error", fields...)
	case snapshot.HTTPCode >= 400:
		log.Warn("client error", fields...)
	case snapshot.HTTPCode >= 300:
		log.Warn("redirect", fields...)
	case snapshot.HTTPCode >= 200:
		log.Info("success", fields...)
	case snapshot.HTTPCode >= 100:
		log.Info("informational", fields...)
	default:
		log.Warn("unknown status", fields...)
	}
}

// GetRequestContext retrieves the RequestContext embedded in ctx.
// It checks both direct type assertion and context.Value for the case where
// ctx has been further wrapped downstream.
func GetRequestContext(ctx context.Context) (*RequestContext, error) {
	if rctx, ok := ctx.(*RequestContext); ok {
		return rctx, nil
	}
	if rctx, ok := ctx.Value(RequestContextKey{}).(*RequestContext); ok {
		return rctx, nil
	}
	return nil, errors.New("context does not contain a RequestContext")
}

// MustRequestContext is like GetRequestContext but panics on failure.
// Use only in code paths where the middleware is guaranteed to have run.
func MustRequestContext(ctx context.Context) *RequestContext {
	rctx, err := GetRequestContext(ctx)
	if err != nil {
		panic(err)
	}
	return rctx
}

// RequestID returns the ID assigned to this request, which is also sent back
// in the X-Request-Id response header. Returns "" outside a request.
func RequestID(ctx context.Context) string {
	rctx, err := GetRequestContext(ctx)
	if err != nil {
		return ""
	}
	return rctx.logFields.ID
}

// StartTime returns the time the request was received.
func StartTime(ctx context.Context) time.Time {
	return MustRequestContext(ctx).startTime
}

// SetRequestStatus records the application-level HTTP status on the
// RequestContext so it is reflected in the final log line.
func SetRequestStatus(ctx context.Context, httpCode int) *RequestContext {
	rctx := MustRequestContext(ctx)
	rctx.SetHTTPCode(httpCode)
	return rctx
}

func newRequestID() string {
	return uuid.NewV7().String()
}
