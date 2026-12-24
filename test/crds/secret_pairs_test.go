// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package crds

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// A value that may come from a Secret has two properties, the value and its
// FromSecret twin. Every twin is read by its type's ConvertToARM: one that is
// not is accepted by the CRD and never sent to Azure.
func TestSecretPairsAreSent(t *testing.T) {
	pairs := 0
	err := filepath.WalkDir("../../apis/arm", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "storage" || d.Name() == "arm" && filepath.Base(filepath.Dir(path)) != "apis") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, "_types_gen.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		twins, read := map[string]bool{}, map[string]bool{}
		for _, decl := range file.Decls {
			switch decl := decl.(type) {
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					typ, ok := spec.(*ast.TypeSpec)
					if !ok {
						continue
					}
					object, ok := typ.Type.(*ast.StructType)
					if !ok {
						continue
					}
					for _, field := range object.Fields.List {
						if field.Tag == nil || !strings.Contains(field.Tag.Value, "optionalSecretPair:") {
							continue
						}
						for _, name := range field.Names {
							if strings.HasSuffix(name.Name, "FromSecret") {
								twins[typ.Name.Name+"."+name.Name] = true
							}
						}
					}
				}
			case *ast.FuncDecl:
				if decl.Name.Name != "ConvertToARM" || decl.Recv == nil {
					continue
				}
				recv, ok := decl.Recv.List[0].Type.(*ast.StarExpr)
				if !ok {
					continue
				}
				typ, ok := recv.X.(*ast.Ident)
				if !ok {
					continue
				}
				ast.Inspect(decl.Body, func(n ast.Node) bool {
					if s, ok := n.(*ast.SelectorExpr); ok {
						read[typ.Name+"."+s.Sel.Name] = true
					}
					return true
				})
			}
		}
		for twin := range twins {
			pairs++
			if !read[twin] {
				t.Errorf("%s: ConvertToARM does not send %s", path, twin)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if pairs < 50 {
		t.Fatalf("only %d pairs found: has the generated code moved?", pairs)
	}
}
