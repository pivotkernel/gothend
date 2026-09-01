package httpecho

import (
	echov5 "github.com/labstack/echo/v5"
	appctx "github.com/pivotkernel/gothend/app/context"
	"github.com/pivotkernel/gothend/internal/logger"
	"go.uber.org/zap"
)

// New builds the Echo instance.
//
// The error handler delegates to appctx.ErrorHandler, which renders the JSON
// envelope. Anything still non-nil after that could not be written to the
// client, so it is logged rather than swallowed.
func New() *echov5.Echo {
	e := echov5.New()

	// Decode and encode with encoding/json/v2 — see json.go for why.
	e.JSONSerializer = jsonSerializer{}

	e.HTTPErrorHandler = func(c *echov5.Context, err error) {
		if err = appctx.ErrorHandler(c, err); err != nil {
			logger.G().Error("failed to write error response", zap.Error(err))
		}
	}

	return e
}
