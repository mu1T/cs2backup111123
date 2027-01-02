package testutil_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestInternalTestsUseTestutilTempDir enforces the Windows test-hygiene invariant:
// every *_test.go file under internal/ (outside internal/testutil) must use
// testutil.TempDir(t) rather than raw t.TempDir()/b.TempDir() so Windows
// delete-pending races after atomic rename do not fail test cleanup.
func TestInternalTestsUseTestutilTempDir(t *testing.T) {
	internalRoot := filepath.Clean("..")
	testutilDir := filepath.Join(internalRoot, "testutil")
	fset := token.NewFileSet()
	checkedFiles := 0

	err := filepath.WalkDir(internalRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if filepath.Clean(path) == testutilDir {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		checkedFiles++

		file, parseErr := parser.ParseFile(fset, path, nil, 0)
		if parseErr != nil {
			return parseErr
		}

		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "TempDir" {
				return true
			}
			if ident, ok := sel.X.(*ast.Ident); ok {
				if ident.Name == "os" || ident.Name == "testutil" {
					return true
				}
			}
			pos := fset.Position(call.Pos())
			t.Errorf("%s:%d: use testutil.TempDir(t) instead of direct TempDir() to avoid Windows delete-pending cleanup flakes",
				pos.Filename, pos.Line)
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", internalRoot, err)
	}
	if checkedFiles == 0 {
		t.Fatal("expected at least one *_test.go file under internal/ to be scanned")
	}
}
