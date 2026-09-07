package todo

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/pivotkernel/gothend/app/dto"
	apperror "github.com/pivotkernel/gothend/app/errors"
	"github.com/pivotkernel/gothend/app/router"
	"github.com/pivotkernel/gothend/app/service"
	"github.com/pivotkernel/gothend/internal/response"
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
			item, err := h.todos.Create(c.Request().Context(), input)
			if errors.Is(err, service.ErrInvalidTodoText) {
				return apperror.NewError(apperror.ErrValidationError, apperror.Message(err.Error()))
			}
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
