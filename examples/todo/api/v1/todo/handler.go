package todo

import (
	"net/http"

	"github.com/labstack/echo/v5"
	apperror "github.com/pivotkernel/gothend/apperror"
	"github.com/pivotkernel/gothend/examples/todo/app/dto"
	"github.com/pivotkernel/gothend/examples/todo/app/service"
	"github.com/pivotkernel/gothend/httpserver/response"
	"github.com/pivotkernel/gothend/httpserver/router"
)

var _ router.AppHandler = (*Handler)(nil)

type Handler struct{ todos *service.TodoService }

func NewHandler(todos *service.TodoService) *Handler { return &Handler{todos: todos} }

func (h *Handler) Register() *router.Handler { return router.New(router.Group("/todos")) }

func (h *Handler) Create() *router.Route {
	return router.POST("").Do(func() []router.H {
		return []router.H{func(c *echo.Context) error {
			var input dto.NewTodo
			if err := c.Bind(&input); err != nil {
				return apperror.ErrBadRequest
			}
			// Service errors carry their own classification, so returning
			// them unchanged is enough — echomw.ErrorHandler resolves and
			// renders. Mapping them here is what used to make REST, gRPC and
			// GraphQL disagree about the same failure.
			item, err := h.todos.Create(c.Request().Context(), input)
			if err != nil {
				return err
			}
			return response.Parse(c, response.Data(item), response.Status(http.StatusCreated))
		}}
	})
}

func (h *Handler) List() *router.Route {
	return router.GET("").Do(func() []router.H {
		return []router.H{func(c *echo.Context) error {
			items, err := h.todos.List(c.Request().Context())
			if err != nil {
				return err
			}
			return response.Parse(c, response.Data(items))
		}}
	})
}
