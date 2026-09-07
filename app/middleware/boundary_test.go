package middleware_test

import (
	"os/exec"
	"strings"
	"testing"
)

// The tiering in this tree is a convention, and conventions erode. This test is
// what makes it enforceable: the shared pipeline must not be able to see a
// transport, because the moment it can, "shared" behaviour starts quietly
// growing HTTP-shaped assumptions and gRPC silently stops getting it.
//
// If this fails, the fix is almost never to widen the allowlist. It is to move
// the offending code into echomw / grpcmw / gqlmw and leave a Policy behind.
func TestSharedTierCannotImportTransports(t *testing.T) {
	shared := []string{
		"github.com/pivotkernel/gothend/app/context",
		"github.com/pivotkernel/gothend/app/errors",
		"github.com/pivotkernel/gothend/app/middleware",
	}

	transports := []string{
		"github.com/labstack/echo",
		"google.golang.org/grpc",
		"github.com/99designs/gqlgen",
	}

	for _, pkg := range shared {
		t.Run(pkg, func(t *testing.T) {
			out, err := exec.Command("go", "list", "-deps", pkg).Output()
			if err != nil {
				t.Skipf("go list unavailable: %v", err)
			}

			for dep := range strings.Lines(string(out)) {
				dep = strings.TrimSpace(dep)
				for _, transport := range transports {
					if strings.HasPrefix(dep, transport) {
						t.Errorf("%s imports transport package %s", pkg, dep)
					}
				}
			}
		})
	}
}
