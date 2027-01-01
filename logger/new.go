package logger

import (
	"github.com/pivotkernel/gothend/config"
	prettyconsole "github.com/thessem/zap-prettyconsole"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// New builds the process logger from configuration and installs it as zap's
// global. Production uses JSON; other environments use a console encoder, and
// production/testing additionally fan errors out to Mattermost when configured.
func New(cfg *config.Config) (*zap.Logger, error) {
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

		mmCore := NewMattermostCore(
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
		WithCore(),
	)
	zap.ReplaceGlobals(log)

	return log, nil
}
