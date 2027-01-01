package scaffold

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/team/seed\n\ngo 1.27.0\n",
		"api/v1/module.go": `package v1
import (
 "example.com/team/seed/api/v1/todo"
 "github.com/pivotkernel/gothend/httpserver/router"
 "go.uber.org/fx"
 // #inject:moduleImport
)
func Module() fx.Option { return router.APIModule("v1", "/v1", router.ProvideFor("v1", todo.NewHandler),
 // #inject:module
) }
`,
		"imports.go":         "package seed\nimport _ \"example.com/team/seed/app\"\nimport _ \"example.com/team/seed-extra/app\"\n",
		"gqlgen.yml":         "models:\n  Todo:\n    model: example.com/team/seed/app/dto.Todo\n",
		"proto/todo.proto":   "option go_package = \"example.com/team/seed/proto/todo;todo\";\n",
		".env.example":       "APP_NAME=seed\nPOSTGRESQL_DB_USER=seed\nIMG=ghcr.io/team/seed\n",
		"include.mk":         "CI_REGISTRY ?= ghcr.io\nCI_PROJECT_NAMESPACE ?= team\nCI_PROJECT_NAME ?= seed\n",
		"docker-compose.yml": "name: ${APP_NAME:-seed}\n",
		"README.md":          "# seed\n\n| `APP_NAME` | `seed` | Name |\n",
	}
	files["api/ws/module.go"] = `package ws
import (
 "github.com/pivotkernel/gothend/wsserver"
 "go.uber.org/fx"
 // #inject:moduleImport
)
func Module() fx.Option { return fx.Module("ws-api",
 // #inject:module
) }
`
	files["app/module.go"] = `package app
import (
 "go.uber.org/fx"
 // #inject:moduleImport
)
func NewModule() fx.Option { return fx.Module("app",
 // #inject:module
) }
`
	for path, data := range files {
		write(t, root, path, data)
	}
	return root
}

func write(t *testing.T, root, path, data string) {
	t.Helper()
	full := filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, root, path string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestRename(t *testing.T) {
	root := fixture(t)
	write(t, root, ".env", "APP_NAME=custom\n")
	write(t, root, "nested/go.mod", "module example.com/other\n")
	write(t, root, "nested/file.go", "package nested // example.com/team/seed/app\n")
	var out bytes.Buffer
	args := []string{"rename", "github.com/acme/billing", "billing", "--dir", filepath.Join(root, "api/v1")}
	if err := Run(append(args, "--dry-run"), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(t, root, "go.mod"), "example.com/team/seed") {
		t.Fatal("dry run mutated module")
	}
	if err := Run(args, &out); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"go.mod":             "module github.com/acme/billing",
		"imports.go":         "github.com/acme/billing/app",
		"gqlgen.yml":         "github.com/acme/billing/app/dto.Todo",
		"proto/todo.proto":   "github.com/acme/billing/proto/todo;todo",
		".env.example":       "IMG=ghcr.io/acme/billing",
		"include.mk":         "CI_PROJECT_NAME ?= billing",
		"README.md":          "| `APP_NAME` | `billing`",
		"docker-compose.yml": ":-billing}",
		".env":               "APP_NAME=custom",
		"nested/file.go":     "example.com/team/seed/app",
	} {
		if !strings.Contains(read(t, root, path), want) {
			t.Errorf("%s missing %q", path, want)
		}
	}
	if !strings.Contains(read(t, root, "imports.go"), "example.com/team/seed-extra/app") {
		t.Fatal("rewrote unrelated module")
	}
	if err := Run(args, &out); err != nil {
		t.Fatal("repeat rename:", err)
	}
	if err := Run([]string{"rename", "git.example.org/team/ledger", "--dir", root}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(t, root, ".env.example"), "IMG=git.example.org/team/ledger") {
		t.Fatal("second rename failed")
	}
}

func TestScaffoldsAndCollisions(t *testing.T) {
	root := fixture(t)
	var out bytes.Buffer
	for _, args := range [][]string{
		{"add", "module", "billing"},
		{"add", "api", "invoices", "--transport", "http", "--module", "v1"},
		{"add", "api", "invoices", "--transport", "grpc"},
		{"add", "api", "invoices", "--transport", "graphql"},
		{"add", "api", "invoices", "--transport", "ws"},
	} {
		args = append(args, "--dir", root)
		if err := Run(args, &out); err != nil {
			t.Fatal(err)
		}
		if err := Run(args, &out); err == nil {
			t.Fatal("duplicate scaffold accepted", args)
		}
	}
	if !strings.Contains(read(t, root, "api/v1/module.go"), `router.ProvideFor("v1", invoicesapi.NewHandler)`) {
		t.Fatal("handler not wired")
	}
	if !strings.Contains(read(t, root, "api/v1/invoices/handler.go"), FrameworkModule+"/httpserver/router") {
		t.Fatal("handler does not import the framework router")
	}
	if !strings.Contains(read(t, root, "api/ws/module.go"), "wsserver.ProvideHandler(invoicesws.NewHandler)") {
		t.Fatal("ws handler not wired")
	}
	if !strings.Contains(read(t, root, "proto/invoices/v1/invoices.proto"), "service InvoicesService") {
		t.Fatal("missing service")
	}
}

func TestErrorsDoNotWrite(t *testing.T) {
	for _, args := range [][]string{
		{"add", "api", "invoice"},
		{"add", "api", "invoice", "--transport", "invalid"},
		{"add", "api", "invoice", "--transport", "http", "--module", "missing"},
		{"add", "module", "../escape"},
		{"add", "module", "type"},
		{"rename", "bad module"},
		{"rename", "example.com/team/new", "bad;name"},
	} {
		root := fixture(t)
		var out bytes.Buffer
		if err := Run(append(args, "--dir", root), &out); err == nil {
			t.Fatal("expected error", args)
		}
		if _, err := os.Stat(filepath.Join(root, "api/missing/invoice")); !os.IsNotExist(err) {
			t.Fatal("partial scaffold")
		}
	}
}

func TestDryRunAndSymlinks(t *testing.T) {
	root := fixture(t)
	var out bytes.Buffer
	if err := Run([]string{"add", "module", "billing", "--dry-run", "--dir", root}, &out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "app/modules")); !os.IsNotExist(err) {
		t.Fatal("dry-run created directory")
	}
	if err := os.MkdirAll(filepath.Join(root, "app"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "app/modules")); err != nil {
		t.Fatal(err)
	}
	if err := Run([]string{"add", "module", "billing", "--dir", root}, &out); err == nil {
		t.Fatal("followed symlink")
	}
}

func TestRenameCreatesEnv(t *testing.T) {
	root := fixture(t)
	if err := Run([]string{"rename", "example.com/team/billing", "--dir", root}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if read(t, root, ".env") != read(t, root, ".env.example") {
		t.Fatal("env did not match renamed template")
	}
}
