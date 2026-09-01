package datetime

import (
	"context"
	"time"
)

type contextKey struct{}

type options struct {
	t   *time.Time
	loc *time.Location
}

type Option func(*options)

func WithLocation(loc *time.Location) Option {
	return func(o *options) {
		o.loc = loc
	}
}

func GetLocalTimeLocation() *time.Location {
	return time.Local
}

func Time(t time.Time) Option {
	return func(o *options) {
		o.t = &t
	}
}

// WrapContext stores a time.Time into the context. If no Time option is given,
// it stores time.Now().
func WrapContext(ctx context.Context, opts ...Option) context.Context {
	o := &options{}
	for _, opt := range opts {
		opt(o)
	}

	t := time.Now()
	if o.t != nil {
		t = *o.t
	}
	if o.loc != nil {
		t = t.In(o.loc)
	}

	return context.WithValue(ctx, contextKey{}, t)
}

// FromContext retrieves the time stored by WrapContext, or time.Now() if absent.
func FromContext(ctx context.Context) time.Time {
	if t, ok := ctx.Value(contextKey{}).(time.Time); ok {
		return t
	}
	return time.Now()
}
