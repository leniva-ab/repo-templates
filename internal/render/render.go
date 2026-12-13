// Package render writes the chosen templates of this repository into a new directory.
package render

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"text/template"
)

// Data is what *.tmpl files can reference.
type Data struct {
	Owner, Repo string
	Year        int
	// CodeOwners is the CODEOWNERS owner list; empty means DefaultCodeOwners.
	CodeOwners string
}

// DefaultCodeOwners is used until an organization team exists.
const DefaultCodeOwners = "@aydabd"

const (
	templatesDir = "templates"
	manifestName = "template.yaml"
	tmplSuffix   = ".tmpl"
)

type file struct {
	path    string
	content []byte
	mode    os.FileMode
	source  string
}

// Render resolves names and their requirements, renders them into outDir and
// refuses an outDir that already holds files. Nothing is written on error.
func Render(fsys fs.FS, names []string, data Data, outDir string) error {
	if err := checkEmpty(outDir); err != nil {
		return err
	}
	if data.CodeOwners == "" {
		data.CodeOwners = DefaultCodeOwners
	}
	order, err := resolve(fsys, names)
	if err != nil {
		return err
	}
	seen := map[string]file{}
	var files []file
	for _, name := range order {
		list, err := collect(fsys, name, data)
		if err != nil {
			return err
		}
		for _, f := range list {
			if prev, ok := seen[f.path]; ok {
				return fmt.Errorf("path %s is produced by both template %q and template %q", f.path, prev.source, name)
			}
			seen[f.path] = f
			files = append(files, f)
		}
	}
	for _, f := range files {
		dst := filepath.Join(outDir, filepath.FromSlash(f.path))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, f.content, f.mode); err != nil {
			return err
		}
	}
	return nil
}

func checkEmpty(dir string) error {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(entries) > 0 {
		return fmt.Errorf("output directory %s is not empty", dir)
	}
	return nil
}

// resolve returns names plus everything they require: requirements before the
// template that needs them, each once, in first-seen order.
func resolve(fsys fs.FS, names []string) ([]string, error) {
	var order []string
	done := map[string]bool{}
	active := map[string]bool{}
	var visit func(name string) error
	visit = func(name string) error {
		if done[name] {
			return nil
		}
		if active[name] {
			return fmt.Errorf("template %q requires itself", name)
		}
		active[name] = true
		requires, err := readRequires(fsys, name)
		if err != nil {
			return err
		}
		for _, r := range requires {
			if err := visit(r); err != nil {
				return fmt.Errorf("template %q requires %q: %w", name, r, err)
			}
		}
		active[name] = false
		done[name] = true
		order = append(order, name)
		return nil
	}
	for _, n := range names {
		if err := visit(n); err != nil {
			return nil, err
		}
	}
	return order, nil
}

func readRequires(fsys fs.FS, name string) ([]string, error) {
	if name == "" || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return nil, fmt.Errorf("invalid template name %q", name)
	}
	b, err := fs.ReadFile(fsys, path.Join(templatesDir, name, manifestName))
	if err != nil {
		return nil, fmt.Errorf("unknown template %q", name)
	}
	for _, line := range strings.Split(string(b), "\n") {
		v, ok := strings.CutPrefix(line, "requires:")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		v, ok = strings.CutPrefix(v, "[")
		if !ok {
			return nil, fmt.Errorf("template %q: requires must be a flow list like [base]", name)
		}
		v, ok = strings.CutSuffix(v, "]")
		if !ok {
			return nil, fmt.Errorf("template %q: requires list is not closed", name)
		}
		var out []string
		for _, item := range strings.Split(v, ",") {
			if item = strings.TrimSpace(item); item != "" {
				out = append(out, item)
			}
		}
		return out, nil
	}
	return nil, nil
}

func collect(fsys fs.FS, name string, data Data) ([]file, error) {
	root := path.Join(templatesDir, name)
	top, err := fs.ReadDir(fsys, templatesDir)
	if err != nil {
		return nil, err
	}
	for _, e := range top {
		if e.Name() == name && e.Type()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("template %q: symlinks are not allowed", name)
		}
	}
	var files []file
	err = fs.WalkDir(fsys, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("template %q: symlink %s is not allowed", name, p)
		}
		if d.IsDir() {
			return nil
		}
		rel := strings.TrimPrefix(p, root+"/")
		if rel == manifestName {
			return nil
		}
		content, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if info.Mode()&0o111 != 0 {
			mode = 0o755
		}
		if out, ok := strings.CutSuffix(rel, tmplSuffix); ok {
			t, err := template.New(p).Option("missingkey=error").Parse(string(content))
			if err != nil {
				return fmt.Errorf("template %q: %w", name, err)
			}
			var buf bytes.Buffer
			if err := t.Execute(&buf, data); err != nil {
				return fmt.Errorf("template %q: %w", name, err)
			}
			rel, content = out, buf.Bytes()
		}
		files = append(files, file{path: rel, content: content, mode: mode, source: name})
		return nil
	})
	return files, err
}
