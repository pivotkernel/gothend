package grpcmw

import (
	"context"
	"net/http"
	"testing"

	appctx "github.com/pivotkernel/gothend/app/context"
	apperror "github.com/pivotkernel/gothend/app/errors"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

func observe(t *testing.T) *observer.ObservedLogs {
	t.Helper()

	core, logs := observer.New(zapcore.DebugLevel)
	restore := zap.ReplaceGlobals(zap.New(core))
	t.Cleanup(restore)

	return logs
}

func requestFields(t *testing.T, logs *observer.ObservedLogs) map[string]any {
	t.Helper()

	entries := logs.FilterLoggerName("request").All()
	if len(entries) != 1 {
		t.Fatalf("got %d request log lines, want exactly 1", len(entries))
	}
	return entries[0].ContextMap()
}

// The dimensions an HTTP request logs must all be present here too, or the two
// transports cannot be queried together. echomw's log tests pin the other side
// of this contract.
func TestLogLineMatchesSharedShape(t *testing.T) {
	logs := observe(t)
	i := testInterceptor()

	const inbound = "01234567-89ab-7def-8000-000000000000"
	ctx := metadata.NewIncomingContext(context.Background(),
		metadata.Pairs(appctx.HeaderRequestID, inbound, ":authority", "todo.internal:50051"))

	if _, err := i.Unary()(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/todo.v1.TodoService/ListTodos"},
		func(context.Context, any) (any, error) { return nil, nil }); err != nil {
		t.Fatal(err)
	}

	got := requestFields(t, logs)

	want := map[string]any{
		"id":        inbound,
		"method":    "ListTodos",
		"path":      "/todo.v1.TodoService/ListTodos",
		"protocol":  protocol,
		"host":      "todo.internal:50051",
		"http_code": int64(http.StatusOK),
		"status":    "OK",
	}
	for key, value := range want {
		if got[key] != value {
			t.Errorf("%s = %v, want %v", key, got[key], value)
		}
	}
	if _, ok := got["latency"]; !ok {
		t.Error("no latency recorded")
	}
}

// A failure is described in both vocabularies at once: the gRPC code the client
// saw, and the http_code/error_code an HTTP client would have seen.
func TestLogLineCarriesBothVocabularies(t *testing.T) {
	logs := observe(t)
	i := testInterceptor()

	if _, err := i.Unary()(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/svc/M"},
		func(context.Context, any) (any, error) { return nil, apperror.ErrNotFound }); err == nil {
		t.Fatal("expected an error")
	}

	got := requestFields(t, logs)

	if got["status"] != "NotFound" {
		t.Errorf("status = %v, want NotFound", got["status"])
	}
	if got["http_code"] != int64(http.StatusNotFound) {
		t.Errorf("http_code = %v, want 404", got["http_code"])
	}
	if got["error_code"] != int64(apperror.ErrNotFound.ErrorCode) {
		t.Errorf("error_code = %v, want %d", got["error_code"], apperror.ErrNotFound.ErrorCode)
	}
}

// The panic stack belongs on the log line, never on the wire.
func TestLogLineCapturesPanicStack(t *testing.T) {
	logs := observe(t)
	i := testInterceptor()

	if _, err := i.Unary()(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/svc/M"},
		func(context.Context, any) (any, error) { panic("pq: password authentication failed") }); err == nil {
		t.Fatal("expected an error")
	}

	entries := logs.FilterLoggerName("request").All()
	if len(entries) != 1 {
		t.Fatalf("got %d request log lines, want 1", len(entries))
	}
	if entries[0].Message != "panic recover" {
		t.Errorf("message = %q, want %q", entries[0].Message, "panic recover")
	}
	if entries[0].ContextMap()["stack"] == nil {
		t.Error("no stack captured")
	}
}
