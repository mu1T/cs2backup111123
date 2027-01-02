package atomicfile_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestExportedDeleteFunctionsGuardSymlinks enforces the mechanical safety invariant:
// every exported Delete*, Fix*, or Clean* function under internal/{backup,lan,app,vcfg,video,profiles,webdav,cfgimport}
// that calls os.Remove or os.RemoveAll directly must inspect the target via os.Lstat
// or atomicfile.LstatNoSymlink (never blindly following symlinks/junctions).
func TestExportedDeleteFunctionsGuardSymlinks(t *testing.T) {
	internalRoot := filepath.Clean("..")
	dirs := []string{
		filepath.Join(internalRoot, "backup"),
		filepath.Join(internalRoot, "lan"),
		filepath.Join(internalRoot, "app"),
		filepath.Join(internalRoot, "vcfg"),
		filepath.Join(internalRoot, "video"),
		filepath.Join(internalRoot, "profiles"),
		filepath.Join(internalRoot, "webdav"),
		filepath.Join(internalRoot, "cfgimport"),
	}

	fset := token.NewFileSet()
	checked := 0
	checkedByDir := make(map[string]int)

	for _, dir := range dirs {
		dirKey := filepath.Base(dir)
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
				return nil
			}
			file, parseErr := parser.ParseFile(fset, path, nil, 0)
			if parseErr != nil {
				return parseErr
			}

			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil || (!strings.HasPrefix(fn.Name.Name, "Delete") && !strings.HasPrefix(fn.Name.Name, "Fix") && !strings.HasPrefix(fn.Name.Name, "Clean")) {
					continue
				}

				hasRemove := false
				hasLstatGuard := false
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					sel, ok := call.Fun.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					ident, ok := sel.X.(*ast.Ident)
					if !ok {
						return true
					}
					if ident.Name == "os" && (sel.Sel.Name == "Remove" || sel.Sel.Name == "RemoveAll") {
						hasRemove = true
					}
					if (ident.Name == "os" && sel.Sel.Name == "Lstat") ||
						(ident.Name == "atomicfile" && sel.Sel.Name == "LstatNoSymlink") {
						hasLstatGuard = true
					}
					return true
				})

				if hasRemove {
					checked++
					checkedByDir[dirKey]++
					if !hasLstatGuard {
						pos := fset.Position(fn.Pos())
						t.Errorf("%s:%d: exported %s calls os.Remove/RemoveAll without os.Lstat or atomicfile.LstatNoSymlink guard",
							pos.Filename, pos.Line, fn.Name.Name)
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}

	if checked == 0 {
		t.Fatal("expected at least one exported Delete*/Fix*/Clean* function calling os.Remove/RemoveAll to be verified")
	}
	for _, mustCover := range []string{"backup", "vcfg", "video", "profiles"} {
		if checkedByDir[mustCover] == 0 {
			t.Errorf("expected at least one checked Delete*/Fix*/Clean* function in internal/%s, got 0", mustCover)
		}
	}
}
