package response

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

var (
	successCode     = 0
	successMessage  = http.StatusText(http.StatusOK)
	successHttpCode = http.StatusOK
)

func defaultReponseBase() *Response {
	return &Response{
		Code:       successCode,
		Message:    successMessage,
		httpStatus: successHttpCode,
	}
}

func New(opts ...ReponseOption) *Response {
	resp := defaultReponseBase()

	for _, op := range opts {
		op(resp)
	}

	return resp
}

func Parse(c *echo.Context, opts ...ReponseOption) error {
	return New(opts...).Parse(c)
}

type (
	ReponseOption func(resp *Response)

	Response struct {
		Code    int    `json:"code"`
		Message string `json:"message"`

		// internal use
		httpStatus int

		// The Data field contains the actual response data
		Data any `json:"data,omitempty"`

		// Meta provides additional information about the data, such as its type or kind.y.
		Meta any `json:"meta,omitempty"`
	}
)

func (r *Response) Parse(c *echo.Context) error {
	return c.JSON(r.httpStatus, r)
}
