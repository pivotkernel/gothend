package grpcserver

import (
	"context"
	"fmt"
	"net"
	"strconv"

	"github.com/pivotkernel/gothend/config"
	"github.com/pivotkernel/gothend/grpcserver/grpcmw"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
)

type Params struct {
	fx.In
	Lifecycle fx.Lifecycle
	Config    *config.Config
	Log       *zap.Logger
	Shutdown  fx.Shutdowner

	// Interceptor is the gRPC end of the request pipeline shared with HTTP and
	// GraphQL — see grpcserver/grpcmw.
	Interceptor *grpcmw.Interceptor

	Handlers []Handler `group:"grpc-handlers"`
}

type Server struct {
	params   Params
	server   *grpc.Server
	health   *health.Server
	listener net.Listener
}

func NewServer(p Params) *Server {
	return &Server{params: p}
}

// SetupLifecycle starts the server with the app. Including the module is what
// enables gRPC; gate it with gothend.If to make it configurable.
func (s *Server) SetupLifecycle() {
	s.params.Lifecycle.Append(fx.Hook{OnStart: s.start, OnStop: s.stop})
}

func (s *Server) start(ctx context.Context) error {
	cfg := s.params.Config.GRPC
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	lis, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("listen grpc: %w", err)
	}
	s.listener = lis
	s.server = grpc.NewServer(s.params.Interceptor.ServerOptions()...)
	for _, handler := range s.params.Handlers {
		handler.Register(s.server)
	}
	s.health = health.NewServer()
	healthpb.RegisterHealthServer(s.server, s.health)
	if cfg.Reflection {
		reflection.Register(s.server)
	}
	// This is transport health; database readiness remains the HTTP admin probe.
	s.health.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	s.params.Log.Info("grpc server starting", zap.String("addr", lis.Addr().String()))
	go func() {
		if err := s.server.Serve(lis); err != nil {
			s.params.Log.Error("grpc server error", zap.Error(err))
			if err := s.params.Shutdown.Shutdown(fx.ExitCode(1)); err != nil {
				s.params.Log.Error("grpc shutdown error", zap.Error(err))
			}
		}
	}()
	return nil
}

func (s *Server) stop(ctx context.Context) error {
	s.health.Shutdown()
	done := make(chan struct{})
	go func() {
		s.server.GracefulStop()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		s.server.Stop()
		return ctx.Err()
	}
}
