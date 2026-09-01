package middleware

import (
	"context"
	"errors"
	"runtime/pprof"
	"time"

	appctx "github.com/pivotkernel/gothend/app/context"
	apperror "github.com/pivotkernel/gothend/app/errors"
	"github.com/pivotkernel/gothend/internal/config"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"go.uber.org/zap"
)

type Middleware struct {
	app *echo.Echo
	cfg *config.Config
	log *zap.Logger
}

func NewMiddleware(app *echo.Echo, cfg *config.Config, log *zap.Logger) *Middleware {
	return &Middleware{
		app: app,
		cfg: cfg,
		log: log,
	}
}

func (m *Middleware) Register() {
	// Pre-middleware runs before routing
	m.app.Pre(
		appctx.Middleware(m.cfg),
	)

	// Security headers — sets X-Content-Type-Options, X-XSS-Protection, etc.
	m.app.Use(middleware.SecureWithConfig(middleware.SecureConfig{
		XSSProtection:         "1; mode=block",
		ContentTypeNosniff:    "nosniff",
		XFrameOptions:         "SAMEORIGIN",
		HSTSMaxAge:            31536000,
		ContentSecurityPolicy: "default-src 'self'",
	}))

	// CORS Middleware
	m.app.Use(middleware.CORS("*"))

	// Gzip — compress responses larger than the default threshold.
	m.app.Use(middleware.GzipWithConfig(middleware.GzipConfig{
		Level: 5,
	}))

	// Global request timeout.
	//
	// Echo v5 hands this ErrorHandler *every* error from the chain, not just
	// deadline breaches — the DeadlineExceeded check lives in the default
	// handler. Overriding it without re-checking would relabel every error as a
	// timeout, so pass anything else through untouched for appctx.ErrorHandler
	// to render.
	m.app.Use(middleware.ContextTimeoutWithConfig(middleware.ContextTimeoutConfig{
		Timeout: 60 * time.Second,
		ErrorHandler: func(c *echo.Context, err error) error {
			if errors.Is(err, context.DeadlineExceeded) {
				return apperror.ErrRequestTimeout
			}
			return err
		},
	}))

	// Rate limiter — in-memory, per-IP.
	// Swap NewRateLimiterMemoryStore for a Redis-backed store in multi-replica deploys.
	m.app.Use(middleware.RateLimiter(middleware.NewRateLimiterMemoryStore(100)))

	// Body size limit — rejects payloads larger than 2 MB.
	m.app.Use(middleware.BodyLimit(2 << 20)) // 2 MiB

	// Profiler labels, only when the pprof endpoints are exposed.
	if m.cfg.API.Admin.Pprof {
		m.app.Use(UseProfilerLabels())
	}
}

// UseProfilerLabels tags each request's goroutine with runtime/pprof labels.
//
// Go 1.27 carries those labels into traceback headers for modules declaring
// go 1.27+, and the goroutineleak profile groups by them — so a goroutine
// leaked by a handler names the route that spawned it instead of showing a bare
// stack. (Opt out of the traceback half with GODEBUG=tracebacklabels=0.)
//
// This has to run in the Use chain rather than alongside appctx.Middleware:
// appctx is registered with Pre, which executes before the router has matched,
// where c.Path() is still empty. Here the route template is available.
func UseProfilerLabels() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) (err error) {
			// c.Path() is the route template ("/api/v1/examples/:id"), not the
			// request URI, so label cardinality stays bounded by route count.
			labels := pprof.Labels(
				"route", c.Path(),
				"method", c.Request().Method,
				"request_id", appctx.RequestID(c.Request().Context()),
			)

			pprof.Do(c.Request().Context(), labels, func(ctx context.Context) {
				c.SetRequest(c.Request().WithContext(ctx))
				err = next(c)
			})

			return err
		}
	}
}

// WithKeyAuth returns a key-auth middleware that validates tokens against the
// provided lookup function.  Returns apperror.ErrInvalidToken
//
//	api.Group("/internal", middleware.WithKeyAuth(func(c *echo.Context, key string, _ middleware.ExtractorSource) (bool, error) {
//	    return key == cfg.Auth.APIKey, nil
//	}))
func WithKeyAuth(validator middleware.KeyAuthValidator) echo.MiddlewareFunc {
	return middleware.KeyAuthWithConfig(middleware.KeyAuthConfig{
		Validator: validator,
		ErrorHandler: func(c *echo.Context, err error) error {
			return appctx.ErrorHandler(c, apperror.ErrInvalidToken)
		},
	})
}

// WithTimeout returns a per-route context-timeout middleware.
//
//	api.Group("/export", middleware.WithTimeout(5*time.Minute))
func WithTimeout(d time.Duration) echo.MiddlewareFunc {
	return middleware.ContextTimeout(d)
}
