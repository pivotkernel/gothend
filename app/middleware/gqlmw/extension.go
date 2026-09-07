// Package gqlmw adapts the shared request pipeline to GraphQL.
//
// GraphQL is the awkward one. It arrives over HTTP, so it already inherits
// echomw's whole chain — security headers, CORS, gzip, rate limit, body limit,
// the RequestContext and its log line — for free, and none of that needs
// repeating. What it does *not* inherit is granularity: one HTTP POST carries
// N operations and fans out to M resolvers, so a per-request hook is the wrong
// unit for anything that should count, authorise or time per operation.
//
// This package covers that gap. It stamps operation identity onto the shared
// request so the HTTP log line says which query ran, and routes resolver errors
// through apperror.Resolve so a GraphQL client reads the same error code a REST
// client would. Per-operation limits belong here too — see the complexity limit
// wired in api/graphql/router.go.
package gqlmw

import (
	"context"
	"maps"
	"net/http"

	"github.com/99designs/gqlgen/graphql"
	"github.com/99designs/gqlgen/graphql/errcode"
	appctx "github.com/pivotkernel/gothend/app/context"
	apperror "github.com/pivotkernel/gothend/app/errors"
	"github.com/vektah/gqlparser/v2/gqlerror"
)

// Extension names the running operation on the shared request context.
//
// Without it every GraphQL call logs `path=/api/graphql`, which makes the whole
// surface a single undifferentiated blob in dashboards. With it the log line
// carries the operation, matching the route template a REST call reports.
type Extension struct{}

var _ interface {
	graphql.HandlerExtension
	graphql.OperationContextMutator
} = Extension{}

func (Extension) ExtensionName() string { return "GothendRequestContext" }

func (Extension) Validate(graphql.ExecutableSchema) error { return nil }

func (Extension) MutateOperationContext(ctx context.Context, opCtx *graphql.OperationContext) *gqlerror.Error {
	rctx, err := appctx.GetRequestContext(ctx)
	if err != nil {
		// No shared request in flight — the schema is being exercised directly
		// in a test, or served outside the HTTP pipeline. Nothing to annotate.
		return nil
	}

	if label := operationLabel(opCtx); label != "" {
		rctx.SetPath(label)
	}

	return nil
}

// operationLabel identifies the operation without leaking user input into a log
// dimension: the client-supplied operation name when there is one, otherwise
// just the operation type. Never the raw query.
func operationLabel(opCtx *graphql.OperationContext) string {
	if opCtx == nil {
		return ""
	}

	kind := "operation"
	if opCtx.Operation != nil && opCtx.Operation.Operation != "" {
		kind = string(opCtx.Operation.Operation)
	}

	if opCtx.OperationName != "" {
		return kind + " " + opCtx.OperationName
	}
	return kind
}

// ErrorPresenter renders resolver errors through the application's own
// classifier, so `{ "extensions": { "code": -9 } }` over GraphQL means exactly
// what `{ "code": -9 }` means over REST.
//
// It also records the failure on the shared request context, which is what puts
// a GraphQL resolver error into the same structured log line — with the same
// request ID — that a REST failure produces.
func ErrorPresenter(ctx context.Context, err error) *gqlerror.Error {
	gerr := graphql.DefaultErrorPresenter(ctx, err)
	if gerr == nil {
		return nil
	}
	// The default presenter may return an existing error. Do not mutate its
	// extension map when adding response metadata.
	cloned := *gerr
	cloned.Extensions = maps.Clone(gerr.Extensions)
	gerr = &cloned
	if gerr.Extensions == nil {
		gerr.Extensions = map[string]any{}
	}

	// gqlgen sends parse and schema/variable validation failures through this
	// presenter too. Preserve their diagnostics and native protocol codes.
	if code, _ := gerr.Extensions["code"].(string); code == errcode.ParseFailed || code == errcode.ValidationFailed {
		perr := apperror.NewError(apperror.ErrValidationError, apperror.Message(gerr.Message))
		perr.HTTPCode = http.StatusUnprocessableEntity
		gerr.Extensions["status"] = perr.HTTPCode
		if rctx, rerr := appctx.GetRequestContext(ctx); rerr == nil {
			rctx.FailWith(perr, err)
		}
		return gerr
	}

	perr := apperror.Resolve(err)
	if perr == nil {
		return gerr
	}

	if rctx, rerr := appctx.GetRequestContext(ctx); rerr == nil {
		rctx.FailWith(perr, err)
	}

	gerr.Extensions["code"] = perr.ErrorCode
	gerr.Extensions["status"] = perr.HTTPCode

	// An unclassified error must not describe itself to the client. The cause is
	// still on the log line, joined by FailWith above.
	if perr.ErrorCode == apperror.ErrUnknownError.ErrorCode {
		gerr.Message = perr.Error()
	}

	return gerr
}

// Recover converts a resolver panic into the application's unknown-error
// response and records the stack on the shared request, matching what echomw
// and grpcmw do for their own transports. gqlgen's default writes the panic to
// stderr and returns a bare "internal system error".
func Recover(ctx context.Context, rvr any) error {
	rctx, err := appctx.GetRequestContext(ctx)
	if err != nil {
		return apperror.Clone(apperror.ErrUnknownError)
	}

	// Panic captures the stack onto the request; Fail then classifies it, so the
	// single log line for this request carries both.
	panicErr := rctx.Panic(rvr)
	return rctx.Fail(panicErr)
}
