package grpcmw

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	appctx "github.com/pivotkernel/gothend/app/context"
	apperror "github.com/pivotkernel/gothend/app/errors"
	"github.com/pivotkernel/gothend/app/middleware"
	"github.com/pivotkernel/gothend/internal/config"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func testInterceptor(policies ...middleware.Policy) *Interceptor {
	return NewInterceptor(
		&config.Config{App: &config.App{Environment: "test"}},
		zap.NewNop(),
		middleware.NewChain(middleware.ChainParams{Policies: policies}),
	)
}

// fakeStream is the minimum grpc.ServerStream the interceptor touches.
type fakeStream struct {
	grpc.ServerStream
	ctx     context.Context
	trailer metadata.MD
}

func (s *fakeStream) Context() context.Context    { return s.ctx }
func (s *fakeStream) SetHeader(metadata.MD) error { return nil }
func (s *fakeStream) SetTrailer(md metadata.MD)   { s.trailer = md }

// A panic must become a generic Internal status with the panic value nowhere
// near the wire.
func TestPanicRecovery(t *testing.T) {
	i := testInterceptor()

	_, err := i.Unary()(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/svc/Panic"},
		func(context.Context, any) (any, error) { panic("secret") })

	if got := status.Code(err); got != codes.Internal {
		t.Fatalf("unary code = %v, want Internal", got)
	}
	if msg := status.Convert(err).Message(); msg != apperror.ErrUnknownError.Message {
		t.Fatalf("unary message = %q, want %q", msg, apperror.ErrUnknownError.Message)
	}
	if strings.Contains(status.Convert(err).Message(), "secret") {
		t.Fatal("panic value leaked to the client")
	}

	stream := &fakeStream{ctx: context.Background()}
	err = i.Stream()(nil, stream, &grpc.StreamServerInfo{FullMethod: "/svc/PanicStream"},
		func(any, grpc.ServerStream) error { panic("secret") })

	if got := status.Code(err); got != codes.Internal {
		t.Fatalf("stream code = %v, want Internal", got)
	}
}

// Handlers return plain application errors; the interceptor is what turns them
// into gRPC codes. This is the duplication that used to live in every handler.
func TestUnaryMapsAppErrorToStatus(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want codes.Code
	}{
		{"not found", apperror.ErrNotFound, codes.NotFound},
		{"validation", apperror.ErrValidationError, codes.InvalidArgument},
		{"unauthenticated", apperror.ErrUnauthenticated, codes.Unauthenticated},
		{"forbidden", apperror.ErrForbidden, codes.PermissionDenied},
		{"conflict", apperror.ErrUsernameExists, codes.AlreadyExists},
		{"rate limited", apperror.ErrTooManyRetries, codes.PermissionDenied},
		{"canceled", context.Canceled, codes.Canceled},
		{"deadline", context.DeadlineExceeded, codes.DeadlineExceeded},
		{"unknown", errUnclassified{}, codes.Internal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := testInterceptor()

			_, err := i.Unary()(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/svc/M"},
				func(context.Context, any) (any, error) { return nil, tt.err })

			if got := status.Code(err); got != tt.want {
				t.Fatalf("code = %v, want %v", got, tt.want)
			}
		})
	}
}

type errUnclassified struct{}

func (errUnclassified) Error() string { return "raw database driver failure" }

// An unclassified error must not describe itself to the caller.
func TestUnaryDoesNotLeakUnknownCause(t *testing.T) {
	i := testInterceptor()

	_, err := i.Unary()(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/svc/M"},
		func(context.Context, any) (any, error) { return nil, errUnclassified{} })

	if msg := status.Convert(err).Message(); strings.Contains(msg, "database") {
		t.Fatalf("internal cause leaked: %q", msg)
	}
}

// A handler that already speaks gRPC keeps its own code — re-classifying would
// flatten it to Internal.
func TestUnaryPreservesNativeStatus(t *testing.T) {
	i := testInterceptor()

	_, err := i.Unary()(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/svc/M"},
		func(context.Context, any) (any, error) {
			return nil, status.Error(codes.OutOfRange, "page too far")
		})

	if got := status.Code(err); got != codes.OutOfRange {
		t.Fatalf("code = %v, want OutOfRange", got)
	}
	if msg := status.Convert(err).Message(); msg != "page too far" {
		t.Fatalf("message = %q, want %q", msg, "page too far")
	}
}

// The shared request context must be in flight for handlers, with the caller's
// correlation ID adopted rather than replaced — that is what makes a gRPC log
// line joinable to the HTTP one that triggered it.
func TestUnaryAdoptsInboundRequestID(t *testing.T) {
	i := testInterceptor()
	ctx := metadata.NewIncomingContext(context.Background(),
		metadata.Pairs(appctx.HeaderRequestID, "01234567-89ab-7def-8000-000000000000"))

	var seen string
	if _, err := i.Unary()(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/todo.v1.TodoService/CreateTodo"},
		func(ctx context.Context, _ any) (any, error) {
			seen = appctx.RequestID(ctx)
			return nil, nil
		}); err != nil {
		t.Fatal(err)
	}

	if seen != "01234567-89ab-7def-8000-000000000000" {
		t.Fatalf("request id = %q, want the inbound one", seen)
	}
}

func TestUnaryGeneratesRequestIDWhenAbsent(t *testing.T) {
	i := testInterceptor()

	var seen string
	if _, err := i.Unary()(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/svc/M"},
		func(ctx context.Context, _ any) (any, error) {
			seen = appctx.RequestID(ctx)
			return nil, nil
		}); err != nil {
		t.Fatal(err)
	}

	if seen == "" {
		t.Fatal("no request id assigned")
	}
}

// A shared policy aborts the call before the handler, and its error is rendered
// with the same mapping as a handler's own.
type denyPolicy struct{}

func (denyPolicy) Name() string { return "deny" }
func (denyPolicy) Apply(ctx context.Context, _ appctx.RequestInfo) (context.Context, error) {
	return ctx, apperror.ErrUnauthenticated
}

func TestPolicyFailureAbortsHandler(t *testing.T) {
	i := testInterceptor(denyPolicy{})

	called := false
	_, err := i.Unary()(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/svc/M"},
		func(context.Context, any) (any, error) { called = true; return nil, nil })

	if called {
		t.Fatal("handler ran despite policy failure")
	}
	if got := status.Code(err); got != codes.Unauthenticated {
		t.Fatalf("code = %v, want Unauthenticated", got)
	}
}

// The policy chain's context must reach the handler, or shared policies are
// inert on this transport.
type markerKey struct{}
type markPolicy struct{}

func (markPolicy) Name() string { return "mark" }
func (markPolicy) Apply(ctx context.Context, _ appctx.RequestInfo) (context.Context, error) {
	return context.WithValue(ctx, markerKey{}, "applied"), nil
}

func TestPolicyContextReachesHandler(t *testing.T) {
	i := testInterceptor(markPolicy{})

	var seen any
	if _, err := i.Unary()(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/svc/M"},
		func(ctx context.Context, _ any) (any, error) {
			seen = ctx.Value(markerKey{})
			return nil, nil
		}); err != nil {
		t.Fatal(err)
	}

	if seen != "applied" {
		t.Fatalf("policy context did not reach handler: %v", seen)
	}
}

func TestPolicyContextReachesStreamHandler(t *testing.T) {
	i := testInterceptor(markPolicy{})
	stream := &fakeStream{ctx: context.Background()}

	var seen any
	if err := i.Stream()(nil, stream, &grpc.StreamServerInfo{FullMethod: "/svc/S"},
		func(_ any, s grpc.ServerStream) error {
			seen = s.Context().Value(markerKey{})
			return nil
		}); err != nil {
		t.Fatal(err)
	}

	if seen != "applied" {
		t.Fatalf("policy context did not reach stream handler: %v", seen)
	}
}

// The trailer is a gRPC client's equivalent of the REST envelope's "code".
func TestStreamErrorSetsErrorCodeTrailer(t *testing.T) {
	i := testInterceptor()
	stream := &fakeStream{ctx: context.Background()}

	err := i.Stream()(nil, stream, &grpc.StreamServerInfo{FullMethod: "/svc/S"},
		func(any, grpc.ServerStream) error { return apperror.ErrNotFound })

	if got := status.Code(err); got != codes.NotFound {
		t.Fatalf("code = %v, want NotFound", got)
	}
	if got := stream.trailer.Get(headerErrorCode); len(got) == 0 || got[0] != "-9" {
		t.Fatalf("trailer %s = %v, want [-9]", headerErrorCode, got)
	}
}

// Code and HTTPCode describe the same failure in two vocabularies; the shared
// log line carries both, so the mapping has to agree with itself.
func TestCodeMappingIsConsistent(t *testing.T) {
	for _, sentinel := range []*apperror.Error{
		apperror.ErrValidationError,
		apperror.ErrUnauthenticated,
		apperror.ErrForbidden,
		apperror.ErrNotFound,
		apperror.ErrRequestTimeout,
		apperror.ErrRequestCanceled,
		apperror.ErrUnknownError,
	} {
		code := Code(sentinel)
		if got := Code(apperror.FromHTTPStatus(HTTPCode(code))); got != code {
			t.Errorf("%s: round trip %v -> %d -> %v", sentinel.Message, code, HTTPCode(code), got)
		}
	}
}

func TestResolveNilIsOK(t *testing.T) {
	perr, st := Resolve(nil)
	if perr != nil {
		t.Fatalf("perr = %v, want nil", perr)
	}
	if st.Code() != codes.OK {
		t.Fatalf("code = %v, want OK", st.Code())
	}
}

func TestHTTPCodeDefaultsToInternal(t *testing.T) {
	if got := HTTPCode(codes.DataLoss); got != http.StatusInternalServerError {
		t.Fatalf("HTTPCode(DataLoss) = %d, want 500", got)
	}
}

func TestMethodName(t *testing.T) {
	if got := methodName("/todo.v1.TodoService/CreateTodo"); got != "CreateTodo" {
		t.Fatalf("methodName = %q", got)
	}
	if got := methodName("bare"); got != "bare" {
		t.Fatalf("methodName = %q", got)
	}
}

func TestRequestInfoShape(t *testing.T) {
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(":authority", "todo.internal:50051"))
	info := RequestInfo(ctx, "/todo.v1.TodoService/ListTodos")

	if info.Method != "ListTodos" {
		t.Errorf("Method = %q", info.Method)
	}
	if info.Path != "/todo.v1.TodoService/ListTodos" {
		t.Errorf("Path = %q", info.Path)
	}
	if info.Protocol != protocol {
		t.Errorf("Protocol = %q", info.Protocol)
	}
	if info.Host != "todo.internal:50051" {
		t.Errorf("Host = %q", info.Host)
	}
	// Query has no gRPC equivalent, so Param must fall through to metadata.
	if info.Query != nil {
		t.Error("Query should be nil on gRPC")
	}
}

func TestUnaryDeadlineBudget(t *testing.T) {
	for _, budget := range []time.Duration{0, time.Second, time.Hour} {
		t.Run(budget.String(), func(t *testing.T) {
			ctx := context.Background()
			if budget != 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, budget)
				defer cancel()
			}
			before := time.Now()
			_, err := testInterceptor().Unary()(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/svc/M"}, func(handlerCtx context.Context, _ any) (any, error) {
				deadline, ok := handlerCtx.Deadline()
				if !ok {
					t.Fatal("missing deadline")
				}
				if budget == time.Second {
					parentDeadline, _ := ctx.Deadline()
					if !deadline.Equal(parentDeadline) {
						t.Fatalf("short parent deadline changed: %v != %v", deadline, parentDeadline)
					}
				} else if deadline.Before(before.Add(middleware.DefaultRequestTimeout)) || deadline.After(time.Now().Add(middleware.DefaultRequestTimeout)) {
					t.Fatalf("deadline outside server budget: %v", deadline)
				}
				return nil, nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
