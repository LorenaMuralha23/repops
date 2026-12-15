package gitcopy_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

var (
	_ ports.LocalCopier = gitcopy.New()
	_ ports.GitCheck    = gitcopy.New()
)

func exportedNames(t *testing.T, dir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		af, err := parser.ParseFile(token.NewFileSet(), f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range af.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil && d.Name.IsExported() {
					names = append(names, d.Name.Name)
				}
			case *ast.GenDecl:
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.TypeSpec:
						if s.Name.IsExported() {
							names = append(names, s.Name.Name)
						}
					case *ast.ValueSpec:
						for _, n := range s.Names {
							if n.IsExported() {
								names = append(names, n.Name)
							}
						}
					}
				}
			}
		}
	}
	sort.Strings(names)
	return names
}

// UC-05 plan §5.1: the exported surface is exactly what the QA-A15 amendment
// names. The production package exports the alias and New() and nothing else,
// so no exported identifier of gitcopy reaches a non-production option.
func TestExportedSurface(t *testing.T) {
	for dir, want := range map[string]string{
		".":               "Copier New",
		"internal/copier": "Copier New Options Production",
		"gitcopytest":     "Mode New NewServer Options Request Server ServerOptions",
	} {
		got := strings.Join(exportedNames(t, dir), " ")
		w := strings.Fields(want)
		sort.Strings(w)
		if got != strings.Join(w, " ") {
			t.Errorf("%s exports %q, want %q", dir, got, strings.Join(w, " "))
		}
	}
}
