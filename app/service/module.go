package service

import "go.uber.org/fx"

// Module is where service-layer constructors are registered.
//
// A service holds business logic that spans repositories or outlives a single
// request, keeping handlers thin — handlers parse and render, services decide.
// Add constructors here and they become injectable anywhere in the container:
//
//	var Module = fx.Module("service-module",
//	    fx.Provide(NewBillingService),
//	    fx.Provide(NewNotifier),
//	)
//
// Services depend on *repository.Base directly. Because its methods are generic
// (Go 1.27) rather than the struct being generic, one injected repository
// covers every entity a service touches.
//
// Empty for now — the example resource talks to its repository straight from
// the handler, which is the right shape until there is logic worth extracting.
var Module = fx.Module("service-module")
