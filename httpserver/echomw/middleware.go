package echomw

import (
	"context"
	"errors"
	"runtime/pprof"
	"strings"
	"time"

	appctx "github.com/pivotkernel/gothend/appctx"
	apperror "github.com/pivotkernel/gothend/apperror"
	"github.com/pivotkernel/gothend/config"
	"github.com/pivotkernel/gothend/policy"

	"github.com/labstack/echo/v5"
	echomiddleware "github.com/labstack/echo/v5/middleware"
	"go.uber.org/zap"
)

type Middleware struct {
	app   *echo.Echo
	cfg   *config.Config
	log   *zap.Logger
	chain *policy.Chain
}

func NewMiddleware(app *echo.Echo, cfg *config.Config, log *zap.Logger, chain *policy.Chain) *Middleware {
	return &Middleware{
		app:   app,
		cfg:   cfg,
		log:   log,
		chain: chain,
	}
}

// Register installs the HTTP chain.
//
// Two kinds of thing are registered here, and the distinction is the whole
// design: RequestContext is a thin adapter over behaviour shared with gRPC and
// GraphQL, while everything after it is HTTP-only by nature — there is no CORS
// preflight, no gzip Content-Encoding and no X-Frame-Options on an RPC stream.
// Adding a cross-cutting concern to this list, rather than as a
// policy.Policy, is what causes the two transports to drift apart.
func (m *Middleware) Register() {
	m.log.Info("request pipeline", zap.Strings("policies", m.chain.Names()))

	// Pre-middleware runs before routing.
	m.app.Pre(
		RequestContext(m.cfg, m.chain),
	)

	// Runs first in the Use chain: the router has matched by now, so the log
	// line can carry the route template instead of the raw URI.
	m.app.Use(RoutePath())

	// Security headers — sets X-Content-Type-Options, X-XSS-Protection, etc.
	m.app.Use(echomiddleware.SecureWithConfig(echomiddleware.SecureConfig{
		XSSProtection:         "1; mode=block",
		ContentTypeNosniff:    "nosniff",
		XFrameOptions:         "SAMEORIGIN",
		HSTSMaxAge:            31536000,
		ContentSecurityPolicy: "default-src 'self'",
	}))

	// CORS Middleware
	m.app.Use(echomiddleware.CORS("*"))

	// Gzip — compress responses larger than the default threshold.
	m.app.Use(echomiddleware.GzipWithConfig(echomiddleware.GzipConfig{
		Level: 5,
		// A compressing writer cannot be hijacked into a socket.
		Skipper: IsWebSocketUpgrade,
	}))

	// Global request timeout.
	//
	// Echo v5 hands this ErrorHandler *every* error from the chain, not just
	// deadline breaches — the DeadlineExceeded check lives in the default
	// handler. Overriding it without re-checking would relabel every error as a
	// timeout, so pass anything else through untouched for ErrorHandler to
	// render.
	m.app.Use(echomiddleware.ContextTimeoutWithConfig(echomiddleware.ContextTimeoutConfig{
		// A WebSocket upgrade lives as long as the connection; its messages get
		// the request budget individually instead — see wsserver.
		Skipper: IsWebSocketUpgrade,
		Timeout: policy.DefaultRequestTimeout,
		ErrorHandler: func(c *echo.Context, err error) error {
			if errors.Is(err, context.DeadlineExceeded) {
				return apperror.ErrRequestTimeout
			}
			return err
		},
	}))

	// Rate limiter — in-memory, per-IP.
	// Swap NewRateLimiterMemoryStore for a Redis-backed store in multi-replica deploys.
	m.app.Use(echomiddleware.RateLimiter(echomiddleware.NewRateLimiterMemoryStore(100)))

	// Body size limit — rejects payloads larger than 2 MB.
	// The gRPC equivalent is grpc.MaxRecvMsgSize, set in grpcmw.ServerOptions.
	m.app.Use(echomiddleware.BodyLimit(2 << 20)) // 2 MiB

	// Profiler labels, only when the pprof endpoints are exposed.
	if m.cfg.API.Admin.Pprof {
		m.app.Use(UseProfilerLabels())
	}
}

// IsWebSocketUpgrade reports whether c is a WebSocket handshake. Middleware
// that wraps the response writer or bounds the request's lifetime must skip
// these, or the connection cannot be hijacked or is cut off mid-session.
func IsWebSocketUpgrade(c *echo.Context) bool {
	req := c.Request()
	return strings.EqualFold(req.Header.Get("Upgrade"), "websocket") &&
		strings.Contains(strings.ToLower(req.Header.Get("Connection")), "upgrade")
}

// UseProfilerLabels tags each request's goroutine with runtime/pprof labels.
//
// Go 1.27 carries those labels into traceback headers for modules declaring
// go 1.27+, and the goroutineleak profile groups by them — so a goroutine
// leaked by a handler names the route that spawned it instead of showing a bare
// stack. (Opt out of the traceback half with GODEBUG=tracebacklabels=0.)
//
// Like RoutePath, this has to run in the Use chain rather than alongside
// RequestContext: RequestContext is registered with Pre, which executes before
// the router has matched, where c.Path() is still empty. Here the route
// template is available.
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
// provided lookup function. Returns apperror.ErrInvalidToken.
//
//	api.Group("/internal", echomw.WithKeyAuth(func(c *echo.Context, key string, _ echomiddleware.ExtractorSource) (bool, error) {
//	    return key == cfg.Auth.APIKey, nil
//	}))
//
// Reach for this only for HTTP-only edges. Authentication that must also cover
// gRPC or GraphQL belongs in a policy.Policy, so all three transports share
// one implementation — see app/middleware/policy.go.
func WithKeyAuth(validator echomiddleware.KeyAuthValidator) echo.MiddlewareFunc {
	return echomiddleware.KeyAuthWithConfig(echomiddleware.KeyAuthConfig{
		Validator: validator,
		ErrorHandler: func(c *echo.Context, err error) error {
			return ErrorHandler(c, apperror.ErrInvalidToken)
		},
	})
}

// WithTimeout returns a per-route context-timeout middleware.
//
//	api.Group("/export", echomw.WithTimeout(5*time.Minute))
func WithTimeout(d time.Duration) echo.MiddlewareFunc {
	return echomiddleware.ContextTimeout(d)
}
