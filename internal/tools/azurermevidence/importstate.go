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
	"go/ast"
	"go/token"
	"go/types"
	"reflect"
	"sort"
	"strings"
)

// tfAttr is one attribute of an azurerm schema, by full dotted path
// (blocks without an index: site_config.always_on).
type tfAttr struct {
	Path     string
	Optional bool
	Required bool
	Computed bool
	Default  string
	Pos      string
}

// isArgument reports whether the attribute is an input: it, or the block
// it sits in, can be set in configuration. Computed-only attributes are
// outputs and never reach a Pulumi state's inputs.
func (t tfAttr) isArgument() bool { return t.Optional || t.Required }

// tfSchema returns every attribute of the resource's schema, nested blocks
// included, by full path.
func (a *analyzer) tfSchema(decls []fnDecl, roots []string) map[string]tfAttr {
	out := map[string]tfAttr{}
	for _, fd := range decls {
		if !containsName(roots, declName(fd.decl)) {
			continue
		}
		var top *ast.CompositeLit
		var topFD fnDecl
		ast.Inspect(fd.decl, func(n ast.Node) bool {
			if top != nil {
				return false
			}
			switch x := n.(type) {
			case *ast.KeyValueExpr: // pluginsdk.Resource{Schema: ...}
				if id, ok := x.Key.(*ast.Ident); ok && id.Name == "Schema" {
					top, topFD = a.resolveMap(x.Value, fd)
				}
			case *ast.ReturnStmt: // Arguments() / Attributes() map[string]*Schema
				if len(x.Results) == 1 {
					if m, mfd := a.resolveMap(x.Results[0], fd); m != nil {
						top, topFD = m, mfd
					}
				}
			}
			return true
		})
		if top != nil {
			a.walkSchema(top, topFD, "", out, 0)
		}
	}
	return out
}

func containsName(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// resolveMap finds the map[string]*Schema literal an expression is,
// following calls into azurerm helpers.
func (a *analyzer) resolveMap(e ast.Expr, fd fnDecl) (*ast.CompositeLit, fnDecl) {
	if fd.pkg == nil { // vendored source, parsed without types
		if lit, ok := e.(*ast.CompositeLit); ok && stringKeyed(lit) {
			return lit, fd
		}
		return nil, fnDecl{}
	}
	info := fd.pkg.TypesInfo
	switch x := e.(type) {
	case *ast.CompositeLit:
		if isSchemaMap(info.TypeOf(x)) {
			return x, fd
		}
	case *ast.Ident: // s := map[string]*Schema{...}; return s
		for _, rhs := range localAssignments(x, fd) {
			if m, mfd := a.resolveMap(rhs, fd); m != nil {
				return m, mfd
			}
		}
	case *ast.CallExpr:
		callee, ok := a.callee(x, info)
		if !ok || callee.decl.Body == nil {
			return nil, fnDecl{}
		}
		var lit *ast.CompositeLit
		var litFD fnDecl
		ast.Inspect(callee.decl.Body, func(n ast.Node) bool {
			if lit != nil {
				return false
			}
			switch y := n.(type) {
			case *ast.ReturnStmt:
				if len(y.Results) == 1 {
					lit, litFD = a.resolveMap(y.Results[0], callee)
				}
			case *ast.CompositeLit:
				if isSchemaMap(callee.pkg.TypesInfo.TypeOf(y)) {
					lit, litFD = y, callee
				}
			}
			return lit == nil
		})
		return lit, litFD
	}
	return nil, fnDecl{}
}

func (a *analyzer) callee(call *ast.CallExpr, info *types.Info) (fnDecl, bool) {
	var id *ast.Ident
	switch f := call.Fun.(type) {
	case *ast.Ident:
		id = f
	case *ast.SelectorExpr:
		id = f.Sel
	}
	if id == nil {
		return fnDecl{}, false
	}
	fn, ok := info.Uses[id].(*types.Func)
	if !ok {
		return fnDecl{}, false
	}
	fd, ok := a.funcs[fn.Origin()]
	return fd, ok
}

func (a *analyzer) walkSchema(m *ast.CompositeLit, fd fnDecl, prefix string, out map[string]tfAttr, depth int) {
	if depth > 8 {
		return
	}
	for _, e := range m.Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := kv.Key.(*ast.BasicLit)
		if !ok || key.Kind != token.STRING {
			continue
		}
		path := strings.Trim(key.Value, `"`)
		if prefix != "" {
			path = prefix + "." + path
		}
		attr := tfAttr{Path: path, Pos: relPos(a.fset, kv.Pos())}
		body, bodyFD := a.schemaLitInfo(kv.Value, fd)
		if body != nil {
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
					attr.Optional = v == "true"
				case "Required":
					attr.Required = v == "true"
				case "Computed":
					attr.Computed = v == "true"
				case "Default":
					attr.Default = v
				case "Elem":
					if sub, subFD := a.elemSchema(bkv.Value, bodyFD); sub != nil {
						a.walkSchema(sub, subFD, path, out, depth+1)
					}
				}
			}
		}
		out[path] = attr
	}
}

// schemaLitInfo finds the &Schema{...} literal an entry's value is,
// following helper calls and local variables, with the function it is in.
func (a *analyzer) schemaLitInfo(e ast.Expr, fd fnDecl) (*ast.CompositeLit, fnDecl) {
	switch x := e.(type) {
	case *ast.UnaryExpr:
		return a.schemaLitInfo(x.X, fd)
	case *ast.CompositeLit:
		return x, fd
	case *ast.Ident:
		if fd.pkg == nil {
			return nil, fnDecl{}
		}
		for _, rhs := range localAssignments(x, fd) {
			if l, lfd := a.schemaLitInfo(rhs, fd); l != nil {
				return l, lfd
			}
		}
	case *ast.CallExpr:
		if fd.pkg == nil {
			return nil, fnDecl{}
		}
		callee, ok := a.callee(x, fd.pkg.TypesInfo)
		if !ok {
			// A helper outside azurerm, such as commonschema.Tags():
			// read its vendored source.
			callee, ok = a.vendorCallee(x, fd.pkg.TypesInfo)
		}
		if !ok || callee.decl.Body == nil {
			return nil, fnDecl{}
		}
		var lit *ast.CompositeLit
		var litFD fnDecl
		ast.Inspect(callee.decl.Body, func(n ast.Node) bool {
			if r, ok := n.(*ast.ReturnStmt); ok && len(r.Results) == 1 && lit == nil {
				lit, litFD = a.schemaLitInfo(r.Results[0], callee)
			}
			return lit == nil
		})
		return lit, litFD
	}
	return nil, fnDecl{}
}

func (a *analyzer) vendorCallee(call *ast.CallExpr, info *types.Info) (fnDecl, bool) {
	var id *ast.Ident
	switch f := call.Fun.(type) {
	case *ast.Ident:
		id = f
	case *ast.SelectorExpr:
		id = f.Sel
	}
	if id == nil {
		return fnDecl{}, false
	}
	fn, ok := info.Uses[id].(*types.Func)
	if !ok {
		return fnDecl{}, false
	}
	d := a.vendorDecl(fn)
	return fnDecl{decl: d}, d != nil
}

func stringKeyed(lit *ast.CompositeLit) bool {
	if len(lit.Elts) == 0 {
		return false
	}
	for _, e := range lit.Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			return false
		}
		if b, ok := kv.Key.(*ast.BasicLit); !ok || b.Kind != token.STRING {
			return false
		}
	}
	return true
}

// elemSchema finds the Schema map of an Elem: &pluginsdk.Resource{Schema: ...}.
func (a *analyzer) elemSchema(e ast.Expr, fd fnDecl) (*ast.CompositeLit, fnDecl) {
	if u, ok := e.(*ast.UnaryExpr); ok {
		e = u.X
	}
	lit, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil, fnDecl{}
	}
	for _, el := range lit.Elts {
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			if id, ok := kv.Key.(*ast.Ident); ok && id.Name == "Schema" {
				return a.resolveMap(kv.Value, fd)
			}
		}
	}
	return nil, fnDecl{}
}

// readSet is an attribute Read writes into state, with the go-azure-sdk
// model fields its value comes from.
type readSet struct {
	Fields map[string]bool // fieldKeys
	Pos    string
}

// readSets finds every attribute Read writes and links each to the SDK
// fields its value is built from.
//
//   - untyped: d.Set("x", expr), and map[string]interface{}{"y": expr}
//     literals in the functions expr calls, which become x.y;
//   - typed: assignments to, and literals of, structs with tfschema tags,
//     placed by the tag paths from the resource's model type.
func (a *analyzer) readSets(decls []fnDecl, typedRoot *types.Named) map[string]*readSet {
	out := map[string]*readSet{}
	add := func(path string, pos token.Pos, fields map[string]bool) {
		rs, ok := out[path]
		if !ok {
			rs = &readSet{Fields: map[string]bool{}, Pos: relPos(a.fset, pos)}
			out[path] = rs
		}
		for f := range fields {
			rs.Fields[f] = true
		}
	}
	var prefixes map[*types.Named][]string
	if typedRoot != nil {
		prefixes = tfschemaPrefixes(typedRoot)
	}
	for _, fd := range decls {
		info := fd.pkg.TypesInfo
		ast.Inspect(fd.decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CallExpr:
				s, ok := x.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				switch {
				case s.Sel.Name == "Set" && len(x.Args) == 2:
					recv := namedOf(info.TypeOf(s.X))
					if recv == nil || recv.Obj().Name() != "ResourceData" {
						return true
					}
					lit, ok := x.Args[0].(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						return true
					}
					a.linkValue(strings.Trim(lit.Value, `"`), x.Args[1], fd, add, 0, newSeen())
				case s.Sel.Name == "FlattenAndSet" && len(x.Args) == 2:
					// tags.FlattenAndSet(d, model.Tags)
					a.linkValue("tags", x.Args[1], fd, add, 0, newSeen())
				}
			case *ast.AssignStmt:
				if prefixes == nil || len(x.Lhs) != len(x.Rhs) {
					return true
				}
				for i, l := range x.Lhs {
					sel, ok := l.(*ast.SelectorExpr)
					if !ok {
						continue
					}
					owner := namedOf(info.TypeOf(sel.X))
					for _, path := range tfPaths(prefixes, owner, sel.Sel.Name) {
						a.linkValue(path, x.Rhs[i], fd, add, 1, newSeen())
					}
				}
			case *ast.CompositeLit:
				if prefixes == nil {
					return true
				}
				owner := namedOf(info.TypeOf(x))
				if _, ok := prefixes[owner]; !ok {
					return true
				}
				for _, e := range x.Elts {
					kv, ok := e.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					if id, ok := kv.Key.(*ast.Ident); ok {
						for _, path := range tfPaths(prefixes, owner, id.Name) {
							a.linkValue(path, kv.Value, fd, add, 1, newSeen())
						}
					}
				}
			}
			return true
		})
	}
	return out
}

// tfschemaPrefixes maps each struct reachable from a typed resource's
// model to the attribute paths it sits at.
func tfschemaPrefixes(root *types.Named) map[*types.Named][]string {
	out := map[*types.Named][]string{}
	var walk func(n *types.Named, prefix string, depth int)
	walk = func(n *types.Named, prefix string, depth int) {
		if depth > 8 || containsName(out[n], prefix) {
			return
		}
		out[n] = append(out[n], prefix)
		st, ok := n.Underlying().(*types.Struct)
		if !ok {
			return
		}
		for i := 0; i < st.NumFields(); i++ {
			tag := reflect.StructTag(st.Tag(i)).Get("tfschema")
			if tag == "" {
				continue
			}
			t := st.Field(i).Type()
			if sl, ok := t.(*types.Slice); ok {
				t = sl.Elem()
			}
			if child := namedOf(t); child != nil {
				if _, ok := child.Underlying().(*types.Struct); ok {
					walk(child, join(prefix, tag), depth+1)
				}
			}
		}
	}
	walk(root, "", 0)
	return out
}

func tfPaths(prefixes map[*types.Named][]string, owner *types.Named, field string) []string {
	ps, ok := prefixes[owner]
	if !ok {
		return nil
	}
	st, ok := owner.Underlying().(*types.Struct)
	if !ok {
		return nil
	}
	var tag string
	for i := 0; i < st.NumFields(); i++ {
		if st.Field(i).Name() == field {
			tag = reflect.StructTag(st.Tag(i)).Get("tfschema")
		}
	}
	if tag == "" {
		return nil
	}
	var out []string
	for _, p := range ps {
		out = append(out, join(p, tag))
	}
	return out
}

func join(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

type seenSet struct {
	fns  map[*ast.FuncDecl]bool
	vars map[types.Object]bool
}

func newSeen() *seenSet {
	return &seenSet{fns: map[*ast.FuncDecl]bool{}, vars: map[types.Object]bool{}}
}

// linkValue records path as set, linked to the SDK fields expr selects.
// It follows local variables to their assignments, and, for untyped
// resources (depth 0), map literals in expr or in azurerm functions expr
// calls, which set nested attributes.
func (a *analyzer) linkValue(path string, expr ast.Expr, fd fnDecl, add func(string, token.Pos, map[string]bool), typed int, seen *seenSet) {
	fields := map[string]bool{}
	a.sdkFields(expr, fd, fields, 0)
	add(path, expr.Pos(), fields)
	if typed == 1 {
		return // nested typed attributes are found by their own struct
	}
	ast.Inspect(expr, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CompositeLit:
			if isMapLit(x, fd) {
				a.mapKeys(path, x, fd, add, seen)
				return false // its keys are nested attributes
			}
		case *ast.CallExpr:
			callee, ok := a.callee(x, fd.pkg.TypesInfo)
			if !ok || seen.fns[callee.decl] || callee.decl.Body == nil {
				return true
			}
			seen.fns[callee.decl] = true
			a.indexMapKeys(path, callee, add, seen)
			ast.Inspect(callee.decl.Body, func(m ast.Node) bool {
				if lit, ok := m.(*ast.CompositeLit); ok && isMapLit(lit, callee) {
					a.mapKeys(path, lit, callee, add, seen)
					return false
				}
				return true
			})
		case *ast.Ident:
			obj := fd.pkg.TypesInfo.Uses[x]
			if obj == nil || seen.vars[obj] {
				return true
			}
			seen.vars[obj] = true
			for _, rhs := range localAssignments(x, fd) {
				a.linkValue(path, rhs, fd, func(p string, _ token.Pos, f map[string]bool) {
					if p != path {
						add(p, rhs.Pos(), f)
					}
				}, typed, seen)
			}
		}
		return true
	})
}

func isMapLit(lit *ast.CompositeLit, fd fnDecl) bool {
	t := fd.pkg.TypesInfo.TypeOf(lit)
	if t == nil {
		return false
	}
	m, ok := t.Underlying().(*types.Map)
	if !ok {
		return false
	}
	b, ok := m.Key().Underlying().(*types.Basic)
	return ok && b.Kind() == types.String && len(lit.Elts) > 0
}

func (a *analyzer) mapKeys(path string, lit *ast.CompositeLit, fd fnDecl, add func(string, token.Pos, map[string]bool), seen *seenSet) {
	t := fd.pkg.TypesInfo.TypeOf(lit)
	if t == nil {
		return
	}
	if _, ok := t.Underlying().(*types.Map); !ok {
		return
	}
	for _, e := range lit.Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := kv.Key.(*ast.BasicLit)
		if !ok || key.Kind != token.STRING {
			continue
		}
		a.linkValue(path+"."+strings.Trim(key.Value, `"`), kv.Value, fd, add, 0, seen)
	}
}

// sdkFields collects the SDK model fields expr selects, following local
// variables to their assignments.
func (a *analyzer) sdkFields(expr ast.Expr, fd fnDecl, out map[string]bool, depth int) {
	if depth > 4 {
		return
	}
	info := fd.pkg.TypesInfo
	ast.Inspect(expr, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			if sel := info.Selections[x]; sel != nil && sel.Kind() == types.FieldVal && len(sel.Index()) == 1 {
				if owner := namedOf(sel.Recv()); isSDK(owner) {
					out[fieldKey(owner, x.Sel.Name)] = true
				}
			}
		case *ast.Ident:
			if azurermStruct(info.TypeOf(x)) {
				// state.X = f(state.Y): following state would link every
				// field of the model.
				return true
			}
			for _, rhs := range localAssignments(x, fd) {
				a.sdkFields(rhs, fd, out, depth+1)
			}
		}
		return true
	})
}

// localAssignments returns the expressions a local variable is assigned
// from in its function: v := e, v = e, var v = e, and range v over e.
func localAssignments(id *ast.Ident, fd fnDecl) []ast.Expr {
	if fd.decl == nil {
		return nil
	}
	obj, ok := fd.pkg.TypesInfo.Uses[id].(*types.Var)
	if !ok || obj.IsField() || obj.Parent() == nil || obj.Parent() == obj.Pkg().Scope() {
		return nil
	}
	var out []ast.Expr
	ast.Inspect(fd.decl, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			for i, l := range x.Lhs {
				lid, ok := l.(*ast.Ident)
				if !ok || i >= len(x.Rhs) && len(x.Rhs) != 1 {
					continue
				}
				o := fd.pkg.TypesInfo.Defs[lid]
				if o == nil {
					o = fd.pkg.TypesInfo.Uses[lid]
				}
				if o == obj {
					if len(x.Rhs) == len(x.Lhs) {
						out = append(out, x.Rhs[i])
					} else {
						out = append(out, x.Rhs[0])
					}
				}
			}
		case *ast.RangeStmt:
			for _, l := range []ast.Expr{x.Key, x.Value} {
				if lid, ok := l.(*ast.Ident); ok && fd.pkg.TypesInfo.Defs[lid] == obj {
					out = append(out, x.X)
				}
			}
		case *ast.ValueSpec:
			for i, n := range x.Names {
				if fd.pkg.TypesInfo.Defs[n] == obj && i < len(x.Values) {
					out = append(out, x.Values[i])
				}
			}
		}
		return true
	})
	return out
}

// deepest keeps only paths that no other path in the set extends: a value
// read through props.SiteConfig.AlwaysOn is linked to alwayson, not to
// siteconfig.
func deepest(paths map[string]bool) []string {
	var out []string
	for p := range paths {
		extended := false
		for q := range paths {
			if q != p && strings.HasPrefix(q, p+".") {
				extended = true
				break
			}
		}
		if !extended {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// azurermStruct reports whether t is (a pointer to, or slice of) a struct
// declared in azurerm itself, such as a typed resource's model.
func azurermStruct(t types.Type) bool {
	if sl, ok := t.(*types.Slice); ok {
		t = sl.Elem()
	}
	n := namedOf(t)
	if n == nil || n.Obj().Pkg() == nil || !strings.Contains(n.Obj().Pkg().Path(), "terraform-provider-azurerm/") {
		return false
	}
	_, ok := n.Underlying().(*types.Struct)
	return ok
}

// indexMapKeys handles maps a flatten function builds by index:
//
//	ret := make(map[string]interface{})
//	ret["name"] = *v
//	inner := make(map[string]interface{})
//	inner["actions"] = *props.Actions
//	ret["service_delegation"] = []interface{}{inner}
//
// A map that feeds another map's key sits under that key; the rest sit
// at path.
func (a *analyzer) indexMapKeys(path string, fd fnDecl, add func(string, token.Pos, map[string]bool), seen *seenSet) {
	info := fd.pkg.TypesInfo
	type entry struct {
		key   string
		value ast.Expr
	}
	entries := map[types.Object][]entry{}
	flows := map[types.Object]map[types.Object]bool{} // x flows into y
	ast.Inspect(fd.decl.Body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for i, l := range as.Lhs {
			if i >= len(as.Rhs) {
				break
			}
			switch lhs := l.(type) {
			case *ast.IndexExpr:
				id, ok := lhs.X.(*ast.Ident)
				key, kok := lhs.Index.(*ast.BasicLit)
				if !ok || !kok || key.Kind != token.STRING {
					continue
				}
				obj := info.Uses[id]
				if obj == nil {
					continue
				}
				if _, isMap := obj.Type().Underlying().(*types.Map); !isMap {
					continue
				}
				entries[obj] = append(entries[obj], entry{strings.Trim(key.Value, `"`), as.Rhs[i]})
			case *ast.Ident:
				y := info.Defs[lhs]
				if y == nil {
					y = info.Uses[lhs]
				}
				if y == nil {
					continue
				}
				ast.Inspect(as.Rhs[i], func(m ast.Node) bool {
					if id, ok := m.(*ast.Ident); ok {
						if x := info.Uses[id]; x != nil && x != y {
							if flows[x] == nil {
								flows[x] = map[types.Object]bool{}
							}
							flows[x][y] = true
						}
					}
					return true
				})
			}
		}
		return true
	})
	if len(entries) == 0 {
		return
	}
	reaches := func(x types.Object) map[types.Object]bool {
		out := map[types.Object]bool{x: true}
		queue := []types.Object{x}
		for len(queue) > 0 {
			c := queue[0]
			queue = queue[1:]
			for y := range flows[c] {
				if !out[y] {
					out[y] = true
					queue = append(queue, y)
				}
			}
		}
		return out
	}
	// parent[v] = (w, key) when v feeds w[key].
	type slot struct {
		owner types.Object
		key   string
	}
	parent := map[types.Object]slot{}
	for v := range entries {
		r := reaches(v)
		for w, es := range entries {
			if w == v {
				continue
			}
			for _, e := range es {
				ast.Inspect(e.value, func(m ast.Node) bool {
					if id, ok := m.(*ast.Ident); ok && r[info.Uses[id]] {
						parent[v] = slot{w, e.key}
					}
					return true
				})
			}
		}
	}
	var pathOf func(v types.Object, depth int) string
	pathOf = func(v types.Object, depth int) string {
		p, ok := parent[v]
		if !ok || depth > 6 {
			return path
		}
		return pathOf(p.owner, depth+1) + "." + p.key
	}
	for v, es := range entries {
		base := pathOf(v, 0)
		for _, e := range es {
			a.linkValue(base+"."+e.key, e.value, fd, add, 0, seen)
		}
	}
}
