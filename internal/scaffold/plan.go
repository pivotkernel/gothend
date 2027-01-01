package scaffold

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
)

type change struct {
	before, after []byte
	exists        bool
	mode          os.FileMode
}
type plan map[string]change

func (p plan) put(root, path string, data []byte, create bool) error {
	full := filepath.Join(root, path)
	// Never follow symlinks while changing a project.
	for at := full; at != root; at = filepath.Dir(at) {
		info, err := os.Lstat(at)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing symlink: %s", at)
		}
	}
	before, err := os.ReadFile(full)
	exists := err == nil
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if create && exists {
		return fmt.Errorf("file already exists: %s", path)
	}
	mode := os.FileMode(0644)
	if exists {
		info, err := os.Stat(full)
		if err != nil {
			return err
		}
		mode = info.Mode().Perm()
	}
	p[path] = change{before, data, exists, mode}
	return nil
}

func (p plan) apply(root string, dry bool, out io.Writer) error {
	paths := make([]string, 0, len(p))
	for path := range p {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		fmt.Fprintln(out, path)
	}
	if dry {
		return nil
	}
	var done []string
	for _, path := range paths {
		c := p[path]
		full := filepath.Join(root, path)
		err := os.MkdirAll(filepath.Dir(full), 0755)
		if err == nil {
			err = os.WriteFile(full, c.after, c.mode)
		}
		if err != nil {
			// Include the failed write, which may have truncated an existing file.
			done = append(done, path)
			for _, old := range done {
				c := p[old]
				target := filepath.Join(root, old)
				var rollback error
				if c.exists {
					rollback = os.WriteFile(target, c.before, c.mode)
				} else {
					rollback = os.Remove(target)
					if os.IsNotExist(rollback) {
						rollback = nil
					}
				}
				if rollback != nil {
					err = fmt.Errorf("%w; rollback %s: %v", err, old, rollback)
				}
			}
			return err
		}
		done = append(done, path)
	}
	return nil
}
