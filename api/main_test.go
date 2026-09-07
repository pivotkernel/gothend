package api

import (
	"testing"

	"github.com/pivotkernel/gothend/api/admin"
	graphqlapi "github.com/pivotkernel/gothend/api/graphql"
	grpcapi "github.com/pivotkernel/gothend/api/grpc"
	v1 "github.com/pivotkernel/gothend/api/v1"
	"github.com/pivotkernel/gothend/app"
)

func TestApplicationGraph(t *testing.T) {
	if err := app.New(cfg, admin.Module(), v1.Module(), grpcapi.Module(), graphqlapi.Module()).Err(); err != nil {
		t.Fatal(err)
	}
}
