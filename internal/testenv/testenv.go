// Package testenv lets tests that need real infrastructure skip locally but
// fail in CI.
package testenv

import (
	"os"
	"testing"
)

// RequireInfraEnv, when set to any non-empty value, turns "infrastructure
// unavailable" from a skip into a failure. CI sets it, so a broken Postgres or
// Redis service container fails the build instead of quietly skipping the very
// tests it was started for.
const RequireInfraEnv = "GOTHEND_REQUIRE_INFRA"

// Unavailable reports that a dependency the test needs is missing.
func Unavailable(t testing.TB, format string, args ...any) {
	t.Helper()
	if Required() {
		t.Fatalf(format+" ("+RequireInfraEnv+" is set)", args...)
	}
	t.Skipf(format, args...)
}

// Required reports whether infrastructure is required — that is, the tests
// run in CI, where reaching the network (the Go module proxy, say) is expected.
func Required() bool { return os.Getenv(RequireInfraEnv) != "" }
