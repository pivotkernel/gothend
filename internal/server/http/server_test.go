package http

import (
	"context"
	"net"
	nethttp "net/http"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/pivotkernel/gothend/app/middleware"
	"github.com/pivotkernel/gothend/app/middleware/echomw"
	"github.com/pivotkernel/gothend/app/router"
	"github.com/pivotkernel/gothend/internal/config"
	"go.uber.org/zap"
)

func testServer(port int) *Server {
	cfg := &config.Config{App: &config.App{Host: "127.0.0.1", Port: port}}
	e := echo.New()
	e.GET("/test", func(c *echo.Context) error { return c.NoContent(204) })
	return NewServer(Params{Config: cfg, Echo: e, Middleware: echomw.NewMiddleware(e, cfg, zap.NewNop(), middleware.NewChain(middleware.ChainParams{})), Router: router.NewRouter(router.RouterParams{}), Log: zap.NewNop()})
}

func TestStartContextDoesNotStopHTTP(t *testing.T) {
	s := testServer(0)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := s.start(ctx); err != nil {
		t.Fatal(err)
	}
	defer s.server.Close()
	cancel() // Fx's startup context is not the server lifetime.
	client := &nethttp.Client{Timeout: time.Second}
	res, err := client.Get("http://" + s.listener.Addr().String() + "/test")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 204 {
		t.Fatalf("status %d", res.StatusCode)
	}
	stopCtx, stopCancel := context.WithTimeout(context.Background(), time.Second)
	defer stopCancel()
	if err := s.stop(stopCtx); err != nil {
		t.Fatal(err)
	}
	conn, err := net.DialTimeout("tcp", s.listener.Addr().String(), time.Second)
	if err == nil {
		conn.Close()
		t.Fatal("listener still open after stop")
	}
}

func TestBindFailure(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer lis.Close()
	s := testServer(lis.Addr().(*net.TCPAddr).Port)
	if err := s.start(context.Background()); err == nil {
		t.Fatal("expected occupied port error")
	}
}

func TestStopDrainsActiveRequest(t *testing.T) {
	s := testServer(0)
	entered, release := make(chan struct{}), make(chan struct{})
	s.params.Echo.GET("/slow", func(c *echo.Context) error { close(entered); <-release; return c.NoContent(204) })
	if err := s.start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer s.server.Close()
	requestDone := make(chan error, 1)
	go func() {
		client := &nethttp.Client{Timeout: 3 * time.Second}
		res, err := client.Get("http://" + s.listener.Addr().String() + "/slow")
		if res != nil {
			res.Body.Close()
		}
		requestDone <- err
	}()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		close(release)
		t.Fatal("request did not start")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	stopped := make(chan error, 1)
	go func() { stopped <- s.stop(ctx) }()
	// Shutdown must wait for the handler to finish.
	select {
	case err := <-stopped:
		close(release)
		t.Fatalf("stopped before request completed: %v", err)
	case <-time.After(30 * time.Millisecond):
	}
	close(release)
	if err := <-requestDone; err != nil {
		t.Fatal(err)
	}
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
}
