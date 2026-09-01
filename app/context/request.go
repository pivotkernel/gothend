package context

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"time"
	"uuid"

	"github.com/labstack/echo/v5"
	apperror "github.com/pivotkernel/gothend/app/errors"
	"github.com/pivotkernel/gothend/internal/config"
	"github.com/pivotkernel/gothend/internal/logger"
	"github.com/pivotkernel/gothend/internal/response"

	"go.uber.org/zap"
)

// logFields holds per-request observability data accumulated during the
// request lifecycle and flushed in a single log line on completion.
type logFields struct {
	ID        string
	RemoteIP  string
	Host      string
	Method    string
	Path      string
	Protocol  string
	HTTPCode  int
	ErrorCode int
	Latency   time.Duration
	Error     error
	Stack     []byte
}

func (f *logFields) toZapFields() []zap.Field {
	fields := []zap.Field{
		zap.String("id", f.ID),
		zap.String("remote_ip", f.RemoteIP),
		zap.String("host", f.Host),
		zap.String("method", f.Method),
		zap.String("path", f.Path),
		zap.String("protocol", f.Protocol),
		zap.Int("http_code", f.HTTPCode),
		zap.Duration("latency", f.Latency),
	}
	if f.Error != nil {
		fields = append(fields, zap.Error(f.Error))
	}
	if len(f.Stack) > 0 {
		fields = append(fields, zap.ByteString("stack", f.Stack))
	}
	return fields
}

type (
	RequestContextKey    struct{}
	RequestContextOption func(*RequestContext)
)

// RequestContext enriches a standard context.Context with per-request state:
// timing, structured log fields, and environment metadata.
type RequestContext struct {
	context.Context
	startTime time.Time
	logFields *logFields
	appEnv    string
}

// PrintLog emits a single structured log line whose level reflects the
// response status code (or panic, if recovery occurred).
func (ctx *RequestContext) PrintLog() {
	log := logger.G().Named("request")
	fields := ctx.logFields.toZapFields()

	switch {
	case len(ctx.logFields.Stack) != 0:
		log.Error("panic recover", fields...)
	case ctx.logFields.HTTPCode >= 500:
		log.Error("server error", fields...)
	case ctx.logFields.HTTPCode >= 400:
		log.Warn("client error", fields...)
	case ctx.logFields.HTTPCode >= 300:
		log.Warn("redirect", fields...)
	case ctx.logFields.HTTPCode >= 200:
		log.Info("success", fields...)
	case ctx.logFields.HTTPCode >= 100:
		log.Info("informational", fields...)
	default:
		log.Warn("unknown status", fields...)
	}
}

// Middleware
// injects a RequestContext into every request
// recovers from panics (capturing the stack trace)
// delegates error formatting to ErrorHandler
// logs every request on completion via PrintLog
func Middleware(cfg *config.Config) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) (err error) {
			rctx := &RequestContext{
				startTime: time.Now(),
				logFields: defaultLogFields(c),
				appEnv:    cfg.App.Environment,
			}
			rctx.Context = context.WithValue(
				c.Request().Context(),
				RequestContextKey{},
				rctx,
			)
			c.SetRequest(c.Request().WithContext(rctx))

			// Recover middleware recovers from panics anywhere in the chain, prints stack trace and handles the control to the centralized
			defer func() {
				if rvr := recover(); rvr != nil {
					// Capture the stack only on genuine panics
					rctx.logFields.Stack = debug.Stack()

					if e, ok := rvr.(error); ok {
						err = e
					} else {
						err = fmt.Errorf("panic: %v", rvr)
					}
				}

				if err != nil {
					err = ErrorHandler(c, err)
				}

				// Only ErrorHandler sets HTTPCode, so a request that succeeded
				// would still be sitting at 0 here and log as "unknown status".
				// Read the status actually written to the wire instead.
				if rctx.logFields.HTTPCode == 0 {
					if resp, _ := echo.UnwrapResponse(c.Response()); resp != nil {
						rctx.logFields.HTTPCode = resp.Status
					}
				}

				rctx.logFields.Latency = time.Since(rctx.startTime)
				rctx.PrintLog()
			}()

			return next(c)
		}
	}
}

// Default error handler
func ErrorHandler(c *echo.Context, err error) error {
	perr, err := response.ParseError(c, err)
	ctx := c.Request().Context()

	rctx, rerr := GetRequestContext(ctx)
	if rerr != nil {
		return err
	}

	rctx.logFields.HTTPCode = perr.HTTPCode
	rctx.logFields.ErrorCode = perr.ErrorCode

	if perr.ErrorCode == apperror.ErrUnknownError.ErrorCode {
		rctx.logFields.Error = apperror.NewError(perr, apperror.Join(err))
	} else {
		rctx.logFields.Error = perr
	}

	// skip if already committed (e.g. streaming response)
	if resp, _ := echo.UnwrapResponse(c.Response()); resp != nil && resp.Committed {
		return nil
	}

	return err
}

func defaultLogFields(c *echo.Context) *logFields {
	req := c.Request()

	rid := req.Header.Get(echo.HeaderXRequestID)
	if rid == "" {
		rid = newRequestID()
		c.Response().Header().Set(echo.HeaderXRequestID, rid)
	}

	return &logFields{
		ID:       rid,
		RemoteIP: c.RealIP(),
		Method:   req.Method,
		Host:     req.Host,
		Path:     req.URL.Path,
		Protocol: req.Proto,
	}
}

// newRequestID returns a time-ordered request ID.
//
// uuid is standard library as of Go 1.27, replacing the hand-rolled v4
// generator this used to carry. V7 is preferred over V4 here because its
// leading 48 bits are a timestamp, so IDs sort chronologically — useful when
// grepping or indexing logs.
func newRequestID() string {
	return uuid.NewV7().String()
}

// GetRequestContext retrieves the RequestContext embedded in ctx.
// It checks both direct type assertion and context.Value for the case where
// ctx has been further wrapped downstream.
func GetRequestContext(ctx context.Context) (*RequestContext, error) {
	if rctx, ok := ctx.(*RequestContext); ok {
		return rctx, nil
	}
	if rctx, ok := ctx.Value(RequestContextKey{}).(*RequestContext); ok {
		return rctx, nil
	}
	return nil, errors.New("context does not contain a RequestContext")
}

// MustRequestContext is like GetRequestContext but panics on failure.
// Use only in code paths where the middleware is guaranteed to have run.
func MustRequestContext(ctx context.Context) *RequestContext {
	rctx, err := GetRequestContext(ctx)
	if err != nil {
		panic(err)
	}
	return rctx
}

// RequestID returns the ID assigned to this request, which is also sent back
// in the X-Request-Id response header. Returns "" outside a request.
func RequestID(ctx context.Context) string {
	rctx, err := GetRequestContext(ctx)
	if err != nil {
		return ""
	}
	return rctx.logFields.ID
}

// StartTime returns the time the request was received.
func StartTime(ctx context.Context) time.Time {
	return MustRequestContext(ctx).startTime
}

// SetRequestStatus records the application-level HTTP status on the
// RequestContext so it is reflected in the final log line.
func SetRequestStatus(ctx context.Context, httpCode int) *RequestContext {
	rctx := MustRequestContext(ctx)
	rctx.logFields.HTTPCode = httpCode
	return rctx
}
