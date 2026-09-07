// Package echomw adapts the shared request pipeline to Echo, and holds the
// HTTP-only edge middleware that has no meaning on other transports.
//
// Everything here is either a translation layer over app/context and
// app/middleware, or a genuinely HTTP-shaped concern — CORS, gzip, security
// headers, body limits. Cross-cutting behaviour (identity, auth, clock,
// logging, error classification) does not belong in this package; it belongs in
// app/middleware as a Policy, where gRPC and GraphQL get it too.
package echomw

import (
	appctx "github.com/pivotkernel/gothend/app/context"
	apperror "github.com/pivotkernel/gothend/app/errors"
	"github.com/pivotkernel/gothend/app/middleware"
	"github.com/pivotkernel/gothend/internal/config"
	"github.com/pivotkernel/gothend/internal/response"

	"github.com/labstack/echo/v5"
)

// RequestContext is the Echo end of the shared pipeline. It
//   - opens a RequestContext and puts it on the request,
//   - echoes the correlation ID back as X-Request-Id,
//   - runs the shared policy chain,
//   - recovers panics anywhere in the chain,
//   - hands every error to ErrorHandler for one-place rendering,
//   - emits exactly one structured log line per request.
//
// The gRPC interceptor in app/middleware/grpcmw is the same six steps against
// the same helpers; only the framework primitives differ.
func RequestContext(cfg *config.Config, chain *middleware.Chain) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) (err error) {
			info := RequestInfo(c)

			rctx, ctx := appctx.Start(c.Request().Context(), cfg, info)
			c.Response().Header().Set(appctx.HeaderRequestID, rctx.ID())
			c.SetRequest(c.Request().WithContext(ctx))

			// recover() only reports a panic when called directly by the
			// deferred function, so this cannot move into app/context — which
			// is why RequestContext.Panic takes the recovered value instead of
			// recovering itself.
			defer func() {
				if rvr := recover(); rvr != nil {
					err = rctx.Panic(rvr)
				}

				if err != nil {
					err = ErrorHandler(c, err)
				}

				// Only Fail sets HTTPCode, so a request that succeeded would
				// still be sitting at 0. Read the status actually written to
				// the wire instead.
				if rctx.HTTPCode() == 0 {
					if resp, _ := echo.UnwrapResponse(c.Response()); resp != nil {
						rctx.SetHTTPCode(resp.Status)
					}
				}

				rctx.Finish()
			}()

			// A failing policy aborts before the handler; the deferred block
			// renders and logs it like any other error.
			pctx, err := chain.Apply(ctx, info)
			if err != nil {
				return err
			}
			c.SetRequest(c.Request().WithContext(pctx))

			return next(c)
		}
	}
}

// RequestInfo projects an Echo request onto the transport-neutral shape the
// shared pipeline consumes.
func RequestInfo(c *echo.Context) appctx.RequestInfo {
	req := c.Request()

	return appctx.RequestInfo{
		Method:   req.Method,
		Path:     routePath(c),
		Protocol: req.Proto,
		RemoteIP: c.RealIP(),
		Host:     req.Host,
		Header:   req.Header.Get,
		Query:    c.QueryParam,
	}
}

// routePath prefers the matched route template over the request URI, so log and
// pprof-label cardinality stays bounded by route count rather than by traffic.
// Before routing has run — this middleware is registered with Pre — the
// template is not known yet and the raw path is the only thing available.
func routePath(c *echo.Context) string {
	if path := c.Path(); path != "" {
		return path
	}
	return c.Request().URL.Path
}

// RoutePath upgrades the log line's path from the raw request URI to the matched
// route template.
//
// RequestContext runs with Pre, before the router has matched, where c.Path() is
// still empty — so it has to settle for the URI, whose cardinality is unbounded
// by traffic. This runs in the Use chain, after matching, and is registered
// unconditionally: bounded log dimensions are not an opt-in.
func RoutePath() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if path := c.Path(); path != "" {
				if rctx, err := appctx.GetRequestContext(c.Request().Context()); err == nil {
					rctx.SetPath(path)
				}
			}
			return next(c)
		}
	}
}

// ErrorHandler records err on the request and renders the JSON envelope.
//
// It is wired in two places: this package's RequestContext middleware, for
// errors returned through the chain, and Echo's own HTTPErrorHandler, for
// errors Echo raises outside it. Both land on the same classification.
func ErrorHandler(c *echo.Context, err error) error {
	perr := record(c, err)

	resp, _ := echo.UnwrapResponse(c.Response())

	// A committed response — a stream, or an envelope already written — cannot
	// be replaced. The error is still recorded for the log line.
	if resp != nil && resp.Committed {
		return nil
	}

	if werr := response.Write(c, perr); werr != nil {
		// The envelope itself could not be written. Surface it to Echo's
		// HTTPErrorHandler, which logs it. Re-entering here is harmless: the
		// response is committed by then and short-circuits above.
		return werr
	}

	return nil
}

// record classifies err and attaches it to the request's log fields.
func record(c *echo.Context, err error) *apperror.Error {
	rctx, rerr := appctx.GetRequestContext(c.Request().Context())
	if rerr != nil {
		// The pipeline never ran — an error raised before Pre, or a handler
		// exercised directly in a test. Classify without recording.
		return apperror.Resolve(err)
	}
	return rctx.Fail(err)
}
