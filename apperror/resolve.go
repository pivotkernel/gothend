package apperror

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-playground/validator/v10"
)

// httpStatusCoder mirrors echo.HTTPStatusCoder structurally so this package
// stays transport-neutral. Echo's own errors (the unexported type behind
// echo.ErrNotFound, the 413 from BodyLimit, the 429 from RateLimiter, …) all
// satisfy it, and so does *Error via its StatusCode method.
type httpStatusCoder interface{ StatusCode() int }

// Resolve classifies any error into the canonical *Error for this application.
//
// This is the single classification point shared by every transport: HTTP
// renders the result through internal/response, gRPC through grpcmw.Status,
// GraphQL through gqlmw. Add a case here and all three inherit it — that is the
// whole reason it lives in a package that imports neither echo nor grpc.
//
// The returned *Error is always a clone, never one of the package sentinels, so
// callers may mutate it (HTTPCode in particular) without corrupting the
// singletons.
func Resolve(err error) *Error {
	if err == nil {
		return nil
	}

	// Checked first: *Error also satisfies httpStatusCoder, so the generic
	// status branch below would otherwise swallow it and discard its ErrorCode.
	var appErr *Error
	if errors.As(err, &appErr) {
		return Clone(appErr)
	}

	// Failed request-input validation — a client fault, not a server one.
	var verrs validator.ValidationErrors
	if errors.As(err, &verrs) {
		return NewError(ErrValidationError, Message(validationMessage(verrs)))
	}

	// A cancelled request is not a server error. Mapping it explicitly keeps
	// client disconnects out of the 5xx band, where they would otherwise log at
	// Error level and page somebody.
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return Clone(ErrRequestTimeout)
	case errors.Is(err, context.Canceled):
		return Clone(ErrRequestCanceled)
	}

	// Framework errors carry only a status. Keep it on the wire but answer with
	// the sentinel's own message, so internals never reach the client. The cause
	// is still logged — see RequestContext.Fail, which joins the raw error for
	// anything that resolves to ErrUnknownError.
	var coder httpStatusCoder
	if errors.As(err, &coder) {
		if code := coder.StatusCode(); code != 0 {
			return FromHTTPStatus(code)
		}
	}

	return Clone(ErrUnknownError)
}

// FromHTTPStatus maps an HTTP status onto the closest sentinel, keeping the
// original status on the wire.
func FromHTTPStatus(code int) *Error {
	var base *Error

	switch code {
	case http.StatusNotFound:
		base = ErrRouteNotFound
	case http.StatusUnauthorized:
		base = ErrUnauthenticated
	case http.StatusForbidden:
		base = ErrForbidden
	case http.StatusMethodNotAllowed:
		base = ErrMethodNotAllowed
	case http.StatusTooManyRequests:
		base = ErrTooManyRetries
	case http.StatusRequestTimeout, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		base = ErrRequestTimeout
	case StatusClientClosedRequest:
		base = ErrRequestCanceled
	default:
		if code >= http.StatusInternalServerError {
			base = ErrUnknownError
		} else {
			base = ErrBadRequest
		}
	}

	resErr := Clone(base)
	resErr.HTTPCode = code
	return resErr
}

// validationMessage renders validator failures into a single client-safe line,
// e.g. `name is required, note must satisfy max=10`.
//
// Swap this for a translator (github.com/go-playground/universal-translator is
// already an indirect dependency) if your service needs localised messages.
func validationMessage(errs validator.ValidationErrors) string {
	parts := make([]string, 0, len(errs))

	for _, fe := range errs {
		field := strings.ToLower(fe.Field())

		switch fe.Tag() {
		case "required":
			parts = append(parts, fmt.Sprintf("%s is required", field))
		case "min", "max", "len", "gte", "lte", "gt", "lt":
			parts = append(parts, fmt.Sprintf("%s must satisfy %s=%s", field, fe.Tag(), fe.Param()))
		default:
			parts = append(parts, fmt.Sprintf("%s is invalid (%s)", field, fe.Tag()))
		}
	}

	return strings.Join(parts, ", ")
}
