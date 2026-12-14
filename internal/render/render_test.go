package render

import (
	"bytes"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

var update = flag.Bool("update", false, "refresh golden files")

var data = Data{Owner: "leniva-ab", Repo: "demo", Year: 2026}

func fixture() fstest.MapFS {
	return fstest.MapFS{
		"templates/base/template.yaml":  {Data: []byte("description: base\nrequires: []\n")},
		"templates/base/README.md.tmpl": {Data: []byte("# {{.Repo}} by {{.Owner}} {{.Year}}\n")},
		"templates/base/.gitignore":     {Data: []byte("*.log\n# {{ not a template }}\n")},
		"templates/base/.github/ci.yml": {Data: []byte("run: ${{ github.token }}\n")},
		"templates/go/template.yaml":    {Data: []byte("description: go\nrequires: [base]\n")},
		"templates/go/Makefile":         {Data: []byte("test:\n\tgo test ./...\n")},
		"templates/go/mise.toml.tmpl":   {Data: []byte("# {{.Repo}}\n[tools]\ngo = \"1\"\n")},
		"templates/other/template.yaml": {Data: []byte("description: other\nrequires: [base]\n")},
		"templates/other/Makefile":      {Data: []byte("clash\n")},
		"templates/lone/template.yaml":  {Data: []byte("description: lone\nrequires: [base]\n")},
		"templates/lone/lone.txt":       {Data: []byte("lone\n")},
		"templates/needy/template.yaml": {Data: []byte("description: needy\nrequires: [missing]\n")},
		"templates/needy/needy.txt":     {Data: []byte("needy\n")},
	}
}

func readTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		out[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRenderBaseGo(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	if err := Render(fixture(), []string{"base", "go"}, data, out); err != nil {
		t.Fatal(err)
	}
	golden := filepath.Join("testdata", "golden", "base-go")
	if *update {
		if err := os.RemoveAll(golden); err != nil {
			t.Fatal(err)
		}
		for rel, content := range readTree(t, out) {
			p := filepath.Join(golden, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	got, want := readTree(t, out), readTree(t, golden)
	if len(got) != len(want) {
		t.Fatalf("file set differs: got %d files, golden %d", len(got), len(want))
	}
	for rel, w := range want {
		if got[rel] != w {
			t.Errorf("%s differs:\ngot  %q\nwant %q", rel, got[rel], w)
		}
	}
}

func TestRenderRequiresBaseFirst(t *testing.T) {
	order, err := resolve(fixture(), []string{"go"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(order, ",") != "base,go" {
		t.Fatalf("order = %v, want [base go]", order)
	}
	order, err = resolve(fixture(), []string{"go", "base", "go", "lone"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(order, ",") != "base,go,lone" {
		t.Fatalf("order = %v, want [base go lone]", order)
	}
}

func TestRenderUnknownTemplate(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	err := Render(fixture(), []string{"base", "nosuch"}, data, out)
	if err == nil || !strings.Contains(err.Error(), "nosuch") {
		t.Fatalf("err = %v, want one naming nosuch", err)
	}
	err = Render(fixture(), []string{"needy"}, data, out)
	if err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("err = %v, want one naming missing", err)
	}
	if _, statErr := os.Stat(out); statErr == nil {
		t.Fatal("output directory created despite error")
	}
}

func TestRenderRefusesNonEmptyDir(t *testing.T) {
	out := t.TempDir()
	keep := filepath.Join(out, "keep.txt")
	if err := os.WriteFile(keep, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := Render(fixture(), []string{"base"}, data, out)
	if err == nil || !strings.Contains(err.Error(), "not empty") {
		t.Fatalf("err = %v, want a not-empty error", err)
	}
	if b, _ := os.ReadFile(keep); string(b) != "mine" {
		t.Fatal("existing file was modified")
	}
	if _, statErr := os.Stat(filepath.Join(out, "README.md")); statErr == nil {
		t.Fatal("rendered into a non-empty directory")
	}
}

func TestRenderAcceptsEmptyExistingDir(t *testing.T) {
	if err := Render(fixture(), []string{"base"}, data, t.TempDir()); err != nil {
		t.Fatal(err)
	}
}

func TestRenderCollision(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	err := Render(fixture(), []string{"go", "other"}, data, out)
	if err == nil || !strings.Contains(err.Error(), "Makefile") {
		t.Fatalf("err = %v, want a collision naming Makefile", err)
	}
	if _, statErr := os.Stat(out); statErr == nil {
		t.Fatal("output directory created despite collision")
	}
}

func TestRenderDeterministic(t *testing.T) {
	a := filepath.Join(t.TempDir(), "a")
	b := filepath.Join(t.TempDir(), "b")
	for _, o := range []string{a, b} {
		if err := Render(fixture(), []string{"go", "lone"}, data, o); err != nil {
			t.Fatal(err)
		}
	}
	ta, tb := readTree(t, a), readTree(t, b)
	if len(ta) != len(tb) {
		t.Fatalf("file sets differ: %d vs %d", len(ta), len(tb))
	}
	for rel, c := range ta {
		if !bytes.Equal([]byte(c), []byte(tb[rel])) {
			t.Errorf("%s differs between renders", rel)
		}
	}
}

func TestRenderCopiesNonTemplatesVerbatim(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	if err := Render(fixture(), []string{"base"}, data, out); err != nil {
		t.Fatal(err)
	}
	got := readTree(t, out)
	if got[".github/ci.yml"] != "run: ${{ github.token }}\n" {
		t.Errorf("non-template file altered: %q", got[".github/ci.yml"])
	}
	if _, ok := got["template.yaml"]; ok {
		t.Error("template.yaml leaked into the output")
	}
}

func TestRealTemplatesRender(t *testing.T) {
	root := os.DirFS(filepath.Join("..", ".."))
	entries, err := fs.ReadDir(root, "templates")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		t.Run(e.Name(), func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "out")
			if err := Render(root, []string{"base", e.Name()}, data, out); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRealCodeOwners(t *testing.T) {
	root := os.DirFS(filepath.Join("..", ".."))
	for owners, want := range map[string]string{"": "* @aydabd\n", "@org/team": "* @org/team\n"} {
		out := filepath.Join(t.TempDir(), "out")
		d := data
		d.CodeOwners = owners
		if err := Render(root, []string{"base"}, d, out); err != nil {
			t.Fatal(err)
		}
		if got := readTree(t, out)[".github/CODEOWNERS"]; got != want {
			t.Errorf("CodeOwners %q: got %q, want %q", owners, got, want)
		}
	}
}

func TestRenderRefusesSymlinks(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "templates", "evil")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "template.yaml"), []byte("requires: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/hosts", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "out")
	err := Render(os.DirFS(root), []string{"evil"}, data, out)
	if err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("err = %v, want a symlink error", err)
	}
	if _, statErr := os.Stat(out); statErr == nil {
		t.Fatal("output directory created despite symlink")
	}
}

func TestRealBaseCIWorkflow(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	if err := Render(os.DirFS(filepath.Join("..", "..")), []string{"base"}, data, out); err != nil {
		t.Fatal(err)
	}
	ci := readTree(t, out)[".github/workflows/ci.yml"]
	for _, want := range []string{
		"push:\n    branches: [main]",
		"types: [opened, synchronize, reopened, edited]",
		"if: github.event_name == 'pull_request'",
		"id-token: write",
		"pr-policy.yml@main",
		"workflow-lint.yml@main",
		"report.yml@main",
		"vars.IBROKER_URL != ''",
		"conclusion: ${{ contains(needs.*.result, 'failure')",
	} {
		if !strings.Contains(ci, want) {
			t.Errorf("base ci.yml lacks %q", want)
		}
	}
}

func TestRealLanguageTemplatesShipLockfiles(t *testing.T) {
	for _, l := range []string{"go", "python", "typescript"} {
		out := filepath.Join(t.TempDir(), "out")
		if err := Render(os.DirFS(filepath.Join("..", "..")), []string{l}, data, out); err != nil {
			t.Fatal(err)
		}
		tree := readTree(t, out)
		if _, ok := tree["mise.lock"]; !ok {
			t.Errorf("%s: mise.lock missing", l)
		}
		if strings.Contains(tree["mise.toml"], "actionlint") {
			t.Errorf("%s: mise.toml still pins actionlint", l)
		}
	}
}
