package router

import (
	"strings"

	"github.com/labstack/echo/v5"
	"go.uber.org/fx"
)

// Handler holds the route-group metadata for a single controller:
// its URL prefix, collected routes, and group-level middlewares.
// The name "Handler" is kept for consistency with the Registrar interface;
// think of it as "the thing a Registrar hands back".
type Handler struct {
	prefix      string
	Routes      []*Route
	Middlewares []M
}

// AppHandler is implemented by any feature controller that declares its routes.
// Register() returns the group metadata; every exported method returning
// *Route is auto-discovered by Reflect().
type AppHandler interface {
	Register() *Handler
}

// Opt is a functional option for Handler construction.
type Opt func(*Handler) *Handler

// New creates a Handler and applies the given options.
func New(opts ...Opt) *Handler {
	h := &Handler{}
	for _, o := range opts {
		h = o(h)
	}
	return h
}

// Group sets the URL prefix for this handler group and optionally attaches
// group-level middlewares.
func Group(prefix string, middleware ...M) Opt {
	return func(h *Handler) *Handler {
		h.Prefix(prefix)
		h.Middlewares = append(h.Middlewares, middleware...)
		return h
	}
}

// Use appends middlewares to the handler group without changing the prefix.
func Use(middleware ...M) Opt {
	return func(h *Handler) *Handler {
		h.Middlewares = append(h.Middlewares, middleware...)
		return h
	}
}

func (h *Handler) Add(routes ...*Route) *Handler {
	for _, r := range routes {
		r.SetPrefix(h.GetPrefix())
	}
	h.Routes = append(h.Routes, routes...)
	return h
}

func (h *Handler) IsEmptyPrefix() bool {
	return h.prefix == "" || h.prefix == "/"
}

func (h *Handler) GetPrefix() string {
	if h.prefix == "" {
		return ""
	}
	return "/" + h.prefix
}

func (h *Handler) Prefix(prefix string) {
	prefix = strings.TrimPrefix(prefix, "/")
	prefix = strings.TrimSuffix(prefix, "/")
	h.prefix = prefix
}

// ─── fx helpers ───────────────────────────────────────────────────────────────

// ProvideHandler registers constructor as an fx-provided Registrar
// tagged into the named group (use the Tag* constants from tags.go).
func ProvideHandler(constructor any, tag string) fx.Option {
	return fx.Provide(
		fx.Annotate(
			constructor,
			fx.As(new(AppHandler)),
			fx.ResultTags(tag),
		),
	)
}

// ProvideAdminHandler registers a Registrar into the admin-handler group.
func ProvideAdminHandler(constructor any) fx.Option {
	return ProvideHandler(constructor, TagAdminHandler)
}

// ProvideV1Handler registers a Registrar into the v1-handler group.
// Use this for all controllers that belong to the /v1 API version.
// When v2 is introduced, add ProvideV2Handler with TagV2Handler.
func ProvideV1Handler(constructor any) fx.Option {
	return ProvideHandler(constructor, TagV1Handler)
}

// ─── Echo wiring ──────────────────────────────────────────────────────────────

// RegisterEcho reflects each Registrar's routes and mounts them onto api.
func RegisterEcho(api *echo.Group, handlers []AppHandler) error {
	h, err := Reflect(handlers...)
	if err != nil {
		return err
	}

	for _, c := range h {
		group := api
		if !c.IsEmptyPrefix() {
			group = api.Group(c.GetPrefix(), c.Middlewares...)
		}

		for _, r := range c.Routes {
			if r.Callback != nil {
				r.Callback(group)
				continue
			}

			h := func(c *echo.Context) (err error) {
				for _, fn := range r.ScopeHandler() {
					if err = fn(c); err != nil {
						return err
					}
				}
				return
			}

			route := group.Add(r.GetMethod(), r.GetPath(), h, r.Middlewares...)
			route.Name = r.GetName()
		}
	}

	return nil
}
