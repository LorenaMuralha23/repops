package plan

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"strings"
	"testing"
)

// TestConfirmIsTheOnlyConstructor reads the package source: no other code may
// be able to produce or change a Confirmed (ADR-0002 item 3, AC-24). Outside
// this package the unexported fields already prevent it; inside, the type name
// may appear only in its declaration, as the value receiver of its methods and
// in Preview.Confirm.
func TestConfirmIsTheOnlyConstructor(t *testing.T) {
	typ := reflect.TypeOf(Confirmed{})
	for i := range typ.NumField() {
		if f := typ.Field(i); f.IsExported() {
			t.Errorf("Confirmed.%s is exported: any package could set it", f.Name)
		}
	}

	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	sawConfirm := false
	for _, file := range files {
		name := file.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range parsed.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				receiver := ""
				if d.Recv != nil {
					receiver = typeName(d.Recv.List[0].Type)
				}
				if receiver == "Preview" && d.Name.Name == "Confirm" {
					sawConfirm = true
					continue
				}
				// A value receiver is the one allowed mention; "*Confirmed"
				// does not match and is reported by the walk.
				if receiver == "Confirmed" {
					forbidMention(t, fset, d.Type)
					forbidMention(t, fset, d.Body)
					continue
				}
				forbidMention(t, fset, d)
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					if ts, ok := spec.(*ast.TypeSpec); ok && ts.Name.Name == "Confirmed" && !ts.Assign.IsValid() {
						continue
					}
					forbidMention(t, fset, spec)
				}
			}
		}
	}
	if !sawConfirm {
		t.Error("Preview.Confirm not found: the check no longer matches the code")
	}
}

func typeName(e ast.Expr) string {
	if id, ok := e.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func forbidMention(t *testing.T, fset *token.FileSet, node ast.Node) {
	t.Helper()
	ast.Inspect(node, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == "Confirmed" {
			t.Errorf("%s: Confirmed used outside Preview.Confirm", fset.Position(id.Pos()))
		}
		return true
	})
}
