package greeter

import (
	"context"
	"strings"
	"unicode/utf8"

	apperror "github.com/pivotkernel/gothend/app/errors"
	appgrpc "github.com/pivotkernel/gothend/app/grpc"
	pb "github.com/pivotkernel/gothend/proto/greeter/v1"
	"google.golang.org/grpc"
)

var _ appgrpc.Handler = (*Handler)(nil)

// ErrInvalidName is declared as an application error, not a gRPC status, so it
// would classify identically if this service ever grew a REST or GraphQL face.
var ErrInvalidName = apperror.NewError(
	apperror.ErrValidationError,
	apperror.Message("name must contain 1 to 100 characters"),
)

type Handler struct{ pb.UnimplementedGreeterServer }

func NewHandler() *Handler { return &Handler{} }

func (h *Handler) Register(s grpc.ServiceRegistrar) { pb.RegisterGreeterServer(s, h) }

func (h *Handler) SayHello(ctx context.Context, req *pb.SayHelloRequest) (*pb.SayHelloResponse, error) {
	// grpcmw.Resolve turns a context error into its exact gRPC code.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.GetName())
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return nil, ErrInvalidName
	}
	return &pb.SayHelloResponse{Message: "Hello, " + name + "!"}, nil
}
