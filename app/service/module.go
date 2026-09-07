package service

import "go.uber.org/fx"

// NewModule returns a new fx.Option for the service module.
// This module is a placeholder for service-level dependencies and can be used to
// register service constructors.
func NewModule() fx.Option {
	return fx.Module("service-module")
}
