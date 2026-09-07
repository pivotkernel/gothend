// Package grpcmw adapts the shared request pipeline to gRPC.
//
// It is the mirror image of app/middleware/echomw: the same appctx.Start /
// policy chain / Fail / Finish sequence, expressed in gRPC's primitives instead
// of Echo's. Nothing about request identity, error classification or log shape
// is re-decided here — that all lives in app/context and app/middleware, so a
// call into TodoService produces a log line a REST call can be correlated with.
package grpcmw

import (
	"context"
	"net"
	"strconv"

	appctx "github.com/pivotkernel/gothend/app/context"
	"github.com/pivotkernel/gothend/app/middleware"
	"github.com/pivotkernel/gothend/internal/config"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
)

const (
	// protocol is the value reported in the shared log line's protocol field.
	protocol = "grpc"

	// headerErrorCode carries the application error code back to the caller as
	// trailing metadata, giving gRPC clients the same discriminator REST
	// clients read from the envelope's "code" field.
	headerErrorCode = "x-error-code"

	// maxRecvMsgSize is the gRPC counterpart of Echo's BodyLimit. gRPC's own
	// default is 4 MiB; this matches the HTTP edge's 2 MiB so a payload cap is
	// not accidentally transport-dependent.
	maxRecvMsgSize = 2 << 20
)

// Interceptor holds the gRPC-side wiring of the shared pipeline.
type Interceptor struct {
	cfg   *config.Config
	log   *zap.Logger
	chain *middleware.Chain
}

func NewInterceptor(cfg *config.Config, log *zap.Logger, chain *middleware.Chain) *Interceptor {
	return &Interceptor{cfg: cfg, log: log, chain: chain}
}

// ServerOptions is everything the gRPC server needs from this package: the two
// interceptors that run the shared pipeline, plus the transport-only limits
// that have no cross-protocol meaning.
func (i *Interceptor) ServerOptions() []grpc.ServerOption {
	return []grpc.ServerOption{
		grpc.ChainUnaryInterceptor(i.Unary()),
		grpc.ChainStreamInterceptor(i.Stream()),
		grpc.MaxRecvMsgSize(maxRecvMsgSize),
	}
}

// Unary runs the shared pipeline around a unary RPC.
func (i *Interceptor) Unary() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (resp any, err error) {
		reqInfo := RequestInfo(ctx, info.FullMethod)

		rctx, rc := appctx.Start(ctx, i.cfg, reqInfo)
		// Best-effort: fails only if headers are already sent, which cannot
		// have happened before the handler runs.
		_ = grpc.SetHeader(rc, metadata.Pairs(appctx.HeaderRequestID, rctx.ID()))

		// Echo enforces DefaultRequestTimeout as middleware; gRPC has no
		// equivalent hook, so apply the same budget as a deadline here. A
		// caller that set a shorter one of its own still wins.
		rc, cancel := withTimeout(rc)
		defer cancel()

		// recover() only reports a panic when invoked directly by the deferred
		// function, which is why it stays here rather than inside app/context.
		defer func() {
			if rvr := recover(); rvr != nil {
				resp, err = nil, rctx.Panic(rvr)
			}
			err = i.finish(rc, rctx, err)
		}()

		pctx, perr := i.chain.Apply(rc, reqInfo)
		if perr != nil {
			return nil, perr
		}

		return next(pctx, req)
	}
}

// Stream runs the shared pipeline around a streaming RPC.
//
// The log line is emitted once per stream, not per message: a message-level
// hook would need a wrapped ServerStream and would drown the log in one line
// per frame.
func (i *Interceptor) Stream() grpc.StreamServerInterceptor {
	return func(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, next grpc.StreamHandler) (err error) {
		ctx := stream.Context()
		reqInfo := RequestInfo(ctx, info.FullMethod)

		rctx, rc := appctx.Start(ctx, i.cfg, reqInfo)
		_ = stream.SetHeader(metadata.Pairs(appctx.HeaderRequestID, rctx.ID()))

		defer func() {
			if rvr := recover(); rvr != nil {
				err = rctx.Panic(rvr)
			}
			err = i.finishStream(stream, rctx, err)
		}()

		// No deadline is imposed on streams: a long-lived subscription is a
		// legitimate shape here, unlike a unary call.
		pctx, perr := i.chain.Apply(rc, reqInfo)
		if perr != nil {
			return perr
		}

		return next(srv, &contextStream{ServerStream: stream, ctx: pctx})
	}
}

// finish records the outcome, emits the log line, and converts the error into a
// wire status. Payloads are deliberately never logged.
func (i *Interceptor) finish(ctx context.Context, rctx *appctx.RequestContext, err error) error {
	perr, st := Resolve(err)

	if perr == nil {
		rctx.SetStatus(st.Code().String())
		rctx.Finish()
		return nil
	}

	rctx.FailWith(perr, err)
	rctx.SetStatus(st.Code().String())
	rctx.Finish()

	_ = grpc.SetTrailer(ctx, metadata.Pairs(headerErrorCode, strconv.Itoa(perr.ErrorCode)))

	return st.Err()
}

func (i *Interceptor) finishStream(stream grpc.ServerStream, rctx *appctx.RequestContext, err error) error {
	perr, st := Resolve(err)

	if perr == nil {
		rctx.SetStatus(st.Code().String())
		rctx.Finish()
		return nil
	}

	rctx.FailWith(perr, err)
	rctx.SetStatus(st.Code().String())
	rctx.Finish()

	stream.SetTrailer(metadata.Pairs(headerErrorCode, strconv.Itoa(perr.ErrorCode)))

	return st.Err()
}

// withTimeout applies the shared request budget unless the caller already
// supplied a tighter deadline.
func withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, middleware.DefaultRequestTimeout)
}

// RequestInfo projects an inbound RPC onto the transport-neutral shape the
// shared pipeline consumes.
//
// Method/Path mirror the HTTP split: Method is the bare RPC name, Path the
// fully-qualified service+method, which is the low-cardinality route identity.
func RequestInfo(ctx context.Context, fullMethod string) appctx.RequestInfo {
	info := appctx.RequestInfo{
		Method:   methodName(fullMethod),
		Path:     fullMethod,
		Protocol: protocol,
	}

	if p, ok := peer.FromContext(ctx); ok && p.Addr != nil {
		if host, _, err := net.SplitHostPort(p.Addr.String()); err == nil {
			info.RemoteIP = host
		} else {
			info.RemoteIP = p.Addr.String()
		}
	}

	if md, ok := metadata.FromIncomingContext(ctx); ok {
		// metadata.MD.Get lowercases its argument, so the canonical HTTP
		// spellings used elsewhere resolve unchanged.
		get := func(key string) string {
			if values := md.Get(key); len(values) > 0 {
				return values[0]
			}
			return ""
		}
		info.Header = get
		info.Host = get(":authority")
	}

	return info
}

// methodName reduces "/todo.v1.TodoService/CreateTodo" to "CreateTodo".
func methodName(fullMethod string) string {
	for i := len(fullMethod) - 1; i >= 0; i-- {
		if fullMethod[i] == '/' {
			return fullMethod[i+1:]
		}
	}
	return fullMethod
}

// contextStream re-exposes a ServerStream with the post-policy context, so
// handlers reading from stream.Context() see what the policy chain produced.
type contextStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s *contextStream) Context() context.Context { return s.ctx }
