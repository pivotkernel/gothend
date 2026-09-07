package echomw_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	appctx "github.com/pivotkernel/gothend/app/context"
	apperror "github.com/pivotkernel/gothend/app/errors"
	"github.com/pivotkernel/gothend/app/middleware"
	"github.com/pivotkernel/gothend/app/middleware/echomw"
	"github.com/pivotkernel/gothend/internal/config"
	httpecho "github.com/pivotkernel/gothend/internal/server/http/echo"
	"go.uber.org/zap"
)

type envelope struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// harness wires the HTTP adapter the way the server does, so these tests
// exercise the real Pre/Use ordering rather than a hand-built chain.
func harness(t *testing.T, policies ...middleware.Policy) *echo.Echo {
	t.Helper()

	cfg := &config.Config{App: &config.App{Environment: config.Testing}}
	e := httpecho.New()
	echomw.NewMiddleware(e, cfg, zap.NewNop(),
		middleware.NewChain(middleware.ChainParams{Policies: policies}),
	).Register()

	return e
}

func do(e *echo.Echo, req *http.Request) (*httptest.ResponseRecorder, envelope) {
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	var body envelope
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec, body
}

// The correlation ID is issued once and must be visible to both the handler and
// the caller, or nothing downstream can be joined to this request.
func TestRequestIDIsIssuedAndReturned(t *testing.T) {
	e := harness(t)
	e.GET("/id", func(c *echo.Context) error {
		return c.String(http.StatusOK, appctx.RequestID(c.Request().Context()))
	})

	rec, _ := do(e, httptest.NewRequest(http.MethodGet, "/id", nil))

	if rec.Body.String() == "" {
		t.Fatal("handler saw no request id")
	}
	if got := rec.Header().Get(appctx.HeaderRequestID); got != rec.Body.String() {
		t.Fatalf("header %q != handler id %q", got, rec.Body.String())
	}
}

func TestInboundRequestIDIsAdopted(t *testing.T) {
	const inbound = "01234567-89ab-7def-8000-000000000000"

	e := harness(t)
	e.GET("/id", func(c *echo.Context) error {
		return c.String(http.StatusOK, appctx.RequestID(c.Request().Context()))
	})

	req := httptest.NewRequest(http.MethodGet, "/id", nil)
	req.Header.Set(appctx.HeaderRequestID, inbound)
	rec, _ := do(e, req)

	if rec.Body.String() != inbound {
		t.Fatalf("id = %q, want %q", rec.Body.String(), inbound)
	}
}

// A panic becomes the standard envelope, and the panic value must not reach the
// client — it belongs on the log line only.
func TestPanicBecomesEnvelope(t *testing.T) {
	e := harness(t)
	e.GET("/boom", func(*echo.Context) error { panic("pq: password authentication failed") })

	rec, body := do(e, httptest.NewRequest(http.MethodGet, "/boom", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if body.Code != apperror.ErrUnknownError.ErrorCode {
		t.Fatalf("code = %d, want %d", body.Code, apperror.ErrUnknownError.ErrorCode)
	}
	if strings.Contains(rec.Body.String(), "password") {
		t.Fatalf("panic value leaked: %s", rec.Body)
	}
}

// Handler errors are classified by apperror.Resolve, the same function gRPC and
// GraphQL use, so these codes are the cross-transport contract.
func TestHandlerErrorsAreClassified(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantHTTP int
		wantCode int
	}{
		{"sentinel", apperror.ErrNotFound, http.StatusNotFound, apperror.ErrNotFound.ErrorCode},
		{"unmatched route", nil, http.StatusNotFound, apperror.ErrRouteNotFound.ErrorCode},
		{"unclassified", errRaw{}, http.StatusInternalServerError, apperror.ErrUnknownError.ErrorCode},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := harness(t)
			path := "/missing"
			if tt.err != nil {
				path = "/fail"
				e.GET(path, func(*echo.Context) error { return tt.err })
			}

			rec, body := do(e, httptest.NewRequest(http.MethodGet, path, nil))

			if rec.Code != tt.wantHTTP {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantHTTP)
			}
			if body.Code != tt.wantCode {
				t.Errorf("code = %d, want %d", body.Code, tt.wantCode)
			}
		})
	}
}

type errRaw struct{}

func (errRaw) Error() string { return "raw driver failure" }

// A shared policy must be able to reject a request before the handler, with its
// error rendered like any other.
func TestPolicyFailureAbortsBeforeHandler(t *testing.T) {
	e := harness(t, deny{})

	called := false
	e.GET("/guarded", func(c *echo.Context) error {
		called = true
		return c.NoContent(http.StatusNoContent)
	})

	rec, body := do(e, httptest.NewRequest(http.MethodGet, "/guarded", nil))

	if called {
		t.Fatal("handler ran despite policy failure")
	}
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	if body.Code != apperror.ErrUnauthenticated.ErrorCode {
		t.Fatalf("code = %d, want %d", body.Code, apperror.ErrUnauthenticated.ErrorCode)
	}
}

type deny struct{}

func (deny) Name() string { return "deny" }
func (deny) Apply(ctx context.Context, _ appctx.RequestInfo) (context.Context, error) {
	return ctx, apperror.ErrUnauthenticated
}

// A policy's derived context must reach the handler, or shared policies do
// nothing on this transport.
type markerKey struct{}
type mark struct{}

func (mark) Name() string { return "mark" }
func (mark) Apply(ctx context.Context, _ appctx.RequestInfo) (context.Context, error) {
	return context.WithValue(ctx, markerKey{}, "applied"), nil
}

func TestPolicyContextReachesHandler(t *testing.T) {
	e := harness(t, mark{})

	var seen any
	e.GET("/marked", func(c *echo.Context) error {
		seen = c.Request().Context().Value(markerKey{})
		return c.NoContent(http.StatusNoContent)
	})

	if _, _ = do(e, httptest.NewRequest(http.MethodGet, "/marked", nil)); seen != "applied" {
		t.Fatalf("policy context did not reach handler: %v", seen)
	}
}
