package greeter

import (
	"context"
	"strings"
	"unicode/utf8"

	appgrpc "github.com/pivotkernel/gothend/app/grpc"
	pb "github.com/pivotkernel/gothend/proto/greeter/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var _ appgrpc.Handler = (*Handler)(nil)

type Handler struct{ pb.UnimplementedGreeterServer }

func NewHandler() *Handler { return &Handler{} }

func (h *Handler) Register(s grpc.ServiceRegistrar) { pb.RegisterGreeterServer(s, h) }

func (h *Handler) SayHello(ctx context.Context, req *pb.SayHelloRequest) (*pb.SayHelloResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, status.FromContextError(err).Err()
	}
	name := strings.TrimSpace(req.GetName())
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return nil, status.Error(codes.InvalidArgument, "name must contain 1 to 100 characters")
	}
	return &pb.SayHelloResponse{Message: "Hello, " + name + "!"}, nil
}
