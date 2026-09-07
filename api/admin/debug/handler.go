package debug

import (
	"net/http"
	"net/http/pprof"
	"strings"

	"github.com/labstack/echo/v5"
	"github.com/pivotkernel/gothend/app/router"
	"github.com/pivotkernel/gothend/internal/config"
)

// Handler mounts the net/http/pprof endpoints under the admin prefix.
//
// The draw in Go 1.27 is the goroutineleak profile, promoted from experiment to
// generally available. Unlike the goroutine profile, which dumps every live
// goroutine and leaves you to read them, goroutineleak reports only goroutines
// blocked on a concurrency primitive that can never be signalled — a leak that
// would otherwise surface as slow, unexplained memory growth:
//
//	go tool pprof http://localhost:3000/api/admin/debug/pprof/goroutineleak
//
// Go 1.27 also carries runtime/pprof goroutine labels into traceback headers
// for modules declaring go 1.27+, so a leaked goroutine names the route it came
// from — appctx.Middleware sets those labels whenever this is enabled. Opt out
// with GODEBUG=tracebacklabels=0.
//
// Disabled unless API_ADMIN_PPROF_ENABLE=true. These endpoints expose stack
// traces, the process command line, and heap contents; put authentication in
// front of the admin group before enabling them anywhere reachable.
var _ router.AppHandler = (*Handler)(nil)

type Handler struct {
	cfg *config.Config
}

// NewHandler is the fx constructor for Handler.
func NewHandler(cfg *config.Config) *Handler {
	return &Handler{cfg: cfg}
}

func (h *Handler) Register() *router.Handler {
	return router.New(
		router.Group("/debug"),
	)
}

// Routes registers the pprof handlers directly on the Echo group.
//
// router.Add is the escape hatch for handlers that are already http.Handlers:
// it hands over the *echo.Group instead of going through the Route builder.
func (h *Handler) Routes() *router.Route {
	return router.Add(func(g *echo.Group) {
		if !h.cfg.API.Admin.Pprof {
			return
		}

		wrap := func(fn http.HandlerFunc) echo.HandlerFunc {
			return echo.WrapHandler(fn)
		}

		// The index links to profiles relatively, so it only resolves correctly
		// from a trailing slash.
		g.GET("/pprof", func(c *echo.Context) error {
			return c.Redirect(http.StatusMovedPermanently, c.Request().URL.Path+"/")
		})
		g.GET("/pprof/", index)

		// cmdline, profile, symbol and trace are not entries in the profile
		// registry — net/http/pprof registers them as their own routes, so they
		// need explicit handlers rather than the named-profile path below.
		g.GET("/pprof/cmdline", wrap(pprof.Cmdline))
		g.GET("/pprof/profile", wrap(pprof.Profile))
		g.GET("/pprof/symbol", wrap(pprof.Symbol))
		g.POST("/pprof/symbol", wrap(pprof.Symbol))
		g.GET("/pprof/trace", wrap(pprof.Trace))

		// Everything else is a registered profile: goroutineleak, goroutine,
		// heap, allocs, block, mutex, threadcreate.
		g.GET("/pprof/*", named)
	})
}

// index renders the profile listing.
//
// pprof.Index dispatches on the URL: it treats the path as a named profile only
// when it starts with "/debug/pprof/", and otherwise renders the listing.
// Mounted under the admin prefix that check never matches, so the path is
// rewritten on a copy of the request to get the behaviour net/http/pprof
// intends. The copy matters — mutating the live request would corrupt the URL
// the logging middleware reports.
func index(c *echo.Context) error {
	r := c.Request().Clone(c.Request().Context())
	r.URL.Path = "/debug/pprof/"

	pprof.Index(c.Response(), r)
	return nil
}

// named serves one profile by name, bypassing pprof.Index's path sniffing.
func named(c *echo.Context) error {
	name := strings.Trim(c.PathValues().GetOr("*", ""), "/")
	if name == "" {
		return index(c)
	}

	// pprof.Handler renders its own 404 for an unregistered name.
	return echo.WrapHandler(pprof.Handler(name))(c)
}
