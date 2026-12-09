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
	"go/printer"
	"go/token"
	"go/types"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

const sdkMarker = "go-azure-sdk/resource-manager/"

// fnDecl is a function declaration in a loaded azurerm package.
type fnDecl struct {
	decl *ast.FuncDecl
	pkg  *packages.Package
}

type analyzer struct {
	checkout string
	fset     *token.FileSet
	pkgs     []*packages.Package
	funcs    map[*types.Func]fnDecl
	byName   map[string]fnDecl // "<pkg rel>:<name>" or "<pkg rel>:<Recv>.<Method>"
	sdkPkgs  map[string]*types.Package
	parsed   map[string]*ast.File
}

func load(checkout string, rels ...string) (*analyzer, error) {
	fset := token.NewFileSet()
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedSyntax | packages.NeedTypes |
			packages.NeedTypesInfo | packages.NeedFiles | packages.NeedImports,
		Dir:        checkout,
		Fset:       fset,
		BuildFlags: []string{"-mod=vendor"},
	}
	var patterns []string
	for _, r := range rels {
		patterns = append(patterns, "./"+r+"/...")
	}
	pkgs, err := packages.Load(cfg, patterns...)
	if err != nil {
		return nil, err
	}
	a := &analyzer{
		checkout: checkout, fset: fset, pkgs: pkgs,
		funcs: map[*types.Func]fnDecl{}, byName: map[string]fnDecl{},
		sdkPkgs: map[string]*types.Package{}, parsed: map[string]*ast.File{},
	}
	for _, p := range pkgs {
		if len(p.Errors) > 0 {
			return nil, fmt.Errorf("%s: %v", p.PkgPath, p.Errors[0])
		}
		rel := strings.TrimPrefix(p.PkgPath, "github.com/hashicorp/terraform-provider-azurerm/")
		for _, f := range p.Syntax {
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok {
					continue
				}
				obj, _ := p.TypesInfo.Defs[fd.Name].(*types.Func)
				if obj == nil {
					continue
				}
				a.funcs[obj] = fnDecl{fd, p}
				a.byName[rel+":"+declName(fd)] = fnDecl{fd, p}
			}
		}
		collectSDK(p.Types, a.sdkPkgs, map[*types.Package]bool{})
	}
	return a, nil
}

func collectSDK(p *types.Package, out map[string]*types.Package, seen map[*types.Package]bool) {
	if seen[p] {
		return
	}
	seen[p] = true
	if i := strings.Index(p.Path(), sdkMarker); i >= 0 {
		out[p.Path()[i+len(sdkMarker):]] = p
	}
	for _, imp := range p.Imports() {
		collectSDK(imp, out, seen)
	}
}

func declName(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return fd.Name.Name
	}
	t := fd.Recv.List[0].Type
	if s, ok := t.(*ast.StarExpr); ok {
		t = s.X
	}
	if id, ok := t.(*ast.Ident); ok {
		return id.Name + "." + fd.Name.Name
	}
	return fd.Name.Name
}

// closure returns the roots and every azurerm function they reach.
func (a *analyzer) closure(pkg string, roots []string) ([]fnDecl, error) {
	var out []fnDecl
	seen := map[*ast.FuncDecl]bool{}
	var queue []fnDecl
	for _, r := range roots {
		fd, ok := a.byName[pkg+":"+r]
		if !ok {
			return nil, fmt.Errorf("root %s not found in %s", r, pkg)
		}
		queue = append(queue, fd)
	}
	for len(queue) > 0 {
		fd := queue[0]
		queue = queue[1:]
		if seen[fd.decl] {
			continue
		}
		seen[fd.decl] = true
		out = append(out, fd)
		ast.Inspect(fd.decl, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			fn, ok := fd.pkg.TypesInfo.Uses[id].(*types.Func)
			if !ok {
				return true
			}
			if next, ok := a.funcs[fn.Origin()]; ok && !seen[next.decl] {
				queue = append(queue, next)
			}
			return true
		})
	}
	return out, nil
}

// fieldKey identifies a struct field of a go-azure-sdk model.
func fieldKey(owner *types.Named, field string) string {
	return owner.Obj().Pkg().Path() + "." + owner.Obj().Name() + "." + field
}

func namedOf(t types.Type) *types.Named {
	for {
		switch u := t.(type) {
		case *types.Pointer:
			t = u.Elem()
		case *types.Named:
			return u
		case *types.Alias:
			t = types.Unalias(u)
		default:
			return nil
		}
	}
}

func isSDK(n *types.Named) bool {
	return n != nil && n.Obj().Pkg() != nil && strings.Contains(n.Obj().Pkg().Path(), sdkMarker)
}

// fieldUses returns the SDK model fields the code selects (x.F) or sets in
// a composite literal (T{F: ...}), as fieldKeys with the first position.
func fieldUses(decls []fnDecl, fset *token.FileSet) map[string]string {
	out := map[string]string{}
	add := func(k string, pos token.Pos) {
		if _, ok := out[k]; !ok {
			out[k] = relPos(fset, pos)
		}
	}
	for _, fd := range decls {
		info := fd.pkg.TypesInfo
		ast.Inspect(fd.decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				sel := info.Selections[x]
				if sel == nil || sel.Kind() != types.FieldVal || len(sel.Index()) != 1 {
					return true
				}
				if owner := namedOf(sel.Recv()); isSDK(owner) {
					add(fieldKey(owner, x.Sel.Name), x.Pos())
				}
			case *ast.CompositeLit:
				owner := namedOf(info.TypeOf(x))
				if !isSDK(owner) {
					return true
				}
				if _, ok := owner.Underlying().(*types.Struct); !ok {
					return true
				}
				for _, e := range x.Elts {
					if kv, ok := e.(*ast.KeyValueExpr); ok {
						if id, ok := kv.Key.(*ast.Ident); ok {
							add(fieldKey(owner, id.Name), id.Pos())
						}
					}
				}
			}
			return true
		})
	}
	return out
}

func relPos(fset *token.FileSet, pos token.Pos) string {
	p := fset.Position(pos)
	f := p.Filename
	for _, marker := range []string{"/internal/services/", "/vendor/"} {
		if i := strings.Index(f, marker); i >= 0 {
			f = f[i+1:]
			break
		}
	}
	return fmt.Sprintf("%s:%d", f, p.Line)
}

// modelPaths maps every field reachable from root to the normalised
// azure-native wire paths it sits at (prefix + JSON tags, [] for arrays).
func modelPaths(root *types.Named, prefix string) map[string][]string {
	out := map[string][]string{}
	var walk func(n *types.Named, path string, depth int, stack map[*types.Named]bool)
	walk = func(n *types.Named, path string, depth int, stack map[*types.Named]bool) {
		st, ok := n.Underlying().(*types.Struct)
		if !ok || depth > 10 || stack[n] {
			return
		}
		stack[n] = true
		defer delete(stack, n)
		for i := 0; i < st.NumFields(); i++ {
			f := st.Field(i)
			tag := reflect.StructTag(st.Tag(i)).Get("json")
			name := strings.Split(tag, ",")[0]
			if name == "" || name == "-" {
				continue
			}
			p := name
			if path != "" {
				p = path + "." + name
			}
			t := f.Type()
			for {
				if ptr, ok := t.(*types.Pointer); ok {
					t = ptr.Elem()
					continue
				}
				if sl, ok := t.(*types.Slice); ok {
					t = sl.Elem()
					p += "[]"
					continue
				}
				break
			}
			k := fieldKey(n, f.Name())
			if np := normWire(p); np != "" { // a "properties" wrapper alone
				out[k] = append(out[k], np)
			}
			if m, ok := t.Underlying().(*types.Map); ok {
				t = m.Elem()
			}
			if child := namedOf(t); isSDK(child) {
				walk(child, p, depth+1, stack)
			}
		}
	}
	walk(root, prefix, 0, map[*types.Named]bool{})
	return out
}

func (a *analyzer) sdkType(ref string) (*types.Named, error) {
	i := strings.LastIndex(ref, ".")
	p, ok := a.sdkPkgs[ref[:i]]
	if !ok {
		return nil, fmt.Errorf("go-azure-sdk package %s not imported", ref[:i])
	}
	obj := p.Scope().Lookup(ref[i+1:])
	if obj == nil {
		return nil, fmt.Errorf("%s not found", ref)
	}
	return obj.Type().(*types.Named), nil
}

// vendorDecl parses the source of a function that came from export data.
func (a *analyzer) vendorDecl(fn *types.Func) *ast.FuncDecl {
	pos := a.fset.Position(fn.Pos())
	if pos.Filename == "" {
		return nil
	}
	dir := filepath.Dir(pos.Filename)
	recv := ""
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
		if n := namedOf(sig.Recv().Type()); n != nil {
			recv = n.Obj().Name()
		}
	}
	want := fn.Name()
	if recv != "" {
		want = recv + "." + want
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	for _, path := range files {
		f, ok := a.parsed[path]
		if !ok {
			var err error
			f, err = parser.ParseFile(a.fset, path, nil, 0)
			if err != nil {
				continue
			}
			a.parsed[path] = f
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && declName(fd) == want {
				return fd
			}
		}
	}
	return nil
}

// httpVerb finds the HTTP method a go-azure-sdk client method sends,
// following calls to the same client's other methods (FooThenPoll → Foo).
func (a *analyzer) httpVerb(fn *types.Func, depth int) string {
	fd := a.vendorDecl(fn)
	if fd == nil || depth > 3 {
		return "?"
	}
	verb := ""
	var calls []string
	ast.Inspect(fd, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok && id.Name == "http" && strings.HasPrefix(x.Sel.Name, "Method") && verb == "" {
				verb = strings.ToUpper(strings.TrimPrefix(x.Sel.Name, "Method"))
			}
		case *ast.CallExpr:
			if s, ok := x.Fun.(*ast.SelectorExpr); ok {
				if id, ok := s.X.(*ast.Ident); ok && id.Name == "c" {
					calls = append(calls, s.Sel.Name)
				}
			}
		}
		return true
	})
	if verb != "" {
		return verb
	}
	sig := fn.Type().(*types.Signature)
	if sig.Recv() == nil {
		return "?"
	}
	ms := types.NewMethodSet(sig.Recv().Type())
	for _, c := range calls {
		if sel := ms.Lookup(fn.Pkg(), c); sel != nil {
			if v := a.httpVerb(sel.Obj().(*types.Func), depth+1); v != "?" {
				return v
			}
		}
	}
	return "?"
}

// sdkCall is one call to a go-azure-sdk client method.
type sdkCall struct {
	Client string `json:"client"`
	Method string `json:"method"`
	Verb   string `json:"verb"`
	Pos    string `json:"pos"`
}

func (a *analyzer) sdkCalls(decls []fnDecl) []sdkCall {
	var out []sdkCall
	seen := map[string]bool{}
	for _, fd := range decls {
		info := fd.pkg.TypesInfo
		ast.Inspect(fd.decl, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			s, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			fn, ok := info.Uses[s.Sel].(*types.Func)
			if !ok {
				return true
			}
			sig := fn.Type().(*types.Signature)
			if sig.Recv() == nil {
				return true
			}
			recv := namedOf(sig.Recv().Type())
			if !isSDK(recv) || !strings.HasSuffix(recv.Obj().Name(), "Client") {
				return true
			}
			pkgPath := recv.Obj().Pkg().Path()
			c := sdkCall{
				Client: pkgPath[strings.Index(pkgPath, sdkMarker)+len(sdkMarker):] + "." + recv.Obj().Name(),
				Method: fn.Name(), Verb: a.httpVerb(fn, 0), Pos: relPos(a.fset, call.Pos()),
			}
			k := c.Client + c.Method
			if !seen[k] {
				seen[k] = true
				out = append(out, c)
			}
			return true
		})
	}
	return out
}

// modelReuse finds where code takes a GET response's model, or its
// properties, as a whole value: `*existing.Model`, `existing.Model`,
// `*existing.Model.Properties`, outside a nil check. Responses must come
// from one of the own packages (relative to the SDK root).
func (a *analyzer) modelReuse(decls []fnDecl, own []string) []string {
	var out []string
	for _, fd := range decls {
		info := fd.pkg.TypesInfo
		var stack []ast.Node
		ast.Inspect(fd.decl, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			defer func() { stack = append(stack, n) }()
			sel, ok := n.(*ast.SelectorExpr)
			if !ok || (sel.Sel.Name != "Model" && sel.Sel.Name != "Properties") {
				return true
			}
			// The whole value must be assigned or passed on, possibly
			// dereferenced: model := *existing.Model, or
			// client.CreateOrUpdate(ctx, id, *existing.Model).
			i := len(stack) - 1
			if _, ok := stack[i].(*ast.StarExpr); ok {
				i--
			}
			switch stack[i].(type) {
			case *ast.AssignStmt, *ast.CallExpr, *ast.KeyValueExpr:
			default:
				return true
			}
			root := sel
			if sel.Sel.Name == "Properties" {
				inner, ok := sel.X.(*ast.SelectorExpr)
				if !ok || inner.Sel.Name != "Model" {
					return true
				}
				root = inner
			}
			resp := namedOf(info.TypeOf(root.X))
			if !isSDK(resp) || !strings.HasSuffix(resp.Obj().Name(), "OperationResponse") {
				return true
			}
			if !strings.HasPrefix(resp.Obj().Name(), "Get") {
				return true
			}
			for _, p := range own {
				if strings.HasSuffix(resp.Obj().Pkg().Path(), "/"+p) {
					out = append(out, a.src(sel)+" @ "+relPos(a.fset, sel.Pos()))
				}
			}
			return true
		})
	}
	return out
}

// idTemplates returns the ARM path templates of the resource IDs the code
// parses (Parse<X>ID / Parse<X>IDInsensitively), read from each ID type's
// ID() format string.
func (a *analyzer) idTemplates(decls []fnDecl) map[string]string {
	out := map[string]string{}
	for _, fd := range decls {
		info := fd.pkg.TypesInfo
		ast.Inspect(fd.decl, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			var id *ast.Ident
			switch f := call.Fun.(type) {
			case *ast.SelectorExpr:
				id = f.Sel
			case *ast.Ident:
				id = f
			}
			if id == nil || !strings.HasPrefix(id.Name, "Parse") || !strings.Contains(id.Name, "ID") {
				return true
			}
			fn, ok := info.Uses[id].(*types.Func)
			if !ok {
				return true
			}
			res := fn.Type().(*types.Signature).Results()
			if res.Len() == 0 {
				return true
			}
			idt := namedOf(res.At(0).Type())
			if idt == nil {
				return true
			}
			ms := types.NewMethodSet(types.NewPointer(idt))
			sel := ms.Lookup(nil, "ID")
			if sel == nil {
				return true
			}
			if tmpl := a.formatString(sel.Obj().(*types.Func)); tmpl != "" {
				out[idt.Obj().Pkg().Name()+"."+idt.Obj().Name()] = tmpl
			}
			return true
		})
	}
	return out
}

func (a *analyzer) formatString(fn *types.Func) string {
	fd := a.vendorDecl(fn)
	if fd == nil {
		return ""
	}
	found := ""
	ast.Inspect(fd, func(n ast.Node) bool {
		if bl, ok := n.(*ast.BasicLit); ok && bl.Kind == token.STRING && strings.Contains(bl.Value, "/") && found == "" {
			found = strings.Trim(bl.Value, "\"`")
		}
		return true
	})
	return found
}

// schemaAttr is what an azurerm schema says about one attribute.
type schemaAttr struct {
	Name             string `json:"name"`
	Optional         bool   `json:"optional,omitempty"`
	Computed         bool   `json:"computed,omitempty"`
	ForceNew         bool   `json:"forceNew,omitempty"`
	Default          string `json:"default,omitempty"`
	DiffSuppressFunc string `json:"diffSuppressFunc,omitempty"`
	Pos              string `json:"pos"`
}

func (a *analyzer) schemaAttrs(decls []fnDecl) []schemaAttr {
	var out []schemaAttr
	for _, fd := range decls {
		info := fd.pkg.TypesInfo
		ast.Inspect(fd.decl, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok || !isSchemaMap(info.TypeOf(lit)) {
				return true
			}
			for _, e := range lit.Elts {
				kv, ok := e.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				key, ok := kv.Key.(*ast.BasicLit)
				if !ok {
					continue
				}
				s := schemaAttr{Name: strings.Trim(key.Value, "\""), Pos: relPos(a.fset, kv.Pos())}
				if body := a.schemaLit(kv.Value, info); body != nil {
					for _, be := range body.Elts {
						bkv, ok := be.(*ast.KeyValueExpr)
						if !ok {
							continue
						}
						k, _ := bkv.Key.(*ast.Ident)
						if k == nil {
							continue
						}
						v := a.src(bkv.Value)
						switch k.Name {
						case "Optional":
							s.Optional = v == "true"
						case "Computed":
							s.Computed = v == "true"
						case "ForceNew":
							s.ForceNew = v == "true"
						case "Default":
							s.Default = v
						case "DiffSuppressFunc":
							s.DiffSuppressFunc = v
						}
					}
				}
				out = append(out, s)
			}
			return true
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func isSchemaMap(t types.Type) bool {
	m, ok := t.(*types.Map)
	if !ok {
		if t == nil {
			return false
		}
		m, ok = t.Underlying().(*types.Map)
		if !ok {
			return false
		}
	}
	n := namedOf(m.Elem())
	return n != nil && n.Obj().Name() == "Schema"
}

// schemaLit finds the &Schema{...} literal an entry's value is, following
// one call to a helper that returns one.
func (a *analyzer) schemaLit(e ast.Expr, info *types.Info) *ast.CompositeLit {
	switch x := e.(type) {
	case *ast.UnaryExpr:
		return a.schemaLit(x.X, info)
	case *ast.CompositeLit:
		return x
	case *ast.CallExpr:
		var id *ast.Ident
		switch f := x.Fun.(type) {
		case *ast.Ident:
			id = f
		case *ast.SelectorExpr:
			id = f.Sel
		}
		if id == nil {
			return nil
		}
		fn, ok := info.Uses[id].(*types.Func)
		if !ok {
			return nil
		}
		fd, ok := a.funcs[fn.Origin()]
		if !ok || fd.decl.Body == nil {
			return nil
		}
		var lit *ast.CompositeLit
		ast.Inspect(fd.decl.Body, func(n ast.Node) bool {
			if r, ok := n.(*ast.ReturnStmt); ok && len(r.Results) == 1 && lit == nil {
				lit = a.schemaLit(r.Results[0], fd.pkg.TypesInfo)
			}
			return lit == nil
		})
		return lit
	}
	return nil
}

func (a *analyzer) src(e ast.Expr) string {
	var b strings.Builder
	_ = printer.Fprint(&b, a.fset, e)
	s := b.String()
	if len(s) > 80 {
		s = s[:77] + "..."
	}
	return s
}
