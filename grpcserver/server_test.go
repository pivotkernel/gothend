package grpcserver

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/pivotkernel/gothend/config"
	"github.com/pivotkernel/gothend/policy"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

// recordingHandler proves feature handlers are registered before serving.
type recordingHandler struct{ registered bool }

func (h *recordingHandler) Register(grpc.ServiceRegistrar) { h.registered = true }

func TestLifecycle(t *testing.T) {
	var s *Server
	handler := &recordingHandler{}
	app := fx.New(fx.NopLogger,
		fx.Supply(&config.Config{GRPC: config.GRPCConfig{Host: "127.0.0.1", Port: 0}}, zap.NewNop()),
		fx.Provide(policy.NewChain),
		Module,
		ProvideHandler(func() *recordingHandler { return handler }),
		fx.Populate(&s),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := app.Stop(ctx); err != nil {
			t.Error(err)
		}
	})
	if !handler.registered {
		t.Fatal("feature handler was not registered")
	}
	client, err := grpc.NewClient(s.listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	res, err := healthpb.NewHealthClient(client).Check(ctx, &healthpb.HealthCheckRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != healthpb.HealthCheckResponse_SERVING {
		t.Fatalf("health: %v", res)
	}
}

func TestBindFailure(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer lis.Close()
	s := NewServer(Params{Config: &config.Config{GRPC: config.GRPCConfig{Host: "127.0.0.1", Port: lis.Addr().(*net.TCPAddr).Port}}})
	if err := s.start(context.Background()); err == nil {
		t.Fatal("expected occupied port error")
	}
}
