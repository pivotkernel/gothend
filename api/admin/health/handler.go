package health

import (
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/pivotkernel/gothend/app/router"
	"github.com/pivotkernel/gothend/internal/config"
	"github.com/pivotkernel/gothend/internal/response"
	"github.com/pivotkernel/gothend/platform/manager"
)

// Handler exposes a liveness/readiness probe at /api/admin/health.
//
// It is also the template's example of a handler with infrastructure
// dependencies injected by fx — compare with api/v1/example, which depends on a
// repository interface instead.
var _ router.AppHandler = (*Handler)(nil)

type Handler struct {
	cfg     *config.Config
	manager *manager.DBManager
}

// NewHandler is the fx constructor for Handler.
func NewHandler(cfg *config.Config, m *manager.DBManager) *Handler {
	return &Handler{cfg: cfg, manager: m}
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
	Database    string `json:"database"`
}

// Check handles GET /api/admin/health.
// Returns 503 when a registered database connection is unreachable, so
// orchestrators can act on it.
func (h *Handler) Check() *router.Route {
	return router.GET("").Do(func() []router.H {
		return []router.H{
			func(c *echo.Context) error {
				body := status{
					Status:      "ok",
					Service:     h.cfg.App.Name,
					Environment: h.cfg.App.Environment,
					Database:    "up",
				}
				code := http.StatusOK

				if err := h.manager.Ping(c.Request().Context()); err != nil {
					body.Status = "degraded"
					body.Database = "down"
					code = http.StatusServiceUnavailable
				}

				return response.Parse(c,
					response.Data(body),
					response.Status(code),
				)
			},
		}
	})
}
