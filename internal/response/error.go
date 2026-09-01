package response

import (
	"fmt"
	"net/http"
	"strings"

	apperror "github.com/pivotkernel/gothend/app/errors"

	"github.com/go-playground/validator/v10"
	"github.com/labstack/echo/v5"
)

// Default app error handler
func ParseError(c *echo.Context, err error) (*apperror.Error, error) {

	var resErr *apperror.Error

	switch e := err.(type) {
	case validator.ValidationErrors:
		// Failed request-input validation — a client fault, not a server one.
		resErr = apperror.NewError(
			apperror.ErrValidationError,
			apperror.Message(validationMessage(e)),
		)

	case *apperror.Error:
		resErr = e

	default:
		// Echo's own errors (echo.ErrNotFound from an unmatched route,
		// echo.ErrMethodNotAllowed, the 413 from BodyLimit, the 429 from
		// RateLimiter, …) are an unexported type, so a type switch cannot catch
		// them. Their exported contract is echo.HTTPStatusCoder, which
		// echo.StatusCode resolves through errors.As — and *echo.HTTPError
		// satisfies it too.
		if code := echo.StatusCode(err); code != 0 {
			resErr = fromHTTPStatus(code)
		} else {
			resErr = apperror.NewError(
				apperror.ErrUnknownError,
				apperror.MessageFunc(
					func(message string) string {
						return message
					},
				),
			)
		}
	}

	return resErr, New(Error(resErr)).Parse(c)
}

// fromHTTPStatus maps an HTTP status onto the closest app sentinel, keeping the
// original status on the wire.
//
// The sentinel's own message is used rather than the underlying error's, so
// framework internals never reach the client. The cause is still logged:
// appctx.ErrorHandler joins the raw error for anything that resolves to
// ErrUnknownError.
func fromHTTPStatus(code int) *apperror.Error {
	var base *apperror.Error

	switch code {
	case http.StatusNotFound:
		base = apperror.ErrRouteNotFound
	case http.StatusUnauthorized:
		base = apperror.ErrUnauthenticated
	case http.StatusForbidden:
		base = apperror.ErrForbidden
	case http.StatusMethodNotAllowed:
		base = apperror.ErrMethodNotAllowed
	case http.StatusTooManyRequests:
		base = apperror.ErrTooManyRetries
	case http.StatusRequestTimeout, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		base = apperror.ErrRequestTimeout
	default:
		if code >= http.StatusInternalServerError {
			base = apperror.ErrUnknownError
		} else {
			base = apperror.ErrBadRequest
		}
	}

	resErr := apperror.NewError(base, apperror.Message(base.Message))
	resErr.HTTPCode = code
	return resErr
}

// validationMessage renders validator failures into a single client-safe line,
// e.g. `name is required, note must satisfy max`.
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
