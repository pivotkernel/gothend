// Command todo runs the example service: one in-memory Todo application served
// over REST, gRPC and GraphQL through the shared gothend pipeline.
package main

import (
	"github.com/pivotkernel/gothend"
	"github.com/pivotkernel/gothend/config"
	"github.com/pivotkernel/gothend/examples/todo/api"
)

func main() {
	cfg := config.New()
	gothend.New(cfg, api.Modules(cfg)...).Run()
}
