package scaffold

import (
	"bytes"
	"fmt"
	"go/format"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"

	"golang.org/x/mod/module"
)

// NewOptions selects what `gothend new` generates.
type NewOptions struct {
	Module    string // Go module path of the new service
	Name      string // service name; defaults to the module path's last segment
	GRPC      bool
	GraphQL   bool
	WebSocket bool
	Postgres  bool
	Redis     bool

	// Replace points the service at a local framework checkout through a go.mod
	// replace directive. Empty means depend on a published release.
	Replace string
}

// newData is what the templates under templates/new see.
type newData struct {
	NewOptions
	Framework     string
	FrameworkURL  string
	Image         string
	GQLGenVersion string
}

// GQLGenVersion is the gqlgen release generated services pin. It must match
// the framework's own go.mod, because graphqlserver is compiled against it —
// TestGQLGenVersionMatchesFramework keeps the two in step.
const GQLGenVersion = "v0.17.95"

var serviceName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// renames maps template paths whose output name differs from the template's.
var renames = map[string]string{
	"env.example": ".env.example",
	"gitignore":   ".gitignore",
	"air.toml":    ".air.toml",

	"github/workflows/ci.yml": ".github/workflows/ci.yml",
	"github/dependabot.yml":   ".github/dependabot.yml",
}

// newService renders a standalone service into dir, which must not exist or
// must be empty.
func newService(dir string, opts NewOptions) (plan, string, error) {
	if err := module.CheckPath(opts.Module); err != nil {
		return nil, "", err
	}
	parts := strings.Split(opts.Module, "/")
	if opts.Name == "" {
		opts.Name = parts[len(parts)-1]
	}
	if !serviceName.MatchString(opts.Name) {
		return nil, "", fmt.Errorf("invalid service name %q: use lowercase letters, digits, or hyphens, starting with a letter", opts.Name)
	}
	if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
		return nil, "", fmt.Errorf("%s is not empty", dir)
	} else if err != nil && !os.IsNotExist(err) {
		return nil, "", err
	}

	if opts.Replace != "" {
		rel, err := frameworkReplace(dir, opts.Replace)
		if err != nil {
			return nil, "", err
		}
		opts.Replace = rel
	}

	data := newData{
		NewOptions:   opts,
		Framework:    FrameworkModule,
		FrameworkURL: "https://" + FrameworkModule,
		Image:        image(parts, opts.Name),

		GQLGenVersion: GQLGenVersion,
	}

	p := plan{}
	err := fs.WalkDir(templates, "templates/new", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel := strings.TrimSuffix(strings.TrimPrefix(path, "templates/new/"), ".tmpl")
		if renamed, ok := renames[rel]; ok {
			rel = renamed
		}
		if skip(rel, opts) {
			return nil
		}
		source, err := fs.ReadFile(templates, path)
		if err != nil {
			return err
		}
		// [[ ]] delimiters: the Justfile and compose templates contain {{ }}.
		tmpl, err := template.New(rel).Delims("[[", "]]").Option("missingkey=error").Parse(string(source))
		if err != nil {
			return err
		}
		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, data); err != nil {
			return err
		}
		out := buf.Bytes()
		if strings.HasSuffix(rel, ".go") {
			if out, err = format.Source(out); err != nil {
				return fmt.Errorf("%s: %w", rel, err)
			}
		}
		return p.put(dir, rel, out, true)
	})
	if err != nil {
		return nil, "", err
	}

	next := fmt.Sprintf("Created %s. Next:\n  cd %s\n  cp .env.example .env\n  go mod tidy\n", opts.Name, dir)
	if opts.GraphQL {
		next += "  just graphql   # generates api/graphql/graph/generated.go; commit it\n"
	}
	if opts.Postgres || opts.Redis {
		next += "  just up\n"
	}
	next += "  just dev"
	return p, next, nil
}

// skip drops templates for capabilities the service did not ask for.
func skip(rel string, opts NewOptions) bool {
	switch {
	case strings.HasPrefix(rel, "api/grpc/"):
		return !opts.GRPC
	case strings.HasPrefix(rel, "api/graphql/"), rel == "gqlgen.yml":
		return !opts.GraphQL
	case strings.HasPrefix(rel, "api/ws/"):
		return !opts.WebSocket
	case rel == "docker-compose.yml":
		return !opts.Postgres && !opts.Redis
	}
	return false
}

func image(parts []string, name string) string {
	registry, namespace := parts[0], name
	if registry == "github.com" {
		registry = "ghcr.io"
	}
	if len(parts) > 2 {
		namespace = parts[1]
	}
	return registry + "/" + namespace + "/" + name
}

// frameworkReplace validates a local framework checkout and returns the path
// to write in the replace directive: relative to the service when the two
// share a parent, so the pair can be moved together, otherwise absolute.
//
// Symlinks are resolved on both sides first. A lexical relative path between
// /var/... and /Users/... is wrong on macOS, where /var is /private/var.
func frameworkReplace(dir, framework string) (string, error) {
	abs, err := filepath.Abs(framework)
	if err != nil {
		return "", err
	}
	if abs, err = filepath.EvalSymlinks(abs); err != nil {
		return "", fmt.Errorf("--replace %s: %w", framework, err)
	}
	path, err := modulePath(abs)
	if err != nil {
		return "", fmt.Errorf("--replace %s: %w", framework, err)
	}
	if path != FrameworkModule {
		return "", fmt.Errorf("--replace %s: module is %s, want %s", framework, path, FrameworkModule)
	}
	target, err := resolveMissing(dir)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(target, abs)
	if err != nil {
		return filepath.ToSlash(abs), nil
	}
	// Climbing all the way to the root means there is no shared parent; an
	// absolute path is clearer and no less portable.
	ups := 0
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if part == ".." {
			ups++
		}
	}
	if ups >= len(strings.Split(strings.Trim(filepath.ToSlash(target), "/"), "/")) {
		return filepath.ToSlash(abs), nil
	}
	return filepath.ToSlash(rel), nil
}

// resolveMissing resolves symlinks in the deepest existing ancestor of path
// and re-appends the parts that do not exist yet.
func resolveMissing(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	var rest []string
	for at := abs; ; at = filepath.Dir(at) {
		if resolved, err := filepath.EvalSymlinks(at); err == nil {
			return filepath.Join(append([]string{resolved}, rest...)...), nil
		}
		if filepath.Dir(at) == at {
			return abs, nil
		}
		rest = append([]string{filepath.Base(at)}, rest...)
	}
}
