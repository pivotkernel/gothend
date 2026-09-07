package grpc

import (
	"context"
	"runtime/debug"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// finish logs metadata only, keeping request payloads out of infrastructure logs.
func finish(log *zap.Logger, method string, start time.Time, err *error) {
	if p := recover(); p != nil {
		log.Error("grpc panic", zap.Any("panic", p), zap.ByteString("stack", debug.Stack()))
		*err = status.Error(codes.Internal, "internal server error")
	}
	fields := []zap.Field{zap.String("method", method), zap.String("code", status.Code(*err).String()), zap.Duration("latency", time.Since(start))}
	if *err != nil {
		log.Warn("grpc request", append(fields, zap.Error(*err))...)
	} else {
		log.Info("grpc request", fields...)
	}
}

func unaryInterceptor(log *zap.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (resp any, err error) {
		defer finish(log, info.FullMethod, time.Now(), &err)
		return next(ctx, req)
	}
}

func streamInterceptor(log *zap.Logger) grpc.StreamServerInterceptor {
	return func(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, next grpc.StreamHandler) (err error) {
		defer finish(log, info.FullMethod, time.Now(), &err)
		return next(srv, stream)
	}
}
