package sim

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestNoticeKinds_ListsEveryPayload reads the source of this package. A payload type that
// is not in noticeKinds is refused when it is recorded, so its change is told to nobody.
// The saved form of each listed kind is pinned in repo/pg.
func TestNoticeKinds_ListsEveryPayload(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	declared := map[string]bool{}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			// Every payload has the method isNoticeData, on the plain type.
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv != nil && fn.Name.Name == "isNoticeData" {
				if typ, ok := fn.Recv.List[0].Type.(*ast.Ident); ok {
					declared[typ.Name] = true
				} else {
					t.Errorf("%s: isNoticeData has a pointer receiver; a payload is a plain value", name)
				}
			}
		}
	}
	listed := map[string]bool{}
	kinds := map[NoticeKind]bool{noticeKindOverflow: true}
	for _, k := range noticeKinds {
		listed[reflect.TypeOf(k).Name()] = true
		if k.Kind() == "" || kinds[k.Kind()] {
			t.Errorf("%T: the kind %q is empty or not its own", k, k.Kind())
		}
		kinds[k.Kind()] = true
	}
	if !maps.Equal(declared, listed) {
		t.Errorf("payload types in the source: %v\nin noticeKinds: %v",
			slices.Sorted(maps.Keys(declared)), slices.Sorted(maps.Keys(listed)))
	}
}
