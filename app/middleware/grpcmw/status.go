package grpcmw

import (
	"context"
	"errors"
	"net/http"

	apperror "github.com/pivotkernel/gothend/app/errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Resolve splits an error into the two things the gRPC edge needs: the
// *apperror.Error that feeds the shared request log, and the *status.Status
// that goes on the wire.
//
// Handlers are expected to return plain application errors — apperror
// sentinels, validation failures, wrapped service errors — exactly as the REST
// handlers do. This function is the only place that knows about gRPC codes,
// which is what lets api/grpc/* handlers stay free of transport mapping.
func Resolve(err error) (*apperror.Error, *status.Status) {
	if err == nil {
		return nil, status.New(codes.OK, "")
	}

	// An error that already carries a status — status.Error in a handler, or a
	// failure bubbling up from a downstream gRPC client — is authoritative about
	// its own code. Re-running it through apperror.Resolve would see only an
	// opaque error and flatten an InvalidArgument into an unknown 500, so keep
	// the code and back-fill the app error from it instead.
	if st, ok := status.FromError(err); ok && st.Code() != codes.OK {
		return apperror.FromHTTPStatus(HTTPCode(st.Code())), st
	}

	// Context failures have exact codes of their own here, and callers key
	// retry behaviour off them. Going through the HTTP status instead would
	// collapse a deadline into whatever ErrRequestTimeout maps to, losing the
	// distinction. The app error is still resolved normally, so the shared log
	// line keeps the same http_code an HTTP timeout would report.
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return apperror.Resolve(err), status.FromContextError(err)
	}

	perr := apperror.Resolve(err)
	return perr, status.New(Code(perr), perr.Error())
}

// Code maps a resolved application error onto a gRPC code.
//
// The mapping keys off HTTPCode rather than ErrorCode so that adding a sentinel
// to app/errors needs no change here: pick the right HTTP status once and both
// transports answer correctly.
func Code(err *apperror.Error) codes.Code {
	if err == nil {
		return codes.OK
	}

	switch err.HTTPCode {
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return codes.InvalidArgument
	case http.StatusUnauthorized:
		return codes.Unauthenticated
	case http.StatusForbidden:
		return codes.PermissionDenied
	case http.StatusNotFound:
		return codes.NotFound
	case http.StatusConflict:
		return codes.AlreadyExists
	case http.StatusPreconditionFailed:
		return codes.FailedPrecondition
	case http.StatusRequestEntityTooLarge, http.StatusTooManyRequests:
		return codes.ResourceExhausted
	case http.StatusMethodNotAllowed, http.StatusNotImplemented:
		return codes.Unimplemented
	case apperror.StatusClientClosedRequest:
		return codes.Canceled
	case http.StatusRequestTimeout, http.StatusGatewayTimeout:
		return codes.DeadlineExceeded
	case http.StatusServiceUnavailable:
		return codes.Unavailable
	}

	switch {
	case err.HTTPCode >= http.StatusInternalServerError:
		return codes.Internal
	case err.HTTPCode >= http.StatusBadRequest:
		return codes.InvalidArgument
	default:
		return codes.OK
	}
}

// HTTPCode is the inverse of Code, used to describe a gRPC-native failure in the
// shared log line's http_code dimension so one query spans both transports.
func HTTPCode(code codes.Code) int {
	switch code {
	case codes.OK:
		return http.StatusOK
	case codes.InvalidArgument, codes.OutOfRange:
		return http.StatusBadRequest
	case codes.Unauthenticated:
		return http.StatusUnauthorized
	case codes.PermissionDenied:
		return http.StatusForbidden
	case codes.NotFound:
		return http.StatusNotFound
	case codes.AlreadyExists, codes.Aborted:
		return http.StatusConflict
	case codes.FailedPrecondition:
		return http.StatusPreconditionFailed
	case codes.ResourceExhausted:
		return http.StatusTooManyRequests
	case codes.Unimplemented:
		return http.StatusNotImplemented
	case codes.Canceled:
		return apperror.StatusClientClosedRequest
	case codes.DeadlineExceeded:
		return http.StatusGatewayTimeout
	case codes.Unavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}
