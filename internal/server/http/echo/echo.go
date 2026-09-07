package httpecho

import (
	echov5 "github.com/labstack/echo/v5"
	"github.com/pivotkernel/gothend/app/middleware/echomw"
	"github.com/pivotkernel/gothend/internal/logger"
	"go.uber.org/zap"
)

// New builds the Echo instance.
//
// The error handler delegates to echomw.ErrorHandler, which classifies the
// error through apperror.Resolve, records it on the request's single log line,
// and renders the JSON envelope. Anything still non-nil after that could not be written to the
// client, so it is logged rather than swallowed.
func New() *echov5.Echo {
	e := echov5.New()

	// Decode and encode with encoding/json/v2 — see json.go for why.
	e.JSONSerializer = jsonSerializer{}

	e.HTTPErrorHandler = func(c *echov5.Context, err error) {
		if err = echomw.ErrorHandler(c, err); err != nil {
			logger.G().Error("failed to write error response", zap.Error(err))
		}
	}

	return e
}
