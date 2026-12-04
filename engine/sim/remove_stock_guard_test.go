package sim

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestPackEntriesLeaveThroughRemoveStock reads the engine source and fails on a
// delete(x.Inventory, …) outside Actor.removeStock. Such a delete leaves the
// wear of a garment or tool behind for the next one of its kind (LLM-1190).
func TestPackEntriesLeaveThroughRemoveStock(t *testing.T) {
	fset := token.NewFileSet()
	inRemoveStock := 0
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			fn, isFunc := decl.(*ast.FuncDecl)
			allowed := isFunc && fn.Name.Name == "removeStock"
			ast.Inspect(decl, func(n ast.Node) bool {
				if !deletesPackEntry(n) {
					return true
				}
				if allowed {
					inRemoveStock++
				} else {
					t.Errorf("%s: delete from Inventory — use removeStock, which also drops the wear", fset.Position(n.Pos()))
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk the engine source: %v", err)
	}
	// Proves the scan still recognises the call it looks for.
	if inRemoveStock != 1 {
		t.Errorf("found %d deletes from Inventory in removeStock, want 1", inRemoveStock)
	}
}

// deletesPackEntry reports a call of the form delete(x.Inventory, …).
func deletesPackEntry(n ast.Node) bool {
	call, ok := n.(*ast.CallExpr)
	if !ok || len(call.Args) != 2 {
		return false
	}
	fn, ok := call.Fun.(*ast.Ident)
	if !ok || fn.Name != "delete" {
		return false
	}
	pack, ok := call.Args[0].(*ast.SelectorExpr)
	return ok && pack.Sel.Name == "Inventory"
}
