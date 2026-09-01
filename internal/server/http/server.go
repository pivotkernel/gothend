package http

import (
	"context"
	"fmt"
	nethttp "net/http"
	"sync"
	"time"

	"github.com/pivotkernel/gothend/app/middleware"
	"github.com/pivotkernel/gothend/app/router"
	"github.com/pivotkernel/gothend/internal/config"
	"github.com/pivotkernel/gothend/internal/logger"
	"github.com/pivotkernel/gothend/internal/request"
	"github.com/pivotkernel/gothend/platform/manager"

	"github.com/labstack/echo/v5"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

type Server struct {
	lc         fx.Lifecycle
	cfg        *config.Config
	app        *echo.Echo
	middleware *middleware.Middleware
	router     *router.Router
	manager    *manager.DBManager
	log        *zap.Logger

	mu             sync.Mutex
	cancel         context.CancelFunc
	doneListeners  []chan struct{}
	signalChannels []chan struct{}
	isShuttingdown bool
}

type Params struct {
	fx.In

	Lc         fx.Lifecycle
	Config     *config.Config
	Echo       *echo.Echo
	Middleware *middleware.Middleware
	Router     *router.Router
	Manager    *manager.DBManager
	Log        *zap.Logger
}

func NewServer(p Params) *Server {
	return &Server{
		lc:         p.Lc,
		cfg:        p.Config,
		app:        p.Echo,
		middleware: p.Middleware,
		router:     p.Router,
		manager:    p.Manager,
		log:        p.Log,
	}
}

func (s *Server) start(ctx context.Context) {
	if !s.cfg.IsProd() {
		logger.Log(s.cfg)
	}

	if err := request.InitValidator(); err != nil {
		s.log.Panic("validator", zap.Error(err))
	}

	// Connect to the database
	if err := s.manager.Connect(); err != nil {
		s.log.Panic("failed to connect to the database", zap.Error(err))
	}

	// Ping the database
	if err := s.manager.Ping(ctx); err != nil {
		s.log.Panic("failed to ping the database", zap.Error(err))
	}

	// Register middlewares & routes.
	// Prefixed: /api/v1/examples, /api/admin/health
	s.middleware.Register()
	s.router.Register(s.app.Group(s.cfg.API.BasePath), s.cfg)

	srvCtx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	s.cancel = cancel
	s.mu.Unlock()

	// Start server
	go s.listenAndServe(srvCtx)

	s.notifyDone()
}

func (s *Server) stop(ctx context.Context) {
	s.isShuttingdown = true
	s.log.Info("Shutting down the app...")
	s.log.Info("Running cleanup tasks...")

	s.mu.Lock()
	cancel := s.cancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}

	s.notifyShutdown()
}

func (s *Server) listenAndServe(ctx context.Context) {
	addr := fmt.Sprintf("%s:%d", s.cfg.App.Host, s.cfg.App.Port)
	s.log.Info("http server starting", zap.String("addr", addr))

	sc := echo.StartConfig{
		Address: addr,

		// Echo does not set any http.Server timeouts of its own, which leaves a
		// connection able to hold a slot open indefinitely. BeforeServeFunc is
		// the hook for tightening that.
		BeforeServeFunc: func(srv *nethttp.Server) error {
			// Header read budget. Separate from the per-request
			// ContextTimeout middleware, which only starts once a request has
			// been routed.
			srv.ReadHeaderTimeout = 10 * time.Second
			srv.ReadTimeout = 30 * time.Second
			srv.WriteTimeout = 60 * time.Second
			srv.IdleTimeout = 120 * time.Second

			// Cap the number of header values parsed per request. Go 1.27 added
			// this; before it, only total header *size* was bounded, so a
			// request could carry tens of thousands of small headers and burn
			// CPU in the parser. Defaults to nethttp.DefaultMaxHeaderValueCount
			// (500) when left at zero — set explicitly so the limit is visible.
			srv.MaxHeaderValueCount = nethttp.DefaultMaxHeaderValueCount

			return nil
		},
	}

	if err := sc.Start(ctx, s.app); err != nil {
		s.log.Error("http server error", zap.Error(err))
	}
}

func (s *Server) notifyDone() {
	s.mu.Lock()
	listeners := make([]chan struct{}, len(s.doneListeners))
	copy(listeners, s.doneListeners)
	s.mu.Unlock()

	for _, l := range listeners {
		l <- struct{}{}
		<-l
		close(l)
	}
}

func (s *Server) notifyShutdown() {
	s.mu.Lock()
	channels := make([]chan struct{}, len(s.signalChannels))
	copy(channels, s.signalChannels)
	s.mu.Unlock()

	for _, l := range channels {
		l <- struct{}{}
	}

	for _, l := range channels {
		<-l
		close(l)
	}
}

func (s *Server) SetupLifecycle() {
	s.lc.Append(
		fx.StartStopHook(
			s.start,
			s.stop,
		),
	)
}
