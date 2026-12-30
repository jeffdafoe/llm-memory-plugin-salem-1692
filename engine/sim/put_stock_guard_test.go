package sim_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestPackEntriesArriveThroughPutStock reads the engine source and fails on goods that
// reach a pack without Actor.putStock: a write to x.Inventory[…] other than -= or --,
// a filled map put in x.Inventory, or maps.Copy into it. Such an arrival leaves
// Actor.BoughtFrom standing, and the villager is then told that a gift or his own work
// was bought of somebody (LLM-1462).
//
// It sees writes that name x.Inventory. It does not see one through another variable
// (pack := a.Inventory; pack[kind]++), so do not write to a pack that way.
func TestPackEntriesArriveThroughPutStock(t *testing.T) {
	// The functions that write a count and are not an arrival.
	notArrivals := map[string]string{
		"CloneActor":           "copies a pack, and BoughtFrom beside it",
		"clampActors":          "caps the count in the checkpoint copy",
		"loadAllInventory":     "loads a pack, and bought_from beside it",
		"applyVisitorPlan":     "loads a visitor's pack; his purchases are not kept",
		"encodeVisitorPlan":    "fills a JSON row",
		"handlePCMe":           "fills a wire struct",
		"handleUmbilicalAgent": "fills a wire struct",
		"withShelf":            "a view of a person to read, with the goods of his shelf in it",
		"WithShelf":            "the same of a snapshot",
	}
	inPutStock := 0
	fset := token.NewFileSet()
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			name := ""
			if fn, ok := decl.(*ast.FuncDecl); ok {
				name = fn.Name.Name
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				switch {
				case !raisesPack(n):
				case name == "putStock":
					inPutStock++
				case notArrivals[name] == "":
					t.Errorf("%s: goods arrive in a pack in %s — use putStock, or putBought for a purchase", fset.Position(n.Pos()), name)
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk the engine source: %v", err)
	}
	// Proves the scan still recognises the write it looks for.
	if inPutStock != 1 {
		t.Errorf("found %d writes to Inventory in putStock, want 1", inPutStock)
	}
}

// raisesPack reports a statement that can add to a pack. An empty map (a make call or
// {}) adds nothing.
func raisesPack(n ast.Node) bool {
	isPack := func(e ast.Expr) bool {
		sel, ok := e.(*ast.SelectorExpr)
		return ok && sel.Sel.Name == "Inventory"
	}
	isEntry := func(e ast.Expr) bool {
		index, ok := e.(*ast.IndexExpr)
		return ok && isPack(index.X)
	}
	switch s := n.(type) {
	case *ast.CallExpr:
		fn, ok := s.Fun.(*ast.SelectorExpr)
		return ok && fn.Sel.Name == "Copy" && len(s.Args) == 2 && isPack(s.Args[0])
	case *ast.IncDecStmt:
		return s.Tok == token.INC && isEntry(s.X)
	case *ast.AssignStmt:
		if s.Tok == token.SUB_ASSIGN {
			return false
		}
		for i, l := range s.Lhs {
			if isEntry(l) {
				return true
			}
			if isPack(l) && len(s.Rhs) == len(s.Lhs) && !isEmptyMap(s.Rhs[i]) {
				return true
			}
		}
	}
	return false
}

func isEmptyMap(e ast.Expr) bool {
	switch v := e.(type) {
	case *ast.CompositeLit:
		return len(v.Elts) == 0
	case *ast.CallExpr:
		fn, ok := v.Fun.(*ast.Ident)
		return ok && fn.Name == "make"
	}
	return false
}
