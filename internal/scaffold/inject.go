package scaffold

import (
	"fmt"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// InjectCodeToPos inserts snippets before unique, standalone Go comment markers.
// It operates in memory so callers can validate the whole change before writing.
// Marker suffixes may contain documentation, for example:
// // #inject:moduleImport (do not remove this comment)
func InjectCodeToPos(content []byte, positions map[string]string) ([]byte, error) {
	keys := make([]string, 0, len(positions))
	for key := range positions {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := string(content)
	for _, key := range keys {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "inject.go", result, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		offset := -1
		for _, group := range file.Comments {
			for _, comment := range group.List {
				if comment.Text != key && !strings.HasPrefix(comment.Text, key+" ") {
					continue
				}
				if offset >= 0 {
					return nil, fmt.Errorf("duplicate injection marker %s", key)
				}
				offset = fset.Position(comment.Pos()).Offset
			}
		}
		if offset < 0 {
			return nil, fmt.Errorf("missing injection marker %s", key)
		}
		lineStart := strings.LastIndex(result[:offset], "\n") + 1
		if strings.TrimSpace(result[lineStart:offset]) != "" {
			return nil, fmt.Errorf("injection marker %s must be on its own line", key)
		}
		snippet := strings.TrimSpace(positions[key])
		if snippet == "" {
			continue
		}
		// Compare whole trimmed lines, never substrings (foo is not foobar).
		lines := strings.Split(result, "\n")
		wanted := strings.Split(snippet, "\n")
		found := false
		for i := 0; i+len(wanted) <= len(lines); i++ {
			match := true
			for j := range wanted {
				if strings.TrimSpace(lines[i+j]) != strings.TrimSpace(wanted[j]) {
					match = false
					break
				}
			}
			if match {
				found = true
				break
			}
		}
		if found {
			continue
		}
		result = result[:lineStart] + snippet + "\n" + result[lineStart:]
	}
	formatted, err := format.Source([]byte(result))
	if err != nil {
		return nil, fmt.Errorf("format injected code: %w", err)
	}
	return formatted, nil
}

func inject(root string, p plan, path string, positions map[string]string) error {
	source, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		return err
	}
	if pending, ok := p[path]; ok {
		source = pending.after
	}
	result, err := InjectCodeToPos(source, positions)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return p.put(root, path, result, false)
}
