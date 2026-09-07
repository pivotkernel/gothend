package datetime

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nleeper/goment"
)

const (
	DateTimeFormat  = "2006-01-02 15:04:05"
	DateFormat      = "2006-01-02"
	RFC3339NoSubSec = "2006-01-02T15:04:05-07:00"
)

type (
	DateConfig struct {
		ctx         *context.Context
		location    *time.Location
		currentTime *goment.Goment
	}

	Option func(config *DateConfig)
)

type dateConfigKey struct{}

func (dc *DateConfig) Option(opts ...Option) {
	for _, opt := range opts {
		opt(dc)
	}
}

func WrapContext(ctx context.Context, opts ...Option) context.Context {
	dateConfig := &DateConfig{}
	dateConfig.Option(opts...)
	return context.WithValue(ctx, dateConfigKey{}, dateConfig)
}

// GetConfigFromContext returns the DateConfig from the given context.
func GetConfigFromContext(ctx context.Context) (*DateConfig, error) {
	if now, ok := ctx.Value(dateConfigKey{}).(*DateConfig); ok {
		return now, nil
	}

	return nil, errors.New("DateConfig is not exist in context")
}

// Time creates a new option that sets the current time based on the given time value.
func Time(value time.Time) Option {
	return func(config *DateConfig) {
		t, err := goment.New(value.In(config.location))
		if err != nil {
			panic(fmt.Errorf("failed to create Goment from time: %w", err))
		}

		config.currentTime = t
	}
}

func GetNow(opts ...Option) (*goment.Goment, error) {
	config := &DateConfig{
		// default Phnom Penh timezone
		location: GetLocalTimeLocation(),
	}

	config.Option(opts...)

	if config.ctx != nil {
		ctxConfig, err := GetConfigFromContext(*config.ctx)
		if err != nil {
			return nil, err
		}

		if ctxConfig.currentTime != nil {
			config.currentTime = ctxConfig.currentTime.Clone()
		}
	}

	if config.currentTime != nil {
		return config.currentTime, nil
	}

	now, err := goment.New(time.Now().In(config.location))
	if err != nil {
		return nil, fmt.Errorf("failed to get current time: %w", err)
	}

	return now, nil
}

func GetLocalTimeLocation() *time.Location {
	return time.FixedZone("UTC+7", 7*3600)
}

func FormatRFC3339Local(t time.Time) string {
	return t.In(GetLocalTimeLocation()).Format(RFC3339NoSubSec)
}

func GetDateStr(date string) (string, error) {
	config := &DateConfig{
		location: GetLocalTimeLocation(),
	}

	parsedDate, err := time.Parse(DateFormat, date)
	if err != nil {
		return "", err
	}

	parsedDate = time.Date(parsedDate.Year(), parsedDate.Month(), parsedDate.Day(), 0, 0, 0, 0, config.location)

	formattedDate := parsedDate.Format(DateFormat)

	return formattedDate, nil
}

// get now from context if not now = now
func FromContext(ctx context.Context, opts ...Option) *goment.Goment {
	opts = append([]Option{WithContext(ctx)}, opts...)
	now, err := GetNow(opts...)
	if err != nil {
		panic(fmt.Errorf("MustNow failed: %w", err))
	}

	return now
}

func Must(opts ...Option) *goment.Goment {
	now, err := GetNow(opts...)
	if err != nil {
		panic(fmt.Errorf("MustNow failed: %w", err))
	}

	return now
}

func MustDateStr(date string) string {
	new, err := GetDateStr(date)
	if err != nil {
		panic(fmt.Sprintf("MustNew %v", err))
	}

	return new
}

/*
date: foramt "YYYY-MM-DD HH:mm:ss"
*/
func FromDateStr(date string) (*goment.Goment, error) {
	dt, err := goment.New(date+" +0800", DateTimeFormat)
	if err != nil {
		return nil, err
	}

	return dt, nil
}

/*
date: foramt "YYYY-MM-DD HH:mm:ss"

"2024-07-05 00:00:00" -> "2024-07-05T07:00:00+08:00"
"2024-07-05 23:59:59" -> "2024-07-06T07:59:59+08:00"
*/
func MustFromDateStr(date string) *goment.Goment {
	dt, err := goment.New(date)
	dt.SetUTCOffset(7)

	if err != nil {
		panic(fmt.Sprintf("MustFromDateString %v", err))
	}

	return dt
}
