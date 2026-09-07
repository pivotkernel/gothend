package grpc

import (
	"context"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"testing"
)

func TestPanicRecovery(t *testing.T) {
	_, err := unaryInterceptor(zap.NewNop())(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/panic"}, func(context.Context, any) (any, error) { panic("secret") })
	if status.Code(err) != codes.Internal || status.Convert(err).Message() != "internal server error" {
		t.Fatalf("unary: %v", err)
	}
	err = streamInterceptor(zap.NewNop())(nil, nil, &grpc.StreamServerInfo{FullMethod: "/panic"}, func(any, grpc.ServerStream) error { panic("secret") })
	if status.Code(err) != codes.Internal {
		t.Fatalf("stream: %v", err)
	}
}
