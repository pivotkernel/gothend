package health

import (
	"context"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/pivotkernel/gothend/config"
	"github.com/pivotkernel/gothend/httpserver/response"
	"github.com/pivotkernel/gothend/httpserver/router"
	"github.com/pivotkernel/gothend/storage"
)

// Handler exposes the orchestrator probes under /api/admin/health:
//
//	GET /health/livez   liveness  — the process is up and serving HTTP
//	GET /health/readyz  readiness — every store the service opted into answers a
//	                    ping (none registered → always ready)
//	GET /health         alias of readyz, kept for existing callers
//
// The two must stay separate. A liveness probe that checks the database turns
// a database blip into a restart of every replica at once, which cannot fix
// the database and takes the service fully down. Point Kubernetes
// livenessProbe at /livez and readinessProbe at /readyz.
//
// It is also the template's example of a handler with infrastructure
// dependencies injected by fx — compare with api/v1/example, which depends on a
// repository interface instead.
var _ router.AppHandler = (*Handler)(nil)

// readyTimeout bounds the readiness ping so a hung dependency fails the probe
// instead of stalling it past the orchestrator's own timeout.
const readyTimeout = 2 * time.Second

// pinger is the slice of *storage.Manager the probes need.
type pinger interface {
	Ping(ctx context.Context) error
	Names() []string
}

type Handler struct {
	cfg *config.Config
	db  pinger
}

// NewHandler is the fx constructor for Handler.
func NewHandler(cfg *config.Config, m *storage.Manager) *Handler {
	return &Handler{cfg: cfg, db: m}
}

func (h *Handler) Register() *router.Handler {
	return router.New(
		router.Group("/health"),
	)
}

type status struct {
	Status      string `json:"status"`
	Service     string `json:"service"`
	Environment string `json:"environment"`

	// Stores lists the stores readiness checked; empty for a stateless
	// service. Omitted from liveness, which checks none.
	Stores []string `json:"stores,omitempty"`
}

// Live handles GET /api/admin/health/livez. It deliberately checks nothing
// external: answering at all is the signal.
func (h *Handler) Live() *router.Route {
	return router.GET("/livez").Do(func() []router.H {
		return []router.H{func(c *echo.Context) error {
			return response.Parse(c, response.Data(h.status("ok", nil)))
		}}
	})
}

// Ready handles GET /api/admin/health/readyz. Returns 503 while any registered
// connection is unreachable, so the replica is pulled from load balancing
// without being restarted.
func (h *Handler) Ready() *router.Route {
	return router.GET("/readyz").Do(func() []router.H {
		return []router.H{h.ready}
	})
}

// Check handles GET /api/admin/health — a readiness alias for callers that
// predate the livez/readyz split. Do not use it as a liveness probe.
func (h *Handler) Check() *router.Route {
	return router.GET("").Do(func() []router.H {
		return []router.H{h.ready}
	})
}

func (h *Handler) ready(c *echo.Context) error {
	ctx, cancel := context.WithTimeout(c.Request().Context(), readyTimeout)
	defer cancel()

	body, code := h.status("ok", h.db.Names()), http.StatusOK
	if err := h.db.Ping(ctx); err != nil {
		// Which store failed is logged by the manager, not exposed here.
		body.Status, code = "unavailable", http.StatusServiceUnavailable
	}

	return response.Parse(c, response.Data(body), response.Status(code))
}

func (h *Handler) status(s string, stores []string) status {
	return status{
		Status:      s,
		Service:     h.cfg.App.Name,
		Environment: h.cfg.App.Environment,
		Stores:      stores,
	}
}
