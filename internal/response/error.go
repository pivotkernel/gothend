package response

import (
	apperror "github.com/pivotkernel/gothend/app/errors"

	"github.com/labstack/echo/v5"
)

// Write renders a resolved application error as the standard JSON envelope.
//
// Classification is deliberately not done here — apperror.Resolve owns it, so
// that gRPC and GraphQL reach the same verdict for the same error without
// going through an HTTP-shaped code path. This function is only the HTTP
// rendering half.
func Write(c *echo.Context, err *apperror.Error) error {
	if err == nil {
		return nil
	}
	return New(Error(err)).Parse(c)
}

// ParseError resolves err and writes the envelope in one step.
//
// Deprecated: prefer apperror.Resolve for classification and Write for
// rendering. Handlers should simply return their error and let
// echomw.ErrorHandler do both, which is what records it on the request log
// line. Kept for callers that render an error outside the request pipeline.
func ParseError(c *echo.Context, err error) (*apperror.Error, error) {
	resErr := apperror.Resolve(err)
	return resErr, Write(c, resErr)
}
