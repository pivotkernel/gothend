package echomw_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/pivotkernel/gothend/config"
	"github.com/pivotkernel/gothend/httpserver"
	"github.com/pivotkernel/gothend/httpserver/echomw"
	"github.com/pivotkernel/gothend/policy"
	"go.uber.org/zap"
)

// A WebSocket upgrade lives as long as its connection, so the request timeout
// must not bound it; ordinary requests keep the deadline.
func TestRequestTimeoutSkipsWebSocketUpgrades(t *testing.T) {
	cfg := &config.Config{App: &config.App{Environment: config.Testing}}
	e := httpserver.NewEcho()
	echomw.NewMiddleware(e, cfg, zap.NewNop(), policy.NewChain(policy.ChainParams{})).Register()
	e.GET("/probe", func(c *echo.Context) error {
		if _, ok := c.Request().Context().Deadline(); ok {
			return c.String(http.StatusOK, "deadline")
		}
		return c.String(http.StatusOK, "none")
	})

	for _, tt := range []struct {
		name    string
		headers map[string]string
		want    string
	}{
		{"ordinary request", nil, "deadline"},
		{"websocket upgrade", map[string]string{"Upgrade": "websocket", "Connection": "keep-alive, Upgrade"}, "none"},
		{"upgrade header alone", map[string]string{"Upgrade": "websocket"}, "deadline"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/probe", nil)
			for k, v := range tt.headers {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if rec.Body.String() != tt.want {
				t.Fatalf("got %q, want %q", rec.Body.String(), tt.want)
			}
		})
	}
}
