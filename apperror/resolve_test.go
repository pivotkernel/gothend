package apperror

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
)

// Echo's built-in errors are an unexported type, so Resolve reaches them
// through the structural HTTPStatusCoder check rather than a type switch. This
// pins the status mapping.
func TestFromHTTPStatus(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		wantCode int
		wantHTTP int
	}{
		{"not found", http.StatusNotFound, ErrRouteNotFound.ErrorCode, http.StatusNotFound},
		{"unauthenticated", http.StatusUnauthorized, ErrUnauthenticated.ErrorCode, http.StatusUnauthorized},
		{"forbidden", http.StatusForbidden, ErrForbidden.ErrorCode, http.StatusForbidden},
		{"method not allowed", http.StatusMethodNotAllowed, ErrMethodNotAllowed.ErrorCode, http.StatusMethodNotAllowed},
		{"rate limited", http.StatusTooManyRequests, ErrTooManyRetries.ErrorCode, http.StatusTooManyRequests},
		{"timeout", http.StatusServiceUnavailable, ErrRequestTimeout.ErrorCode, http.StatusServiceUnavailable},

		// Unmapped statuses keep their own code but pick a side of the 4xx/5xx line.
		{"payload too large", http.StatusRequestEntityTooLarge, ErrBadRequest.ErrorCode, http.StatusRequestEntityTooLarge},
		{"bad gateway", http.StatusBadGateway, ErrUnknownError.ErrorCode, http.StatusBadGateway},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FromHTTPStatus(tt.status)

			if got.ErrorCode != tt.wantCode {
				t.Errorf("ErrorCode = %d, want %d", got.ErrorCode, tt.wantCode)
			}
			if got.HTTPCode != tt.wantHTTP {
				t.Errorf("HTTPCode = %d, want %d", got.HTTPCode, tt.wantHTTP)
			}
		})
	}
}

// The sentinels are package-level singletons; cloning must never mutate them.
func TestFromHTTPStatusDoesNotMutateSentinel(t *testing.T) {
	before := ErrBadRequest.HTTPCode

	_ = FromHTTPStatus(http.StatusRequestEntityTooLarge)

	if ErrBadRequest.HTTPCode != before {
		t.Fatalf("sentinel mutated: HTTPCode = %d, want %d",
			ErrBadRequest.HTTPCode, before)
	}
}

// Resolve is the single classification point every transport shares, so each
// branch of it is pinned here rather than in any one transport's tests.
func TestResolve(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantCode int
		wantHTTP int
	}{
		{"nil stays nil", nil, 0, 0},
		{"app error passes through", ErrNotFound, ErrNotFound.ErrorCode, http.StatusNotFound},
		{"wrapped app error is unwrapped", fmt.Errorf("service: %w", ErrForbidden), ErrForbidden.ErrorCode, http.StatusForbidden},
		{"echo error resolves by status", echo.ErrNotFound, ErrRouteNotFound.ErrorCode, http.StatusNotFound},
		{"echo 413 keeps its status", echo.ErrStatusRequestEntityTooLarge, ErrBadRequest.ErrorCode, http.StatusRequestEntityTooLarge},
		{"deadline is a timeout", context.DeadlineExceeded, ErrRequestTimeout.ErrorCode, ErrRequestTimeout.HTTPCode},
		{"cancel is not a server error", context.Canceled, ErrRequestCanceled.ErrorCode, StatusClientClosedRequest},
		{"unclassified is unknown", errors.New("raw driver failure"), ErrUnknownError.ErrorCode, http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Resolve(tt.err)

			if tt.err == nil {
				if got != nil {
					t.Fatalf("Resolve(nil) = %v, want nil", got)
				}
				return
			}
			if got.ErrorCode != tt.wantCode {
				t.Errorf("ErrorCode = %d, want %d", got.ErrorCode, tt.wantCode)
			}
			if got.HTTPCode != tt.wantHTTP {
				t.Errorf("HTTPCode = %d, want %d", got.HTTPCode, tt.wantHTTP)
			}
		})
	}
}

// An unclassified error must not describe itself: the resolved message is the
// sentinel's, and the cause is only ever attached for the log line.
func TestResolveDoesNotLeakUnknownCause(t *testing.T) {
	got := Resolve(errors.New("pq: password authentication failed"))

	if strings.Contains(got.Error(), "password") {
		t.Fatalf("cause leaked into client message: %q", got.Error())
	}
}

// Resolve must never hand back a sentinel: callers mutate HTTPCode on the
// result, and a shared pointer would corrupt it process-wide.
func TestResolveReturnsClone(t *testing.T) {
	before := ErrNotFound.HTTPCode

	got := Resolve(ErrNotFound)
	if got == ErrNotFound {
		t.Fatal("Resolve returned the sentinel itself")
	}
	got.HTTPCode = http.StatusTeapot

	if ErrNotFound.HTTPCode != before {
		t.Fatalf("sentinel mutated: HTTPCode = %d, want %d", ErrNotFound.HTTPCode, before)
	}
}
