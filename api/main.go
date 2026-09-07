package api

import (
	"github.com/pivotkernel/gothend/api/admin"
	graphqlapi "github.com/pivotkernel/gothend/api/graphql"
	grpcapi "github.com/pivotkernel/gothend/api/grpc"
	v1 "github.com/pivotkernel/gothend/api/v1"
	"github.com/pivotkernel/gothend/app"
	"github.com/pivotkernel/gothend/internal/config"
	"go.uber.org/fx"
)

var cfg = config.New()

func Run() {
	app.PrintMemUsage()
	app.New(cfg, enabledModules(cfg)...).Run()
}

// enabledModules assembles only the API surfaces selected by configuration.
func enabledModules(cfg *config.Config) []fx.Option {
	var modules []fx.Option

	if cfg.API.Admin.Enable {
		modules = append(modules, admin.Module())
	}

	if cfg.API.V1.Enable {
		modules = append(modules, v1.Module())
	}

	if cfg.GRPC.Enable {
		modules = append(modules, grpcapi.Module())
	}

	if cfg.GraphQL.Enable {
		modules = append(modules, graphqlapi.Module())
	}

	return modules
}
