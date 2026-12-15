package internal_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const (
	module      = "github.com/LorenaMuralha23/repops"
	gitcopyDir  = "internal/adapters/gitcopy"
	testkitDir  = "internal/adapters/gitcopy/gitcopytest"
	testkitPath = module + "/" + testkitDir
	internalSeg = module + "/" + gitcopyDir + "/internal"
)

// violations returns what is wrong with the imports of one non-test Go file
// whose slash-separated path relative to the module root is rel (UC-05 plan
// §5.1 guard 1, D-6): only gitcopytest's own files may import gitcopytest, and
// only files below internal/adapters/gitcopy may import its internal packages
// (the compiler enforces the second rule too; the test documents it).
func violations(rel string, imports []string) []string {
	var out []string
	for _, p := range imports {
		switch {
		case p == testkitPath || strings.HasPrefix(p, testkitPath+"/"):
			if rel != testkitDir && !strings.HasPrefix(rel, testkitDir+"/") {
				out = append(out, rel+" imports "+p)
			}
		case p == internalSeg || strings.HasPrefix(p, internalSeg+"/"):
			if !strings.HasPrefix(rel, gitcopyDir+"/") {
				out = append(out, rel+" imports "+p)
			}
		}
	}
	return out
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

// The test support never reaches a production file.
func TestTestSupportIsNeverImportedByProductionCode(t *testing.T) {
	root := moduleRoot(t)
	checked := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "testdata", "spikes":
				return filepath.SkipDir
			}
			if path != root {
				if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
					return filepath.SkipDir // another module
				}
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		var imports []string
		for _, im := range f.Imports {
			p, err := strconv.Unquote(im.Path.Value)
			if err != nil {
				return err
			}
			imports = append(imports, p)
		}
		rel, _ := filepath.Rel(root, path)
		for _, v := range violations(filepath.ToSlash(rel), imports) {
			t.Error(v)
		}
		checked++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 50 {
		t.Fatalf("only %d files checked: the walk is broken", checked)
	}
}

// The guard itself: what it must refuse and what it must allow.
func TestGuardRules(t *testing.T) {
	cases := []struct {
		rel     string
		imports []string
		bad     int
	}{
		{"cmd/repops/main.go", []string{testkitPath}, 1},
		{"internal/cli/delete.go", []string{testkitPath}, 1},
		{"internal/adapters/gitcopy/gitcopy.go", []string{testkitPath}, 1},
		{"internal/adapters/gitcopy/internal/copier/copier.go", []string{testkitPath}, 1},
		{"cmd/repops/main.go", []string{internalSeg + "/copier"}, 1},
		{"internal/cli/delete.go", []string{internalSeg + "/copier"}, 1},
		{"internal/adapters/gitcopy/gitcopy.go", []string{internalSeg + "/copier"}, 0},
		{"internal/adapters/gitcopy/gitcopytest/gitcopytest.go", []string{internalSeg + "/copier", module + "/internal/adapters/gitcopy"}, 0},
		{"internal/adapters/gitcopy/gitcopytest/server.go", []string{"net/http/cgi"}, 0},
		{"internal/adapters/gitcopy2/x.go", []string{internalSeg + "/copier"}, 1},
		{"cmd/repops/main.go", []string{module + "/internal/adapters/gitcopy", "os"}, 0},
	}
	for _, c := range cases {
		if got := violations(c.rel, c.imports); len(got) != c.bad {
			t.Errorf("%s importing %v: %d violations %v, want %d", c.rel, c.imports, len(got), got, c.bad)
		}
	}
}
