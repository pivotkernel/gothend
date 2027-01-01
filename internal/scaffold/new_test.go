package scaffold

import (
	"bytes"
	"github.com/pivotkernel/gothend/internal/testenv"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// frameworkRoot is this repository: the module generated services replace to.
func frameworkRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test file")
	}
	return filepath.Join(filepath.Dir(file), "..", "..")
}

func TestNewRendersOnlyRequestedCapabilities(t *testing.T) {
	for _, tt := range []struct {
		name    string
		args    []string
		present []string
		absent  []string
		content map[string]string
	}{
		{
			name:    "minimal",
			present: []string{"go.mod", "cmd/server/main.go", "api/api.go", "api/api_test.go", "api/v1/module.go", "app/module.go", ".env.example", ".gitignore", "build/Dockerfile", ".github/workflows/ci.yml", ".github/dependabot.yml"},
			absent:  []string{"api/grpc/module.go", "docker-compose.yml", "gqlgen.yml", "api/graphql/module.go", "api/ws/module.go"},
			content: map[string]string{
				"go.mod":       "module example.com/acme/billing",
				".env.example": "APP_NAME=billing",
				"api/api.go":   "gothend.HTTP(),",
			},
		},
		{
			name:    "graphql and websocket",
			args:    []string{"--graphql", "--websocket"},
			present: []string{"gqlgen.yml", "api/graphql/module.go", "api/graphql/graph/schema.graphqls", "api/graphql/graph/schema.resolvers.go", "api/ws/module.go", "api/ws/ping/handler.go"},
			absent:  []string{"api/grpc/module.go", "docker-compose.yml"},
			content: map[string]string{
				"go.mod":       "tool github.com/99designs/gqlgen",
				"api/api.go":   "gothend.WebSocket(),",
				".env.example": "WS_ALLOWED_ORIGINS=",
				"Justfile":     "go generate ./api/graphql",
			},
		},
		{
			name:    "grpc and stores",
			args:    []string{"--grpc", "--postgres", "--redis", "--name", "ledger"},
			present: []string{"api/grpc/module.go", "docker-compose.yml"},
			content: map[string]string{
				"api/api.go":               "gothend.Postgres(),",
				".env.example":             "POSTGRESQL_DB_NAME=ledger",
				"docker-compose.yml":       "redis:7-alpine",
				"build/Dockerfile":         "EXPOSE 3000 50051",
				".github/workflows/ci.yml": "POSTGRES_DB: ledger",
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "svc")
			args := append([]string{"new", dir, "--module", "example.com/acme/billing"}, tt.args...)
			if err := Run(args, &bytes.Buffer{}); err != nil {
				t.Fatal(err)
			}
			for _, path := range tt.present {
				if _, err := os.Stat(filepath.Join(dir, path)); err != nil {
					t.Errorf("missing %s", path)
				}
			}
			for _, path := range tt.absent {
				if _, err := os.Stat(filepath.Join(dir, path)); !os.IsNotExist(err) {
					t.Errorf("unexpected %s", path)
				}
			}
			for path, want := range tt.content {
				if got := read(t, dir, path); !strings.Contains(got, want) {
					t.Errorf("%s missing %q", path, want)
				}
			}
		})
	}
}

func TestNewRefusesUnsafeTargets(t *testing.T) {
	occupied := t.TempDir()
	write(t, occupied, "keep.txt", "mine")
	for _, args := range [][]string{
		{"new", occupied, "--module", "example.com/acme/x"},
		{"new", filepath.Join(t.TempDir(), "a"), "--module", "bad module"},
		{"new", filepath.Join(t.TempDir(), "b"), "--module", "example.com/acme/x", "--name", "Bad_Name"},
		{"new", filepath.Join(t.TempDir(), "c"), "--module", "example.com/acme/x", "--replace", t.TempDir()},
		{"new", filepath.Join(t.TempDir(), "d")},
	} {
		if err := Run(args, &bytes.Buffer{}); err == nil {
			t.Errorf("expected error for %v", args)
		}
	}
	if read(t, occupied, "keep.txt") != "mine" {
		t.Fatal("existing directory was modified")
	}
}

// The generated service must compile against this framework, and keep
// compiling after the add commands write into it. Locally, dependencies resolve
// from the module cache only, so the test never reaches the network and skips
// when the cache is cold; in CI (testenv.Required) it downloads them.
func TestNewServiceBuildsWithScaffolds(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a generated module")
	}
	dir := filepath.Join(t.TempDir(), "svc")
	if err := Run([]string{"new", dir, "--module", "example.com/acme/billing",
		"--grpc", "--graphql", "--websocket", "--postgres", "--replace", frameworkRoot(t)}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	gocmd := func(args ...string) {
		t.Helper()
		cmd := exec.Command("go", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off")
		if !testenv.Required() {
			cmd.Env = append(cmd.Env, "GOPROXY=off")
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			if strings.Contains(string(out), "GOPROXY=off") {
				testenv.Unavailable(t, "dependencies not in module cache: %s", out)
			}
			t.Fatalf("go %v: %v\n%s", args, err, out)
		}
	}
	// The documented first run: tidy, generate the GraphQL bindings, build.
	gocmd("mod", "tidy")
	gocmd("generate", "./api/graphql")
	gocmd("vet", "./...")

	for _, args := range [][]string{
		{"add", "module", "invoicing"},
		{"add", "api", "invoices", "--transport", "http", "--module", "v1"},
		{"add", "api", "invoices", "--transport", "ws"},
		{"add", "api", "invoices", "--transport", "graphql"},
	} {
		if err := Run(append(args, "--dir", dir), &bytes.Buffer{}); err != nil {
			t.Fatal(args, err)
		}
	}
	// The GraphQL scaffold extends the schema; regenerating must succeed and
	// keep the starter resolver's implementation.
	gocmd("generate", "./api/graphql")
	gocmd("build", "./...")
	// The generated starter test proves the whole graph resolves.
	gocmd("test", "./...")
	if !strings.Contains(read(t, dir, "api/graphql/graph/schema.resolvers.go"), `fmt.Sprintf("Hello, %s!", name)`) {
		t.Fatal("regeneration discarded the starter resolver")
	}
}

// Generated services pin gqlgen; graphqlserver is compiled against the
// framework's own version, so the two must not drift.
func TestGQLGenVersionMatchesFramework(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(frameworkRoot(t), "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "github.com/99designs/gqlgen "+GQLGenVersion) {
		t.Fatalf("framework go.mod does not require gqlgen %s; update GQLGenVersion", GQLGenVersion)
	}
}
