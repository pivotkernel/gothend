package router

import (
	"context"

	"github.com/labstack/echo/v5"
)

type (
	H = echo.HandlerFunc
	M = echo.MiddlewareFunc
	R = func(*echo.Group)
)

type ScopeHandler func() []H

type AppRouter interface {
	Register(ctx context.Context)
}
