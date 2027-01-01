package router

import (
	"net/http"
	"strings"
)

type Route struct {
	prefix string
	method string
	path   string
	name   string

	Middlewares  []M
	ScopeHandler ScopeHandler
	Callback     R
}

type RouteOpt func(*Route) *Route

func NewRoute(opts ...RouteOpt) *Route {
	r := &Route{
		method: http.MethodGet,
	}
	for _, o := range opts {
		r = o(r)
	}
	return r
}

func (r *Route) SetPrefix(prefix string) {
	r.prefix = prefix
}

func (r *Route) Use(middlewares ...M) *Route {
	r.Middlewares = append(r.Middlewares, middlewares...)
	return r
}

func (r *Route) Method(method string) *Route {
	r.method = method
	return r
}

func (r *Route) GetMethod() string {
	return r.method
}

func (r *Route) GetName() string {
	return r.name
}

func (r *Route) GetPath() string {
	path := strings.TrimSuffix(r.path, "/")
	if path == "" {
		return path
	}
	return "/" + path
}

func (r *Route) GetFullPath() string {
	return r.prefix + r.GetPath()
}

func (r *Route) Path(path string) *Route {
	path = strings.TrimPrefix(path, "/")
	path = strings.TrimSuffix(path, "/")
	r.path = path
	return r
}

func (r *Route) Name(name string) *Route {
	r.name = name
	return r
}

func (r *Route) Do(scopeHandler func() []H) *Route {
	r.ScopeHandler = scopeHandler
	return r
}

func Add(callback R) *Route {
	r := NewRoute()
	r.Callback = callback
	return r
}

func GET(path string) *Route {
	return NewRoute().Method(http.MethodGet).Path(path)
}

func POST(path string) *Route {
	return NewRoute().Method(http.MethodPost).Path(path)
}

func PUT(path string) *Route {
	return NewRoute().Method(http.MethodPut).Path(path)
}

func DELETE(path string) *Route {
	return NewRoute().Method(http.MethodDelete).Path(path)
}

func OPTIONS(path string) *Route {
	return NewRoute().Method(http.MethodOptions).Path(path)
}

func PATCH(path string) *Route {
	return NewRoute().Method(http.MethodPatch).Path(path)
}
