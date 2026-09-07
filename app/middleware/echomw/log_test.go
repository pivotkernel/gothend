package echomw_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	appctx "github.com/pivotkernel/gothend/app/context"
	apperror "github.com/pivotkernel/gothend/app/errors"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// observe captures the structured log line the pipeline emits. PrintLog writes
// through zap's global, which is what lets app/context stay free of a logger
// dependency and still share one log shape with every transport.
func observe(t *testing.T) *observer.ObservedLogs {
	t.Helper()

	core, logs := observer.New(zapcore.DebugLevel)
	restore := zap.ReplaceGlobals(zap.New(core))
	t.Cleanup(restore)

	return logs
}

func fields(t *testing.T, logs *observer.ObservedLogs) map[string]any {
	t.Helper()

	entries := logs.FilterLoggerName("request").All()
	if len(entries) != 1 {
		t.Fatalf("got %d request log lines, want exactly 1", len(entries))
	}
	return entries[0].ContextMap()
}

// Exactly one line per request, carrying the route template rather than the URI
// — otherwise every distinct id becomes its own log dimension.
func TestLogLineUsesRouteTemplate(t *testing.T) {
	logs := observe(t)

	e := harness(t)
	e.GET("/things/:id", func(c *echo.Context) error { return c.NoContent(http.StatusNoContent) })

	rec, _ := do(e, httptest.NewRequest(http.MethodGet, "/things/42", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d", rec.Code)
	}

	got := fields(t, logs)

	if got["path"] != "/things/:id" {
		t.Errorf("path = %v, want the route template", got["path"])
	}
	if got["method"] != http.MethodGet {
		t.Errorf("method = %v", got["method"])
	}
	if got["http_code"] != int64(http.StatusNoContent) {
		t.Errorf("http_code = %v, want 204", got["http_code"])
	}
	if got["id"] != rec.Header().Get(appctx.HeaderRequestID) {
		t.Errorf("log id %v != response header %q", got["id"], rec.Header().Get(appctx.HeaderRequestID))
	}
}

// A failure records the classification, not just the status — that pairing is
// what makes one log query span REST, GraphQL and gRPC.
func TestLogLineCarriesErrorCode(t *testing.T) {
	logs := observe(t)

	e := harness(t)
	e.GET("/gone", func(*echo.Context) error { return apperror.ErrNotFound })

	do(e, httptest.NewRequest(http.MethodGet, "/gone", nil))

	got := fields(t, logs)

	if got["http_code"] != int64(http.StatusNotFound) {
		t.Errorf("http_code = %v, want 404", got["http_code"])
	}
	if got["error_code"] != int64(apperror.ErrNotFound.ErrorCode) {
		t.Errorf("error_code = %v, want %d", got["error_code"], apperror.ErrNotFound.ErrorCode)
	}
}

// A panic must be logged with its stack while the client sees only the envelope.
func TestLogLineCapturesPanicStack(t *testing.T) {
	logs := observe(t)

	e := harness(t)
	e.GET("/boom", func(*echo.Context) error { panic("pq: password authentication failed") })

	rec, _ := do(e, httptest.NewRequest(http.MethodGet, "/boom", nil))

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
	if got := rec.Body.String(); !strings.Contains(got, apperror.ErrUnknownError.Message) {
		t.Errorf("client body = %s", got)
	}
	if strings.Contains(rec.Body.String(), "password") {
		t.Error("panic value leaked to the client")
	}
}
