package middleware

import (
	"context"
	"time"

	appctx "github.com/pivotkernel/gothend/app/context"
	apperror "github.com/pivotkernel/gothend/app/errors"
	"github.com/pivotkernel/gothend/internal/config"
	"github.com/pivotkernel/gothend/pkg/datetime"
	"go.uber.org/zap"
)

// ParamMockDate overrides the request's clock in development. Supplied as
// `?mock_date=` over HTTP or as a `mock_date` metadata entry over gRPC —
// RequestInfo.Param resolves either.
const ParamMockDate = "mock_date"

// dateFormat is RFC3339 without sub-seconds, matching moment "YYYY-MM-DDThh:mm:ssZZ".
const dateFormat = "2006-01-02T15:04:05-07:00"

// DatetimePolicy seeds every request with its clock.
//
// It is the smallest example of why policies are worth separating from
// transports: the work is entirely a context transformation, so the identical
// instance runs behind REST, GraphQL and gRPC with no per-transport code.
type DatetimePolicy struct {
	log *zap.Logger
	cfg *config.Config
}

var _ Policy = (*DatetimePolicy)(nil)

func NewDatetimePolicy(log *zap.Logger, cfg *config.Config) *DatetimePolicy {
	return &DatetimePolicy{
		log: log.Named("Datetime"),
		cfg: cfg,
	}
}

func (p *DatetimePolicy) Name() string { return "datetime" }

func (p *DatetimePolicy) Apply(ctx context.Context, info appctx.RequestInfo) (context.Context, error) {
	opts := []datetime.Option{}

	if p.cfg != nil && p.cfg.App != nil && p.cfg.IsDev() {
		if dateStr := info.Param(ParamMockDate); dateStr != "" {
			t, err := time.Parse(dateFormat, dateStr)
			if err != nil {
				p.log.Error("failed to parse mock_date", zap.String("value", dateStr), zap.Error(err))
				return ctx, apperror.NewError(
					apperror.ErrValidationError,
					apperror.Message(ParamMockDate+" must be RFC3339, e.g. 2026-09-07T10:00:00+07:00"),
				)
			}
			opts = append(opts,
				datetime.WithLocation(datetime.GetLocalTimeLocation()),
				datetime.Time(t),
			)
		}
	}

	return datetime.WrapContext(ctx, opts...), nil
}
