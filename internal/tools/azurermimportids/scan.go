// Copyright 2016-2026, Pulumi Corporation.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pulumi-proserv/pulumi-tool-import/importids/catalog"
)

const evidenceRoot = "terraform-provider-azurerm/"

type finding struct {
	pos      string // file:line relative to the checkout
	explicit bool   // a passing step with its own import ID
}

// scan walks internal/services/**/*_test.go in an azurerm checkout. Files are
// visited in lexical order, so the first finding per type is deterministic.
func scan(checkout string) (map[string]catalog.FormatEntry, error) {
	passThrough := map[string]finding{}
	explicit := map[string]finding{}
	root := filepath.Join(checkout, "internal", "services")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return err
		}
		rel, err := filepath.Rel(checkout, path)
		if err != nil {
			return err
		}
		return scanFile(path, filepath.ToSlash(rel), func(typ string, f finding) {
			target := passThrough
			if f.explicit {
				target = explicit
			}
			if _, seen := target[typ]; !seen {
				target[typ] = f
			}
		})
	})
	if err != nil {
		return nil, err
	}

	types := map[string]catalog.FormatEntry{}
	for typ, f := range explicit {
		types[typ] = catalog.FormatEntry{
			Manual:   true,
			Evidence: evidenceRoot + f.pos + " explicit ImportStateId; review by hand",
		}
	}
	for typ, f := range passThrough {
		if _, manual := types[typ]; manual {
			continue
		}
		types[typ] = catalog.FormatEntry{
			Template: "{id}",
			Evidence: evidenceRoot + f.pos + " acceptance.TestData.ImportStep (imports the state ID)",
		}
	}
	for typ, e := range types {
		docsPath := filepath.Join("website", "docs", "r", strings.TrimPrefix(typ, "azurerm_")+".html.markdown")
		if example := docsExample(filepath.Join(checkout, docsPath), typ); example != "" {
			e.Docs = example
			e.DocsSource = evidenceRoot + filepath.ToSlash(docsPath)
			types[typ] = e
		}
	}
	return types, nil
}

func scanFile(path, rel string, record func(string, finding)) error {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return fmt.Errorf("%s: %w", rel, err)
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		// data := acceptance.BuildTestData(t, "azurerm_x", "test")
		vars := map[string]string{}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			assign, ok := n.(*ast.AssignStmt)
			if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
				return true
			}
			ident, ok := assign.Lhs[0].(*ast.Ident)
			if !ok {
				return true
			}
			if typ := buildTestDataType(assign.Rhs[0]); typ != "" {
				vars[ident.Name] = typ
			}
			return true
		})
		if len(vars) == 0 {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				// data.ImportStep(...) imports data.ResourceName by its state ID.
				sel, ok := n.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "ImportStep" {
					return true
				}
				if x, ok := sel.X.(*ast.Ident); ok && vars[x.Name] != "" {
					record(vars[x.Name], finding{pos: fmt.Sprintf("%s:%d", rel, fset.Position(n.Pos()).Line)})
				}
			case *ast.CompositeLit:
				keys := map[string]ast.Expr{}
				for _, elt := range n.Elts {
					if kv, ok := elt.(*ast.KeyValueExpr); ok {
						if k, ok := kv.Key.(*ast.Ident); ok {
							keys[k.Name] = kv.Value
						}
					}
				}
				_, id := keys["ImportStateId"]
				_, idFunc := keys["ImportStateIdFunc"]
				_, expectErr := keys["ExpectError"]
				if (!id && !idFunc) || expectErr {
					return true
				}
				// ResourceName: data.ResourceName
				if sel, ok := keys["ResourceName"].(*ast.SelectorExpr); ok {
					if x, ok := sel.X.(*ast.Ident); ok && vars[x.Name] != "" {
						record(vars[x.Name], finding{pos: fmt.Sprintf("%s:%d", rel, fset.Position(n.Pos()).Line), explicit: true})
					}
				}
			}
			return true
		})
	}
	return nil
}

func buildTestDataType(expr ast.Expr) string {
	call, ok := expr.(*ast.CallExpr)
	if !ok || len(call.Args) < 2 {
		return ""
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "BuildTestData" {
		return ""
	}
	lit, ok := call.Args[1].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return ""
	}
	typ, err := strconv.Unquote(lit.Value)
	if err != nil || !strings.HasPrefix(typ, "azurerm_") {
		return ""
	}
	return typ
}

// docsExample returns the first "terraform import <typ>." line in the docs.
func docsExample(path, typ string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if strings.HasPrefix(line, "terraform import "+typ+".") {
			return line
		}
	}
	return ""
}
