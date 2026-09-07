package app

import (
	"fmt"
	"runtime"
	"time"

	"github.com/pivotkernel/gothend/internal/config"
	"github.com/pivotkernel/gothend/internal/logger"
	"github.com/pivotkernel/gothend/internal/server"

	"go.uber.org/fx"
	"go.uber.org/zap"
)

func New(cfg *config.Config, opts ...fx.Option) *fx.App {
	return fx.New(
		// Provide config
		fx.Supply(cfg),

		/* add admin or other modules */
		fx.Module("api", opts...),

		server.Module,

		NewModule(),
	)
}

func PrintMemUsage() {
	go func() {
		time.Sleep(time.Second)
		var m runtime.MemStats
		runtime.ReadMemStats(&m)

		logger.G().Info("Memory",
			zap.String("alloc", fmt.Sprintf("%v MiB", bToMb(m.Alloc))),
			zap.String("totalAlloc", fmt.Sprintf("%v MiB", bToMb(m.TotalAlloc))),
			zap.String("sys", fmt.Sprintf("%v MiB", bToMb(m.Sys))),
			zap.Uint32("NumGC", m.NumGC),
		)
	}()
}

func bToMb(b uint64) uint64 {
	return b / 1024 / 1024
}
