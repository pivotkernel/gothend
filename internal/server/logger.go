package server

import (
	"github.com/pivotkernel/gothend/internal/config"
	"github.com/pivotkernel/gothend/internal/logger"
	prettyconsole "github.com/thessem/zap-prettyconsole"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func NewLogger(cfg *config.Config) (*zap.Logger, error) {
	var zapCfg zap.Config

	if cfg.IsProd() {
		zapCfg = zap.NewProductionConfig()
	} else {
		if cfg.Logger.Prettier {
			zapCfg = prettyconsole.NewConfig()
		} else {
			zapCfg = zap.NewDevelopmentConfig()
		}
	}

	zapCfg.Level = zap.NewAtomicLevelAt(zapcore.Level(cfg.Logger.Level))

	base, err := zapCfg.Build()
	if err != nil {
		return nil, err
	}

	// Collect cores: always include the base core; add Mattermost for prod/testing.
	cores := []zapcore.Core{base.Core()}

	if (cfg.IsProd() || cfg.IsTesting()) &&
		cfg.Mattermost != nil &&
		cfg.Mattermost.WebhookURL != "" {

		mmCore := logger.NewMattermostCore(
			cfg.Mattermost.WebhookURL,
			cfg.Mattermost.Channel,
			cfg.App.Name,
			cfg.App.Environment,
		)
		cores = append(cores, mmCore)
	}

	log := zap.New(
		zapcore.NewTee(cores...),
		zap.AddCaller(),
		zap.AddStacktrace(zap.ErrorLevel),
		logger.WithCore(),
	)
	zap.ReplaceGlobals(log)

	return log, nil
}
