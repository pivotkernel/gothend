package response

import (
	"net/http"
	"testing"

	apperror "github.com/pivotkernel/gothend/app/errors"
)

// Echo's built-in errors are an unexported type, so ParseError resolves them
// through echo.StatusCode rather than a type switch. This pins the mapping.
func TestFromHTTPStatus(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		wantCode int
		wantHTTP int
	}{
		{"not found", http.StatusNotFound, apperror.ErrRouteNotFound.ErrorCode, http.StatusNotFound},
		{"unauthenticated", http.StatusUnauthorized, apperror.ErrUnauthenticated.ErrorCode, http.StatusUnauthorized},
		{"forbidden", http.StatusForbidden, apperror.ErrForbidden.ErrorCode, http.StatusForbidden},
		{"method not allowed", http.StatusMethodNotAllowed, apperror.ErrMethodNotAllowed.ErrorCode, http.StatusMethodNotAllowed},
		{"rate limited", http.StatusTooManyRequests, apperror.ErrTooManyRetries.ErrorCode, http.StatusTooManyRequests},
		{"timeout", http.StatusServiceUnavailable, apperror.ErrRequestTimeout.ErrorCode, http.StatusServiceUnavailable},

		// Unmapped statuses keep their own code but pick a side of the 4xx/5xx line.
		{"payload too large", http.StatusRequestEntityTooLarge, apperror.ErrBadRequest.ErrorCode, http.StatusRequestEntityTooLarge},
		{"bad gateway", http.StatusBadGateway, apperror.ErrUnknownError.ErrorCode, http.StatusBadGateway},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := fromHTTPStatus(tt.status)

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
	before := apperror.ErrBadRequest.HTTPCode

	_ = fromHTTPStatus(http.StatusRequestEntityTooLarge)

	if apperror.ErrBadRequest.HTTPCode != before {
		t.Fatalf("sentinel mutated: HTTPCode = %d, want %d",
			apperror.ErrBadRequest.HTTPCode, before)
	}
}
