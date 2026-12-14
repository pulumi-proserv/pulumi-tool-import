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
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// pkgIndex holds the non-test declarations of one azurerm Go package.
type pkgIndex struct {
	funcs   map[string]*ast.FuncDecl            // package-level functions
	methods map[string]map[string]*ast.FuncDecl // receiver type -> method
	structs map[string]*ast.StructType
}

// resource is where one azurerm resource type is implemented.
type resource struct {
	pkg   *pkgIndex
	typed bool
	// Untyped: the constructor returning *pluginsdk.Resource.
	ctor *ast.FuncDecl
	// Typed: the receiver type of the sdk.Resource methods.
	recv string
}

type provider struct {
	fset      *token.FileSet
	checkout  string
	resources map[string]resource
}

func (p *provider) pos(n ast.Node) string {
	pos := p.fset.Position(n.Pos())
	rel, err := filepath.Rel(p.checkout, pos.Filename)
	if err != nil {
		rel = pos.Filename
	}
	return fmt.Sprintf("%s%s:%d", evidenceRoot, filepath.ToSlash(rel), pos.Line)
}

// indexProvider parses every non-test package under internal/services and
// finds each resource's implementation: SupportedResources map entries for
// pluginsdk resources, and ResourceType methods of types with a Create method
// for typed (sdk.Resource) resources.
func indexProvider(checkout string) (*provider, error) {
	p := &provider{fset: token.NewFileSet(), checkout: checkout, resources: map[string]resource{}}
	dirs := map[string][]string{}
	root := filepath.Join(checkout, "internal", "services")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		dirs[filepath.Dir(path)] = append(dirs[filepath.Dir(path)], path)
		return nil
	})
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(dirs))
	for dir := range dirs {
		names = append(names, dir)
	}
	sort.Strings(names)
	for _, dir := range names {
		pkg := &pkgIndex{funcs: map[string]*ast.FuncDecl{}, methods: map[string]map[string]*ast.FuncDecl{}, structs: map[string]*ast.StructType{}}
		var files []*ast.File
		for _, path := range dirs[dir] {
			src, err := os.ReadFile(path)
			if err != nil {
				return nil, err
			}
			f, err := parser.ParseFile(p.fset, path, src, 0)
			if err != nil {
				return nil, err
			}
			files = append(files, f)
			for _, decl := range f.Decls {
				switch decl := decl.(type) {
				case *ast.FuncDecl:
					if decl.Recv == nil {
						pkg.funcs[decl.Name.Name] = decl
						continue
					}
					recv := recvName(decl)
					if pkg.methods[recv] == nil {
						pkg.methods[recv] = map[string]*ast.FuncDecl{}
					}
					pkg.methods[recv][decl.Name.Name] = decl
				case *ast.GenDecl:
					for _, spec := range decl.Specs {
						if ts, ok := spec.(*ast.TypeSpec); ok {
							if st, ok := ts.Type.(*ast.StructType); ok {
								pkg.structs[ts.Name.Name] = st
							}
						}
					}
				}
			}
		}
		for _, f := range files {
			p.registerUntyped(pkg, f)
		}
		for recv, methods := range pkg.methods {
			rt, ok := methods["ResourceType"]
			if !ok || methods["Create"] == nil {
				continue
			}
			if typ := returnedString(rt); typ != "" {
				p.resources[typ] = resource{pkg: pkg, typed: true, recv: recv}
			}
		}
	}
	return p, nil
}

// registerUntyped records the "azurerm_x": constructor() entries of a
// SupportedResources method.
func (p *provider) registerUntyped(pkg *pkgIndex, f *ast.File) {
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "SupportedResources" || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			kv, ok := n.(*ast.KeyValueExpr)
			if !ok {
				return true
			}
			typ := stringLit(kv.Key)
			call, ok := kv.Value.(*ast.CallExpr)
			if typ == "" || !ok {
				return true
			}
			if id, ok := call.Fun.(*ast.Ident); ok && pkg.funcs[id.Name] != nil {
				p.resources[typ] = resource{pkg: pkg, ctor: pkg.funcs[id.Name]}
			}
			return true
		})
	}
}

func recvName(fn *ast.FuncDecl) string {
	t := fn.Recv.List[0].Type
	if star, ok := t.(*ast.StarExpr); ok {
		t = star.X
	}
	if id, ok := t.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func returnedString(fn *ast.FuncDecl) string {
	if fn.Body == nil || len(fn.Body.List) != 1 {
		return ""
	}
	ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return ""
	}
	return stringLit(ret.Results[0])
}

func stringLit(e ast.Expr) string {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return ""
	}
	s, err := strconv.Unquote(lit.Value)
	if err != nil {
		return ""
	}
	return s
}

// closure returns the roots plus every package function or receiver method
// they reference, transitively.
func (r resource) closure(roots ...ast.Node) []ast.Node {
	seen := map[*ast.FuncDecl]bool{}
	var out []ast.Node
	var visit func(n ast.Node)
	visit = func(n ast.Node) {
		if n == nil {
			return
		}
		out = append(out, n)
		ast.Inspect(n, func(n ast.Node) bool {
			var fn *ast.FuncDecl
			switch n := n.(type) {
			case *ast.Ident:
				fn = r.pkg.funcs[n.Name]
			case *ast.SelectorExpr:
				if r.recv != "" {
					if _, ok := n.X.(*ast.Ident); ok {
						fn = r.pkg.methods[r.recv][n.Sel.Name]
					}
				}
			}
			if fn != nil && !seen[fn] {
				seen[fn] = true
				visit(fn)
			}
			return true
		})
	}
	for _, root := range roots {
		if fn, ok := root.(*ast.FuncDecl); ok {
			if seen[fn] {
				continue
			}
			seen[fn] = true
		}
		visit(root)
	}
	return out
}

// untypedRoots returns the Read and Importer values of the constructor's
// &pluginsdk.Resource{...} literal.
func (r resource) untypedRoots() (read ast.Node, importer ast.Node) {
	ast.Inspect(r.ctor, func(n ast.Node) bool {
		kv, ok := n.(*ast.KeyValueExpr)
		if !ok {
			return true
		}
		if k, ok := kv.Key.(*ast.Ident); ok {
			switch k.Name {
			case "Read":
				if read == nil {
					read = kv.Value
				}
			case "Importer":
				if importer == nil {
					importer = kv.Value
				}
			}
		}
		return true
	})
	return read, importer
}

// schemaEntry finds the schema for the key field in a map[string]*Schema
// literal reached from the constructor (untyped) or Arguments method
// (typed). Outer maps are visited first, so a top-level key wins over a
// nested block's key of the same name. The literal is nil when the value
// comes from a helper call such as commonschema.Location().
func (r resource) schemaEntry(field string) (lit *ast.CompositeLit, found bool) {
	var root ast.Node = r.ctor
	if r.typed {
		root = r.pkg.methods[r.recv]["Arguments"]
	}
	if root == nil {
		return nil, false
	}
	for _, n := range r.closure(root) {
		ast.Inspect(n, func(n ast.Node) bool {
			if found {
				return false
			}
			m, ok := n.(*ast.CompositeLit)
			if !ok || !isSchemaMap(m.Type) {
				return true
			}
			for _, elt := range m.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok || stringLit(kv.Key) != field {
					continue
				}
				found = true
				v := kv.Value
				if u, ok := v.(*ast.UnaryExpr); ok {
					v = u.X
				}
				lit, _ = v.(*ast.CompositeLit)
				return false
			}
			return true
		})
		if found {
			break
		}
	}
	return lit, found
}

// isSchemaMap matches map[string]*pluginsdk.Schema (or schema.Schema).
func isSchemaMap(t ast.Expr) bool {
	m, ok := t.(*ast.MapType)
	if !ok {
		return false
	}
	star, ok := m.Value.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Schema"
}

func keyValue(lit *ast.CompositeLit, key string) ast.Expr {
	if lit == nil {
		return nil
	}
	for _, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			if k, ok := kv.Key.(*ast.Ident); ok && k.Name == key {
				return kv.Value
			}
		}
	}
	return nil
}

// literal returns the Go value of a bool, string or integer literal.
func literal(e ast.Expr) (any, bool) {
	switch e := e.(type) {
	case *ast.Ident:
		switch e.Name {
		case "true":
			return true, true
		case "false":
			return false, true
		}
	case *ast.BasicLit:
		switch e.Kind {
		case token.STRING:
			return stringLit(e), true
		case token.INT:
			if v, err := strconv.ParseInt(e.Value, 0, 64); err == nil {
				return v, true
			}
		}
	case *ast.UnaryExpr:
		if e.Op == token.SUB {
			if v, ok := literal(e.X); ok {
				if i, ok := v.(int64); ok {
					return -i, true
				}
			}
		}
	}
	return nil, false
}

// modelField returns the Go field name tagged tfschema:"field" in the typed
// resource's model struct.
func (r resource) modelField(field string) (model, name string) {
	mo := r.pkg.methods[r.recv]["ModelObject"]
	if mo == nil {
		return "", ""
	}
	ast.Inspect(mo, func(n ast.Node) bool {
		if lit, ok := n.(*ast.CompositeLit); ok {
			if id, ok := lit.Type.(*ast.Ident); ok {
				model = id.Name
				return false
			}
		}
		return true
	})
	st := r.pkg.structs[model]
	if st == nil {
		return model, ""
	}
	for _, f := range st.Fields.List {
		if f.Tag == nil || len(f.Names) != 1 {
			continue
		}
		tag, err := strconv.Unquote(f.Tag.Value)
		if err != nil {
			continue
		}
		if strings.Contains(tag, `tfschema:"`+field+`"`) || strings.Contains(tag, `tfschema:"`+field+`,`) {
			return model, f.Names[0].Name
		}
	}
	return model, ""
}
