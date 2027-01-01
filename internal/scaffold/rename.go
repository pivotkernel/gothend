package scaffold

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

func modulePath(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", err
	}
	path := modfile.ModulePath(data)
	if path == "" {
		return "", fmt.Errorf("go.mod has no module directive")
	}
	return path, nil
}

func rename(root, newModule, name string) (plan, error) {
	if err := module.CheckPath(newModule); err != nil {
		return nil, err
	}
	parts := strings.Split(newModule, "/")
	if len(parts) < 2 {
		return nil, fmt.Errorf("module path must include a host and project")
	}
	if name == "" {
		name = parts[len(parts)-1]
	}
	if !regexp.MustCompile(`^[a-z][a-z0-9_-]*$`).MatchString(name) {
		return nil, fmt.Errorf("invalid service name %q: use lowercase letters, digits, underscores, or hyphens", name)
	}
	oldModule, err := modulePath(root)
	if err != nil {
		return nil, err
	}
	// The service name lives in .env.example: configuration defaults are
	// framework code now, and carry no per-service values.
	envExample, err := os.ReadFile(filepath.Join(root, ".env.example"))
	if err != nil {
		return nil, err
	}
	match := regexp.MustCompile(`(?m)^APP_NAME=(\S+)`).FindSubmatch(envExample)
	if match == nil {
		return nil, fmt.Errorf("cannot find APP_NAME in .env.example")
	}
	oldName := string(match[1])
	registry := parts[0]
	if registry == "github.com" {
		registry = "ghcr.io"
	}
	namespace := parts[1]
	if len(parts) == 2 {
		namespace = name
	}
	image := registry + "/" + namespace + "/" + name
	p := plan{}
	err = filepath.WalkDir(root, func(full string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, full)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if full != root && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "vendor" || entry.Name() == "node_modules") {
				return filepath.SkipDir
			}
			if full != root {
				if _, err := os.Stat(filepath.Join(full, "go.mod")); err == nil {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		ext := filepath.Ext(full)
		selected := ext == ".go" || ext == ".proto" || rel == "gqlgen.yml" || rel == "go.mod" || rel == "include.mk" || rel == ".env.example" || rel == "docker-compose.yml" || rel == "README.md"
		if !selected {
			return nil
		}
		data, err := os.ReadFile(full)
		if err != nil {
			return err
		}
		next := string(data)
		if ext == ".go" || ext == ".proto" || rel == "gqlgen.yml" {
			// Require an import-path boundary so similarly named external modules survive.
			re := regexp.MustCompile(regexp.QuoteMeta(oldModule) + `([/;"\s]|\.[A-Z]|$)`)
			next = re.ReplaceAllStringFunc(next, func(s string) string { return newModule + strings.TrimPrefix(s, oldModule) })
		}
		if rel == "go.mod" {
			file, err := modfile.Parse("go.mod", data, nil)
			if err != nil {
				return err
			}
			if err := file.AddModuleStmt(newModule); err != nil {
				return err
			}
			formatted, err := file.Format()
			if err != nil {
				return err
			}
			next = string(formatted)
		}
		if rel == "include.mk" {
			for key, value := range map[string]string{"CI_REGISTRY": registry, "CI_PROJECT_NAMESPACE": namespace, "CI_PROJECT_NAME": name} {
				next = regexp.MustCompile(`(?m)^(\s*`+key+`\s*\?=\s*).*$`).ReplaceAllString(next, "${1}"+value)
			}
		}
		if rel == ".env.example" {
			for key, value := range map[string]string{"COMPOSE_PROJECT_NAME": name, "IMG": image, "APP_NAME": name, "POSTGRESQL_DB_USER": name, "POSTGRESQL_DB_PASSWORD": name, "POSTGRESQL_DB_NAME": name} {
				next = regexp.MustCompile(`(?m)^`+key+`=.*$`).ReplaceAllString(next, key+"="+value)
			}
		}
		if rel == "docker-compose.yml" {
			next = strings.ReplaceAll(next, ":-"+oldName+"}", ":-"+name+"}")
		}
		if rel == "README.md" {
			next = regexp.MustCompile(`\A# [^\n]*`).ReplaceAllString(next, "# "+name)
			for _, key := range []string{"APP_NAME", "POSTGRESQL_DB_USER", "POSTGRESQL_DB_PASSWORD", "POSTGRESQL_DB_NAME"} {
				next = regexp.MustCompile("(?m)^(\\| `"+key+"`\\s*\\| `)[^`]+").ReplaceAllString(next, "${1}"+name)
			}
		}
		if bytes.Equal(data, []byte(next)) {
			return nil
		}
		return p.put(root, rel, []byte(next), false)
	})
	if err != nil {
		return nil, err
	}
	if _, err := os.Lstat(filepath.Join(root, ".env")); os.IsNotExist(err) {
		data, err := os.ReadFile(filepath.Join(root, ".env.example"))
		if err != nil {
			return nil, err
		}
		if c, ok := p[".env.example"]; ok {
			data = c.after
		}
		if err := p.put(root, ".env", data, true); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	return p, nil
}
