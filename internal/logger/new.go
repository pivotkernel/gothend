package logger

import (
	"github.com/pivotkernel/gothend/internal/config"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func New(cfg *config.Config) (*zap.Logger, error) {
	var c zap.Config
	if cfg.IsProd() {
		c = zap.NewProductionConfig()
	} else {
		c = zap.NewDevelopmentConfig()
	}
	c.Level = zap.NewAtomicLevelAt(zapcore.Level(cfg.Logger.Level))

	log, err := c.Build()
	if err != nil {
		return nil, err
	}
	log = zap.New(
		log.Core(),
		zap.AddStacktrace(zap.ErrorLevel),
		// use zapcore
		WithCore(),
	)

	zap.ReplaceGlobals(log)
	return log, nil
}
