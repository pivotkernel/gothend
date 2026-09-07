// Package middleware holds the transport-neutral half of the request pipeline.
//
// A Policy is a piece of cross-cutting behaviour expressed purely as a
// context.Context transformation: it may read the request's transport facts, but
// it cannot write headers, set a status, or otherwise touch the wire. That
// restriction is what makes a Policy reusable — the same auth, tenancy or clock
// policy runs unchanged behind REST, GraphQL and gRPC.
//
// Anything that does need the wire (CORS, gzip, security headers, message size
// limits) belongs in the transport-specific subpackages instead: echomw,
// grpcmw, gqlmw.
package middleware

import (
	"context"
	"fmt"
	"time"

	appctx "github.com/pivotkernel/gothend/app/context"
	"go.uber.org/fx"
)

// Policy is one step of the shared request pipeline.
//
// Returning an error aborts the request before the handler runs; each adapter
// renders that error in its own wire format via RequestContext.Fail, so a
// policy returning apperror.ErrUnauthenticated becomes a 401 over HTTP and
// codes.Unauthenticated over gRPC without knowing either exists.
type Policy interface {
	// Name identifies the policy in logs and startup diagnostics.
	Name() string

	// Apply derives a new context for the rest of the request. Returning the
	// context it was given is a valid no-op — that is how a policy opts out on
	// transports where it does not apply.
	Apply(ctx context.Context, info appctx.RequestInfo) (context.Context, error)
}

// TagPolicy is the Fx value group every request policy is collected into.
const TagPolicy = `group:"request-policies"`

// ProvidePolicy registers a constructor's result as a shared request Policy.
//
//	middleware.ProvidePolicy(middleware.NewDatetimePolicy)
func ProvidePolicy(constructor any) fx.Option {
	return fx.Provide(
		fx.Annotate(constructor,
			fx.As(new(Policy)),
			fx.ResultTags(TagPolicy),
		),
	)
}

type ChainParams struct {
	fx.In
	Policies []Policy `group:"request-policies"`
}

// Chain runs the registered policies in registration order. Every transport
// adapter holds one and applies it immediately after appctx.Start.
type Chain struct {
	policies []Policy
}

func NewChain(p ChainParams) *Chain {
	return &Chain{policies: p.Policies}
}

// Names lists the policies in the order they run — handy for a startup log line
// confirming that every transport really is running the same pipeline.
func (c *Chain) Names() []string {
	names := make([]string, 0, len(c.policies))
	for _, p := range c.policies {
		names = append(names, p.Name())
	}
	return names
}

// Apply threads ctx through every policy, stopping at the first failure.
func (c *Chain) Apply(ctx context.Context, info appctx.RequestInfo) (context.Context, error) {
	for _, p := range c.policies {
		next, err := p.Apply(ctx, info)
		if err != nil {
			return ctx, fmt.Errorf("policy %s: %w", p.Name(), err)
		}
		if next != nil {
			ctx = next
		}
	}
	return ctx, nil
}

// DefaultRequestTimeout caps how long any single request may run.
//
// The value is shared; enforcement is not, and cannot be. Echo installs it as
// middleware that can also write a timeout response, gRPC applies it as a
// context deadline on the interceptor. Keeping the number in one place is what
// stops the two transports from quietly diverging.
const DefaultRequestTimeout = 60 * time.Second
