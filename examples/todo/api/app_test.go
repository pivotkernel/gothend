package api

import (
	"testing"

	"github.com/pivotkernel/gothend"
	"github.com/pivotkernel/gothend/config"
)

// The full production graph must resolve with every surface enabled. No store
// is included, so this needs no running infrastructure.
func TestApplicationGraph(t *testing.T) {
	cfg := config.New()
	cfg.API.Admin.Enable = true
	cfg.GRPC.Enable = true
	cfg.GraphQL.Enable = true
	cfg.WebSocket.Enable = true
	if err := gothend.New(cfg, Modules(cfg)...).Err(); err != nil {
		t.Fatal(err)
	}
}
