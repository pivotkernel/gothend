package health

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/pivotkernel/gothend/config"
	"github.com/pivotkernel/gothend/httpserver/router"
)

type stubPinger struct{ err error }

func (s stubPinger) Ping(context.Context) error { return s.err }
func (s stubPinger) Names() []string            { return []string{"stub"} }

func serve(t *testing.T, db pinger, path string) int {
	t.Helper()
	e := echo.New()
	h := &Handler{cfg: &config.Config{App: &config.App{Name: "svc"}}, db: db}
	if err := router.RegisterEcho(e.Group(""), []router.AppHandler{h}); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec.Code
}

// The point of the split: a dead database must fail readiness but never
// liveness, or the orchestrator restarts every replica at once.
func TestProbes(t *testing.T) {
	down := stubPinger{err: errors.New("connection refused")}
	up := stubPinger{}

	tests := []struct {
		name string
		db   pinger
		path string
		want int
	}{
		{"livez ignores database down", down, "/health/livez", http.StatusOK},
		{"readyz fails when database down", down, "/health/readyz", http.StatusServiceUnavailable},
		{"readyz ok when database up", up, "/health/readyz", http.StatusOK},
		{"legacy alias follows readiness", down, "/health", http.StatusServiceUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := serve(t, tt.db, tt.path); got != tt.want {
				t.Errorf("GET %s = %d, want %d", tt.path, got, tt.want)
			}
		})
	}
}
