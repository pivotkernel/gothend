package middleware

import (
	"context"
	"testing"
	"time"

	appctx "github.com/pivotkernel/gothend/app/context"
	apperror "github.com/pivotkernel/gothend/app/errors"
	"github.com/pivotkernel/gothend/internal/config"
	"github.com/pivotkernel/gothend/pkg/datetime"
	"go.uber.org/zap"
)

func policy(env string) *DatetimePolicy {
	return NewDatetimePolicy(zap.NewNop(), &config.Config{App: &config.App{Environment: env}})
}

// The override is a development affordance; it must not be reachable in
// production even if the parameter is supplied.
func TestDatetimePolicyOverrideIsDevOnly(t *testing.T) {
	const mocked = "2024-01-15T09:00:00+07:00"
	want, err := time.Parse(dateFormat, mocked)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		env      string
		override bool
	}{
		{config.Development, true},
		{config.Production, false},
		{config.Testing, false},
	}

	for _, tt := range tests {
		t.Run(tt.env, func(t *testing.T) {
			info := appctx.RequestInfo{Query: func(string) string { return mocked }}

			ctx, err := policy(tt.env).Apply(context.Background(), info)
			if err != nil {
				t.Fatal(err)
			}

			got := datetime.FromContext(ctx).ToTime()
			if tt.override && !got.Equal(want) {
				t.Fatalf("clock = %v, want the mocked %v", got, want)
			}
			if !tt.override && got.Equal(want) {
				t.Fatalf("clock was overridden in %s", tt.env)
			}
		})
	}
}

// A policy failure has to be an application error, or the transports cannot
// render it consistently — the whole point of returning it rather than writing
// a response.
func TestDatetimePolicyRejectsUnparseableDate(t *testing.T) {
	info := appctx.RequestInfo{Query: func(string) string { return "yesterday" }}

	_, err := policy(config.Development).Apply(context.Background(), info)
	if err == nil {
		t.Fatal("accepted an unparseable date")
	}
	if got := apperror.Resolve(err); got.ErrorCode != apperror.ErrValidationError.ErrorCode {
		t.Fatalf("error code = %d, want %d", got.ErrorCode, apperror.ErrValidationError.ErrorCode)
	}
}

// gRPC has no query string, so Param must fall back to metadata — otherwise the
// policy is silently inert on that transport.
func TestDatetimePolicyReadsHeaderWhenNoQuery(t *testing.T) {
	const mocked = "2024-01-15T09:00:00+07:00"
	want, _ := time.Parse(dateFormat, mocked)

	info := appctx.RequestInfo{Header: func(key string) string {
		if key == ParamMockDate {
			return mocked
		}
		return ""
	}}

	ctx, err := policy(config.Development).Apply(context.Background(), info)
	if err != nil {
		t.Fatal(err)
	}
	if got := datetime.FromContext(ctx).ToTime(); !got.Equal(want) {
		t.Fatalf("clock = %v, want %v", got, want)
	}
}

// A config with no App section must not take down every request on every
// transport.
func TestDatetimePolicyToleratesEmptyConfig(t *testing.T) {
	p := NewDatetimePolicy(zap.NewNop(), &config.Config{})

	if _, err := p.Apply(context.Background(), appctx.RequestInfo{}); err != nil {
		t.Fatal(err)
	}
}

// Chain must stop at the first failure and name the policy that failed.
func TestChainStopsAtFirstFailure(t *testing.T) {
	ran := false
	c := NewChain(ChainParams{Policies: []Policy{
		failing{},
		recording{ran: &ran},
	}})

	_, err := c.Apply(context.Background(), appctx.RequestInfo{})
	if err == nil {
		t.Fatal("expected failure")
	}
	if ran {
		t.Fatal("later policy ran after a failure")
	}
	if got := apperror.Resolve(err); got.ErrorCode != apperror.ErrForbidden.ErrorCode {
		t.Fatalf("error code = %d, want %d", got.ErrorCode, apperror.ErrForbidden.ErrorCode)
	}
}

type failing struct{}

func (failing) Name() string { return "failing" }
func (failing) Apply(ctx context.Context, _ appctx.RequestInfo) (context.Context, error) {
	return ctx, apperror.ErrForbidden
}

type recording struct{ ran *bool }

func (recording) Name() string { return "recording" }
func (r recording) Apply(ctx context.Context, _ appctx.RequestInfo) (context.Context, error) {
	*r.ran = true
	return ctx, nil
}
