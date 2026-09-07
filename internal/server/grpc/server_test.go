package grpc

import (
	"context"
	"net"
	"testing"
	"time"

	grpcapi "github.com/pivotkernel/gothend/api/grpc"
	pb "github.com/pivotkernel/gothend/proto/greeter/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/pivotkernel/gothend/app/middleware"
	"github.com/pivotkernel/gothend/app/service"
	"github.com/pivotkernel/gothend/internal/config"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func TestLifecycle(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(map[bool]string{false: "disabled", true: "enabled"}[enabled], func(t *testing.T) {
			var s *Server
			app := fx.New(fx.NopLogger, fx.Supply(&config.Config{GRPC: config.GRPCConfig{Enable: enabled, Host: "127.0.0.1", Port: 0}}, zap.NewNop()), fx.Provide(middleware.NewChain), Module, service.Module(), grpcapi.Module(), fx.Populate(&s))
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
			if !enabled {
				if s.listener != nil {
					t.Fatal("disabled server opened listener")
				}
				return
			}
			client, err := grpc.NewClient(s.listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			greeting, err := pb.NewGreeterClient(client).SayHello(ctx, &pb.SayHelloRequest{Name: "Codex"})
			if err != nil || greeting.GetMessage() != "Hello, Codex!" {
				t.Fatalf("greeting=%v err=%v", greeting, err)
			}
			_, err = pb.NewGreeterClient(client).SayHello(ctx, &pb.SayHelloRequest{Name: "  "})
			if status.Code(err) != codes.InvalidArgument {
				t.Fatalf("validation: %v", err)
			}

			res, err := healthpb.NewHealthClient(client).Check(ctx, &healthpb.HealthCheckRequest{})
			if err != nil {
				t.Fatal(err)
			}
			if res.Status != healthpb.HealthCheckResponse_SERVING {
				t.Fatalf("health: %v", res)
			}
		})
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
