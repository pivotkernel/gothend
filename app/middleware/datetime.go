package middleware

import (
	"time"

	"github.com/labstack/echo/v5"
	"github.com/pivotkernel/gothend/internal/config"
	"github.com/pivotkernel/gothend/pkg/datetime"
	"go.uber.org/zap"
)

type DatetimeMiddleware struct {
	log *zap.Logger
	cfg *config.Config
}

func NewDatetimeMiddleware(log *zap.Logger, cfg *config.Config) *DatetimeMiddleware {
	return &DatetimeMiddleware{
		log: log.Named("Datetime"),
		cfg: cfg,
	}
}

// dateFormat is RFC3339 without sub-seconds, matching moment "YYYY-MM-DDThh:mm:ssZZ".
const dateFormat = "2006-01-02T15:04:05-07:00"

func (m *DatetimeMiddleware) UseDatetime() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			opts := []datetime.Option{}

			if m.cfg.IsDev() {
				if dateStr := c.QueryParam("mock_date"); dateStr != "" {
					t, err := time.Parse(dateFormat, dateStr)
					if err != nil {
						m.log.Error("failed to parse mock_date", zap.String("value", dateStr), zap.Error(err))
						return err
					}
					opts = append(opts,
						datetime.WithLocation(datetime.GetLocalTimeLocation()),
						datetime.Time(t),
					)
				}
			}

			ctx := datetime.WrapContext(c.Request().Context(), opts...)
			c.SetRequest(c.Request().WithContext(ctx))
			return next(c)
		}
	}
}
