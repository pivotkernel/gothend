package httpserver

import (
	"context"
	"errors"
	"fmt"
	"net"
	nethttp "net/http"
	"strconv"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/pivotkernel/gothend/config"
	"github.com/pivotkernel/gothend/httpserver/echomw"
	"github.com/pivotkernel/gothend/httpserver/request"
	"github.com/pivotkernel/gothend/httpserver/router"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

type Params struct {
	fx.In
	Lc         fx.Lifecycle
	Config     *config.Config
	Echo       *echo.Echo
	Middleware *echomw.Middleware
	Router     *router.Router
	Log        *zap.Logger
	Shutdown   fx.Shutdowner
}

type Server struct {
	params   Params
	server   *nethttp.Server
	listener net.Listener
}

func NewServer(p Params) *Server { return &Server{params: p} }

func (s *Server) start(ctx context.Context) error {
	if err := request.InitValidator(); err != nil {
		return fmt.Errorf("initialize validator: %w", err)
	}
	s.params.Middleware.Register()
	s.params.Router.Register(ctx)
	addr := net.JoinHostPort(s.params.Config.App.Host, strconv.Itoa(s.params.Config.App.Port))
	lis, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("listen http: %w", err)
	}
	s.listener = lis
	s.server = &nethttp.Server{
		Handler:             s.params.Echo,
		ReadHeaderTimeout:   10 * time.Second,
		ReadTimeout:         30 * time.Second,
		WriteTimeout:        60 * time.Second,
		IdleTimeout:         120 * time.Second,
		MaxHeaderValueCount: nethttp.DefaultMaxHeaderValueCount,
	}
	s.params.Log.Info("http server starting", zap.String("addr", lis.Addr().String()))
	go func() {
		if err := s.server.Serve(lis); err != nil && !errors.Is(err, nethttp.ErrServerClosed) {
			s.params.Log.Error("http server error", zap.Error(err))
			if err := s.params.Shutdown.Shutdown(fx.ExitCode(1)); err != nil {
				s.params.Log.Error("http shutdown error", zap.Error(err))
			}
		}
	}()
	return nil
}

func (s *Server) stop(ctx context.Context) error {
	if err := s.server.Shutdown(ctx); err != nil {
		return errors.Join(err, s.server.Close())
	}
	return nil
}

func (s *Server) SetupLifecycle() { s.params.Lc.Append(fx.Hook{OnStart: s.start, OnStop: s.stop}) }
