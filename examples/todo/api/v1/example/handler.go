package example

import (
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/pivotkernel/gothend/httpserver/request"
	"github.com/pivotkernel/gothend/httpserver/response"
	"github.com/pivotkernel/gothend/httpserver/router"
)

// Handler is the reference resource for this template: copy this file when you
// add a resource of your own.
//
// Two rules make it work:
//
//   - Register() declares the URL group. Every other exported method that takes
//     no arguments and returns *router.Route is auto-discovered by router.Reflect,
//     so new endpoints need no registration step.
//   - The closure passed to Do() is re-invoked on every request, so DTOs declared
//     inside it are per-request state. Never hoist them into the struct.
var _ router.AppHandler = (*Handler)(nil)

type Handler struct {
	repo Repository
}

// NewHandler is the fx constructor. Dependencies arrive as parameters — the
// container resolves them from api/v1/module.go.
func NewHandler(repo Repository) *Handler {
	return &Handler{repo: repo}
}

// Register mounts this resource at /api/v1/examples.
func (h *Handler) Register() *router.Handler {
	return router.New(
		router.Group("/examples"),
	)
}

// List handles GET /api/v1/examples.
func (h *Handler) List() *router.Route {
	return router.GET("").Do(func() []router.H {
		return []router.H{
			func(c *echo.Context) error {
				items, err := h.repo.List(c.Request().Context())
				if err != nil {
					return err
				}

				return response.Parse(c, response.Meta(items))
			},
		}
	})
}

// Get handles GET /api/v1/examples/:id.
func (h *Handler) Get() *router.Route {
	return router.GET("/:id").Do(func() []router.H {
		params := &GetParams{}

		return []router.H{
			// Runs first: binds the path value and validates it. A non-nil error
			// short-circuits the chain and is rendered by appctx.ErrorHandler.
			request.Validate(request.ParamsParser(params)),

			func(c *echo.Context) error {
				item, err := h.repo.Get(c.Request().Context(), params.ID)
				if err != nil {
					return err
				}

				return response.Parse(c, response.Data(item))
			},
		}
	})
}

// Create handles POST /api/v1/examples.
func (h *Handler) Create() *router.Route {
	return router.POST("").Do(func() []router.H {
		body := &CreateRequest{}

		return []router.H{
			request.Validate(request.BodyParser(body)),

			func(c *echo.Context) error {
				item := &Example{Name: body.Name, Note: body.Note}
				if err := h.repo.Create(c.Request().Context(), item); err != nil {
					return err
				}

				return response.Parse(c,
					response.Data(item),
					response.Status(http.StatusCreated),
				)
			},
		}
	})
}
