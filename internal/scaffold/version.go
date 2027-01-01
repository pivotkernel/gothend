package scaffold

import "runtime/debug"

// Version is stamped by release builds with
// -ldflags "-X github.com/pivotkernel/gothend/internal/scaffold.Version=v1.2.3".
var Version = ""

// version falls back to the module version Go records for `go install
// github.com/pivotkernel/gothend/cmd/gothend@v1.2.3`, then to "devel".
func version() string {
	if Version != "" {
		return Version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "devel"
}
