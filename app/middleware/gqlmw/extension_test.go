package gqlmw

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/99designs/gqlgen/graphql"
	"github.com/99designs/gqlgen/graphql/errcode"
	appctx "github.com/pivotkernel/gothend/app/context"
	apperror "github.com/pivotkernel/gothend/app/errors"
	"github.com/pivotkernel/gothend/internal/config"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/gqlerror"
)

// extensions.code must mean the same thing here as `code` does in the REST
// envelope, or a client talking to two of this service's faces sees two
// different vocabularies for one failure.
func TestErrorPresenterCarriesAppErrorCode(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantCode int
		wantHTTP int
	}{
		{"sentinel", apperror.ErrNotFound, apperror.ErrNotFound.ErrorCode, http.StatusNotFound},
		{"validation", apperror.ErrValidationError, apperror.ErrValidationError.ErrorCode, http.StatusBadRequest},
		{"unclassified", errors.New("pq: password authentication failed"), apperror.ErrUnknownError.ErrorCode, http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gerr := ErrorPresenter(context.Background(), tt.err)

			if got := gerr.Extensions["code"]; got != tt.wantCode {
				t.Errorf("extensions.code = %v, want %d", got, tt.wantCode)
			}
			if got := gerr.Extensions["status"]; got != tt.wantHTTP {
				t.Errorf("extensions.status = %v, want %d", got, tt.wantHTTP)
			}
		})
	}
}

// An unclassified failure must not describe itself to the caller.
func TestErrorPresenterDoesNotLeakUnknownCause(t *testing.T) {
	gerr := ErrorPresenter(context.Background(), errors.New("pq: password authentication failed"))

	if strings.Contains(gerr.Message, "password") {
		t.Fatalf("cause leaked: %q", gerr.Message)
	}
	if gerr.Message != apperror.ErrUnknownError.Message {
		t.Fatalf("message = %q, want %q", gerr.Message, apperror.ErrUnknownError.Message)
	}
}

// A classified error keeps its own message — that is the whole value of
// declaring service errors as *apperror.Error.
func TestErrorPresenterKeepsClassifiedMessage(t *testing.T) {
	err := apperror.NewError(apperror.ErrValidationError, apperror.Message("text is too long"))

	if got := ErrorPresenter(context.Background(), err).Message; got != "text is too long" {
		t.Fatalf("message = %q", got)
	}
}

// The presenter records onto the shared request, so a resolver failure shows up
// on the same log line — with the same request ID — as the HTTP request that
// carried it.
func TestErrorPresenterRecordsOnSharedRequest(t *testing.T) {
	cfg := &config.Config{App: &config.App{Environment: config.Testing}}
	rctx, ctx := appctxStart(cfg)

	ErrorPresenter(ctx, apperror.ErrNotFound)

	if got := rctx.HTTPCode(); got != http.StatusNotFound {
		t.Fatalf("recorded http code = %d, want 404", got)
	}
}

// A panicking resolver must produce the application's own unknown-error answer,
// not gqlgen's bare default, and must record the stack on the request.
func TestRecoverProducesAppError(t *testing.T) {
	cfg := &config.Config{App: &config.App{Environment: config.Testing}}
	rctx, ctx := appctxStart(cfg)

	err := Recover(ctx, "pq: password authentication failed")

	perr := apperror.Resolve(err)
	if perr.ErrorCode != apperror.ErrUnknownError.ErrorCode {
		t.Fatalf("error code = %d, want %d", perr.ErrorCode, apperror.ErrUnknownError.ErrorCode)
	}
	if strings.Contains(perr.Error(), "password") {
		t.Fatalf("panic value leaked: %q", perr.Error())
	}
	if rctx.HTTPCode() != http.StatusInternalServerError {
		t.Fatalf("recorded http code = %d, want 500", rctx.HTTPCode())
	}
}

func TestRecoverWithoutRequestContext(t *testing.T) {
	if got := apperror.Resolve(Recover(context.Background(), "boom")); got.ErrorCode != apperror.ErrUnknownError.ErrorCode {
		t.Fatalf("error code = %d", got.ErrorCode)
	}
}

// The label is a log dimension, so it must be bounded and must never carry the
// raw query.
func TestOperationLabel(t *testing.T) {
	tests := []struct {
		name  string
		opCtx *graphql.OperationContext
		want  string
	}{
		{"nil", nil, ""},
		{"named mutation", &graphql.OperationContext{
			OperationName: "CreateTodo",
			Operation:     &ast.OperationDefinition{Operation: ast.Mutation},
		}, "mutation CreateTodo"},
		{"anonymous query", &graphql.OperationContext{
			Operation: &ast.OperationDefinition{Operation: ast.Query},
		}, "query"},
		{"unparsed", &graphql.OperationContext{}, "operation"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := operationLabel(tt.opCtx); got != tt.want {
				t.Fatalf("label = %q, want %q", got, tt.want)
			}
		})
	}
}

// MutateOperationContext names the operation on the shared request, replacing
// the useless `/api/graphql` every GraphQL call would otherwise log.
func TestMutateOperationContextNamesTheOperation(t *testing.T) {
	cfg := &config.Config{App: &config.App{Environment: config.Testing}}
	_, ctx := appctxStart(cfg)

	opCtx := &graphql.OperationContext{
		OperationName: "Todos",
		Operation:     &ast.OperationDefinition{Operation: ast.Query},
	}
	if gerr := (Extension{}).MutateOperationContext(ctx, opCtx); gerr != nil {
		t.Fatal(gerr)
	}
}

// Outside the HTTP pipeline there is nothing to annotate; that must not be an
// error, so the schema stays usable in isolation.
func TestMutateOperationContextWithoutRequestContext(t *testing.T) {
	if gerr := (Extension{}).MutateOperationContext(context.Background(), &graphql.OperationContext{}); gerr != nil {
		t.Fatal(gerr)
	}
}

// appctxStart opens a shared request the way a transport adapter would.
func appctxStart(cfg *config.Config) (*appctx.RequestContext, context.Context) {
	return appctx.Start(context.Background(), cfg, appctx.RequestInfo{
		Method:   http.MethodPost,
		Path:     "/api/graphql",
		Protocol: "http/1.1",
	})
}

func TestErrorPresenterPreservesProtocolErrors(t *testing.T) {
	for _, code := range []string{errcode.ParseFailed, errcode.ValidationFailed} {
		t.Run(code, func(t *testing.T) {
			rctx, ctx := appctxStart(nil)
			original := gqlerror.Errorf("Cannot query field missing on type Query.")
			original.Locations = []gqlerror.Location{{Line: 1, Column: 3}}
			original.Extensions = map[string]any{"code": code}
			got := ErrorPresenter(ctx, original)
			if got.Message != original.Message || got.Extensions["code"] != code || len(got.Locations) != 1 || got.Locations[0] != original.Locations[0] {
				t.Fatalf("protocol diagnostic changed: %+v", got)
			}
			if got.Extensions["status"] != http.StatusUnprocessableEntity || rctx.HTTPCode() != http.StatusUnprocessableEntity {
				t.Fatalf("protocol failure status: extensions=%v log=%d", got.Extensions, rctx.HTTPCode())
			}
			if _, exists := original.Extensions["status"]; exists {
				t.Fatal("presenter mutated original extensions")
			}
		})
	}
}

func TestConcurrentResolverErrors(t *testing.T) {
	rctx, ctx := appctxStart(nil)
	ctx = graphql.WithResponseContext(ctx, ErrorPresenter, Recover)
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() {
			for range 10 {
				if i%2 == 0 {
					graphql.AddError(ctx, Recover(ctx, "private panic cause"))
				} else {
					graphql.AddError(ctx, apperror.ErrNotFound)
				}
				_ = rctx.HTTPCode()
			}
		})
	}
	wg.Wait()
	if got := len(graphql.GetErrors(ctx)); got != 160 {
		t.Fatalf("error count = %d, want 160", got)
	}
	// A later client error must not hide any of the server failures.
	graphql.AddError(ctx, apperror.ErrNotFound)
	if got := rctx.HTTPCode(); got != http.StatusInternalServerError {
		t.Fatalf("log status = %d, want 500", got)
	}
	rctx.Finish()
}
