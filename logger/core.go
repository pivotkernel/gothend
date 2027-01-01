package logger

import (
	"github.com/tidwall/pretty"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

type Core struct {
	zapcore.Core
}

func NewCore(zapCore zapcore.Core) *Core {
	return &Core{
		Core: zapCore,
	}
}

func (c *Core) Check(entry zapcore.Entry, checked *zapcore.CheckedEntry) *zapcore.CheckedEntry {
	if c.Enabled(entry.Level) {
		return checked.AddCore(entry, c)
	}
	return checked
}

var encoder = zapcore.NewJSONEncoder(zapcore.EncoderConfig{
	// Keys can be anything except the empty string.
	NameKey:        "logName",
	CallerKey:      "logCaller",
	FunctionKey:    zapcore.OmitKey,
	LineEnding:     zapcore.DefaultLineEnding,
	EncodeLevel:    zapcore.CapitalLevelEncoder,
	EncodeTime:     zapcore.ISO8601TimeEncoder,
	EncodeDuration: zapcore.StringDurationEncoder,
	EncodeCaller:   zapcore.ShortCallerEncoder,
})

func PretifyZapFields(entry zapcore.Entry, fields []zapcore.Field) []byte {
	buf, _ := encoder.EncodeEntry(entry, fields)
	return pretty.Pretty(buf.Bytes())
}

func WithLazy(log *zap.Logger, fields ...zap.Field) *zap.Logger {
	if len(fields) == 0 {
		return log
	}
	return log.WithOptions(zap.WrapCore(func(core zapcore.Core) zapcore.Core {
		return zapcore.NewLazyWith(NewCore(core), fields)
	}))
}
