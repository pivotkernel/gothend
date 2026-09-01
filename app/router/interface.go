package router

import "github.com/labstack/echo/v5"

type (
	H = echo.HandlerFunc
	M = echo.MiddlewareFunc
	R = func(*echo.Group)
)

type ScopeHandler func() []H

type ModuleRouter interface {
	Register(args ...any)
}
