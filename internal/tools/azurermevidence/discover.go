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
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/azurenative"
)

// idType is a resource ID type in go-azure-sdk or go-azure-helpers.
type idType struct {
	ImportPath string // e.g. github.com/hashicorp/go-azure-sdk/resource-manager/network/2025-01-01/subnets
	Name       string // e.g. SubnetId
	Template   string // ID() format string
}

func (t idType) pkgName() string { return t.ImportPath[strings.LastIndex(t.ImportPath, "/")+1:] }
func (t idType) base() string    { return strings.TrimSuffix(t.Name, "Id") }

var idFuncRE = regexp.MustCompile(`func \(id (\w+)\) ID\(\) string \{\s*fmtString := "([^"]+)"`)

// indexIDTypes reads every ID type's ARM template from the vendored SDKs,
// keyed by normalised template.
func indexIDTypes(checkout string) (map[string][]idType, error) {
	out := map[string][]idType{}
	var aliases [][3]string // package, alias, target
	vendor := filepath.Join(checkout, "vendor")
	for _, root := range []string{
		"github.com/hashicorp/go-azure-sdk/resource-manager",
		"github.com/hashicorp/go-azure-helpers/resourcemanager/commonids",
	} {
		err := filepath.WalkDir(filepath.Join(vendor, root), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(vendor, filepath.Dir(path))
			for _, m := range idFuncRE.FindAllSubmatch(b, -1) {
				t := idType{ImportPath: filepath.ToSlash(rel), Name: string(m[1]), Template: string(m[2])}
				k := normTemplate(t.Template)
				out[k] = append(out[k], t)
			}
			for _, m := range idAliasRE.FindAllSubmatch(b, -1) {
				aliases = append(aliases, [3]string{filepath.ToSlash(rel), string(m[1]), string(m[2])})
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	// type FunctionAppId = AppServiceId: the alias has its target's template.
	for _, al := range aliases {
		for k, ts := range out {
			for _, t := range ts {
				if t.ImportPath == al[0] && t.Name == al[2] {
					out[k] = append(out[k], idType{ImportPath: al[0], Name: al[1], Template: t.Template})
				}
			}
		}
	}
	return out, nil
}

var idAliasRE = regexp.MustCompile(`type (\w+Id) = (\w+Id)\b`)

// idRef is a reference to an ID type in an importer or IDValidationFunc:
// pkg.ParseFooID, pkg.ValidateFooID, &pkg.FooId{}.
var idRefRE = regexp.MustCompile(`(\w+)\.(?:(?:Parse|Validate)(\w+?)ID(?:Insensitively)?\b|(\w+)Id\{\})`)

// primaryRef is a resource declaration whose import ID is an ID type.
type primaryRef struct {
	File string
	// Func is the untyped resource constructor (resourceSubnet), or the
	// typed resource type (WindowsWebAppResource).
	Func  string
	Typed bool
	Pkg   string // the ID type's package name as written
	Base  string
}

var (
	ctorRE       = regexp.MustCompile(`func (\w+)\(\) \*pluginsdk\.Resource \{`)
	nextKeyRE    = regexp.MustCompile(`\n\t\t\w+:`)
	idValidateRE = regexp.MustCompile(`func \((?:\w+ )?(\w+)\) IDValidationFunc\(\) pluginsdk\.SchemaValidateFunc \{\s*return ([^\n]+)`)
)

// findPrimaries scans azurerm resource files for the ID types their
// importers validate.
func findPrimaries(checkout string) ([]primaryRef, error) {
	var out []primaryRef
	err := filepath.WalkDir(filepath.Join(checkout, "internal", "services"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, "_resource.go") {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(checkout, path)
		add := func(fn string, typed bool, text string) {
			for _, m := range idRefRE.FindAllStringSubmatch(text, -1) {
				base := m[2]
				if base == "" {
					base = m[3]
				}
				out = append(out, primaryRef{File: filepath.ToSlash(rel), Func: fn, Typed: typed, Pkg: m[1], Base: base})
			}
		}
		text := string(b)
		for _, loc := range ctorRE.FindAllStringSubmatchIndex(text, -1) {
			body := text[loc[1]:]
			if end := strings.Index(body, "\nfunc "); end >= 0 {
				body = body[:end]
			}
			i := strings.Index(body, "Importer:")
			if i < 0 {
				continue
			}
			imp := body[i+len("Importer:"):]
			if j := nextKeyRE.FindStringIndex(imp); j != nil {
				imp = imp[:j[0]]
			}
			add(text[loc[2]:loc[3]], false, imp)
		}
		for _, m := range idValidateRE.FindAllStringSubmatch(string(b), -1) {
			add(m[1], true, m[2])
		}
		return nil
	})
	return out, err
}

// discovery is what was found for one azure-native type.
type discovery struct {
	Native    string
	Resources []rmResource
	// Why there is nothing, when Resources is empty.
	Unresolved string
}

// discover maps each azure-native type to the azurerm resources that
// manage it, by ARM path template:
//
//   - primary: an azurerm resource whose import ID type has the type's
//     template; its Read's GETs with that ID give the model roots;
//   - child: an azurerm resource whose import ID is the type's parent and
//     whose Read GETs the type with a child ID (the private endpoint's DNS
//     zone group block).
//
// tokens maps azurerm resource names to the pulumi-azure types that bridge
// them; resources pulumi-azure does not bridge are skipped.
func discover(checkout string, md *azurenative.Metadata, tokens map[string]string, natives []string,
) (*analyzer, []discovery, error) {
	ids, err := indexIDTypes(checkout)
	if err != nil {
		return nil, nil, err
	}
	prims, err := findPrimaries(checkout)
	if err != nil {
		return nil, nil, err
	}
	match := func(tmpl string) []primaryRef {
		var hits []primaryRef
		for _, t := range ids[normTemplate(tmpl)] {
			for _, p := range prims {
				if p.Pkg == t.pkgName() && p.Base == t.base() {
					hits = append(hits, p)
				}
			}
		}
		return dedupeRefs(hits)
	}
	type plan struct {
		native string
		refs   []primaryRef
		child  bool
		idTmpl string
	}
	var plans []plan
	services := map[string]bool{}
	for _, n := range natives {
		res := md.Resource(n)
		if res == nil {
			plans = append(plans, plan{native: n})
			continue
		}
		pl := plan{native: n, refs: match(res.Path), idTmpl: res.Path}
		if len(pl.refs) == 0 {
			if parent := parentTemplate(res.Path); parent != "" {
				pl.refs, pl.child = match(parent), true
			}
		}
		for _, r := range pl.refs {
			services[serviceDir(r.File)] = true
		}
		plans = append(plans, pl)
	}
	var dirs []string
	for d := range services {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	if len(dirs) == 0 {
		return nil, nil, fmt.Errorf("no azurerm resource found for any of %v", natives)
	}
	a, err := load(checkout, dirs...)
	if err != nil {
		return nil, nil, err
	}
	names, err := a.registeredNames()
	if err != nil {
		return nil, nil, err
	}
	var out []discovery
	for _, pl := range plans {
		d := discovery{Native: pl.native}
		if pl.idTmpl == "" {
			d.Unresolved = "not in azure-native metadata"
			out = append(out, d)
			continue
		}
		for _, ref := range pl.refs {
			r, err := a.resolveResource(ref, names, tokens, pl.native, pl.idTmpl, pl.child)
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", pl.native, err)
			}
			if r != nil {
				d.Resources = append(d.Resources, *r)
			}
		}
		if len(d.Resources) == 0 {
			d.Unresolved = "no azurerm resource imports this ARM path or reads it from its parent"
		}
		out = append(out, d)
	}
	return a, out, nil
}

func dedupeRefs(in []primaryRef) []primaryRef {
	seen := map[string]bool{}
	var out []primaryRef
	for _, r := range in {
		k := r.File + r.Func
		if !seen[k] {
			seen[k] = true
			out = append(out, r)
		}
	}
	return out
}

// parentTemplate drops the last /type/{name} pair of an ARM path.
func parentTemplate(p string) string {
	segs := strings.Split(strings.TrimSuffix(p, "/"), "/")
	if len(segs) < 4 || strings.EqualFold(segs[len(segs)-4], "providers") {
		return ""
	}
	return strings.Join(segs[:len(segs)-2], "/")
}

func serviceDir(file string) string {
	parts := strings.Split(file, "/")
	return strings.Join(parts[:3], "/") // internal/services/<name>
}

// registeredNames maps resource constructors and typed resource types to
// their azurerm names, from each package's registration.
func (a *analyzer) registeredNames() (map[string]string, error) {
	out := map[string]string{}
	for _, p := range a.pkgs {
		rel := strings.TrimPrefix(p.PkgPath, "github.com/hashicorp/terraform-provider-azurerm/")
		for _, f := range p.Syntax {
			ast.Inspect(f, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.KeyValueExpr: // "azurerm_subnet": resourceSubnet(),
					key, ok := x.Key.(*ast.BasicLit)
					call, cok := x.Value.(*ast.CallExpr)
					if ok && cok && key.Kind == token.STRING {
						if id, ok := call.Fun.(*ast.Ident); ok {
							out[rel+":"+id.Name] = strings.Trim(key.Value, `"`)
						}
					}
				case *ast.FuncDecl: // func (r X) ResourceType() string { return "azurerm_x" }
					if x.Name.Name == "ResourceType" && x.Recv != nil {
						if s := returnedString(x); s != "" {
							out[rel+":"+declName(x)[:strings.Index(declName(x), ".")]] = s
						}
					}
				}
				return true
			})
		}
	}
	return out, nil
}

func returnedString(fd *ast.FuncDecl) string {
	if fd.Body == nil || len(fd.Body.List) != 1 {
		return ""
	}
	r, ok := fd.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(r.Results) != 1 {
		return ""
	}
	if bl, ok := r.Results[0].(*ast.BasicLit); ok && bl.Kind == token.STRING {
		return strings.Trim(bl.Value, `"`)
	}
	return ""
}

// resolveResource fills an rmResource from a primary reference: its Read,
// Update and schema roots, and the models its Read GETs with the ID type
// of idTmpl.
func (a *analyzer) resolveResource(ref primaryRef, names, tokens map[string]string, native, idTmpl string, child bool,
) (*rmResource, error) {
	pkg := filepath.ToSlash(filepath.Dir(ref.File))
	name, ok := names[pkg+":"+ref.Func]
	if !ok {
		return nil, nil // not registered: a deprecated or test-only resource
	}
	r := &rmResource{Name: name, Package: pkg, Native: native}
	if ref.Typed {
		r.Read = []string{ref.Func + ".Read"}
		r.Update = []string{ref.Func + ".Update"}
		r.Schema = []string{ref.Func + ".Arguments", ref.Func + ".Attributes"}
		mo, ok := a.byName[pkg+":"+ref.Func+".ModelObject"]
		if !ok {
			return nil, fmt.Errorf("%s has no ModelObject", ref.Func)
		}
		r.TypedModel = returnedTypeName(mo)
	} else {
		fd, ok := a.byName[pkg+":"+ref.Func]
		if !ok {
			return nil, fmt.Errorf("%s not found", ref.Func)
		}
		r.Schema = []string{ref.Func}
		ast.Inspect(fd.decl, func(n ast.Node) bool {
			kv, ok := n.(*ast.KeyValueExpr)
			if !ok {
				return true
			}
			k, _ := kv.Key.(*ast.Ident)
			v, _ := kv.Value.(*ast.Ident)
			if k != nil && v != nil {
				switch k.Name {
				case "Read":
					r.Read = []string{v.Name}
				case "Update":
					r.Update = []string{v.Name}
				}
			}
			return true
		})
		if len(r.Read) == 0 {
			return nil, fmt.Errorf("%s: no Read", ref.Func)
		}
	}
	read, err := a.closure(pkg, r.Read)
	if err != nil {
		return nil, err
	}
	var models []readModel
	for _, m := range a.readModels(read, idTmpl) {
		// A GET with the same ID template can return another namespace's
		// model: EventGrid's partner configuration is read by resource
		// group ID.
		if strings.EqualFold(m.Ref[:strings.Index(m.Ref, "/")], nativeModule(native)) {
			models = append(models, m)
		}
	}
	r.Models = mountModels(a, models)
	if len(r.Models) == 0 {
		return nil, nil
	}
	r.Token = tokens[name]
	if r.Token == "" {
		return nil, nil // not bridged by pulumi-azure
	}
	if child {
		r.Name += "#child"
	}
	return r, nil
}

// nativeModule is the module of an azure-native type token
// (azure-native:web:WebApp → web).
func nativeModule(token string) string {
	parts := strings.Split(token, ":")
	if len(parts) != 3 {
		return ""
	}
	return parts[1]
}

func returnedTypeName(fd fnDecl) string {
	var name string
	ast.Inspect(fd.decl, func(n ast.Node) bool {
		if cl, ok := n.(*ast.CompositeLit); ok && name == "" {
			if id, ok := cl.Type.(*ast.Ident); ok {
				name = id.Name
			}
		}
		return name == ""
	})
	return name
}

// readModels returns the go-azure-sdk model types Read fetches with GETs
// whose ID parameter has the template idTmpl, as "<sdk-relative pkg>.<Type>".
func (a *analyzer) readModels(decls []fnDecl, idTmpl string) []readModel {
	want := normTemplate(idTmpl)
	seen := map[string]bool{}
	var out []readModel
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
			recv := sig.Recv()
			if recv == nil || !isSDK(namedOf(recv.Type())) || sig.Params().Len() < 2 || sig.Results().Len() < 1 {
				return true
			}
			idt := namedOf(sig.Params().At(1).Type())
			if idt == nil {
				return true
			}
			ms := types.NewMethodSet(types.NewPointer(idt))
			idm := ms.Lookup(nil, "ID")
			if idm == nil || normTemplate(a.formatString(idm.Obj().(*types.Func))) != want {
				return true
			}
			if a.httpVerb(fn, 0) != "GET" {
				return true
			}
			resp := namedOf(sig.Results().At(0).Type())
			st, ok := resp.Underlying().(*types.Struct)
			if !ok {
				return true
			}
			for i := 0; i < st.NumFields(); i++ {
				if st.Field(i).Name() != "Model" {
					continue
				}
				m := namedOf(st.Field(i).Type())
				if isSDK(m) {
					p := m.Obj().Pkg().Path()
					k := p[strings.Index(p, sdkMarker)+len(sdkMarker):] + "." + m.Obj().Name()
					if !seen[k] {
						seen[k] = true
						out = append(out, readModel{Ref: k, Method: fn.Name(), IDBase: strings.TrimSuffix(idt.Obj().Name(), "Id")})
					}
				}
			}
			return true
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Ref < out[j].Ref })
	return out
}

// readModel is a model a Read GETs, and the client method that returned it.
type readModel struct {
	Ref    string
	Method string
	IDBase string
}

// primary reports whether the GET is the resource's own: Get, or Get<Base>
// for an ID type <Base>Id (GetSlot for SlotId).
func (m readModel) primary() bool {
	name := strings.TrimSuffix(m.Method, "ThenPoll")
	return name == "Get" || name == "Get"+m.IDBase
}

// mountModels picks the primary model and places the others inside it. A
// model whose `properties` type is a field of the primary (SiteConfigResource's
// SiteConfig is Site.properties.siteConfig) is mounted at that field's path;
// models that fit nowhere are dropped, as they are other sub-resources.
func mountModels(a *analyzer, models []readModel) []modelRoot {
	var primary *types.Named
	var roots []modelRoot
	for _, m := range models {
		if !m.primary() {
			continue
		}
		n, err := a.sdkType(m.Ref)
		if err != nil {
			continue
		}
		primary = n
		roots = append(roots, modelRoot{Type: m.Ref})
		break
	}
	if primary == nil {
		return nil
	}
	for _, m := range models {
		if m.primary() {
			continue
		}
		n, err := a.sdkType(m.Ref)
		if err != nil {
			continue
		}
		st, ok := n.Underlying().(*types.Struct)
		if !ok {
			continue
		}
		for i := 0; i < st.NumFields(); i++ {
			if st.Field(i).Name() != "Properties" {
				continue
			}
			if p := fieldPathOfType(primary, deref(st.Field(i).Type())); p != "" {
				roots = append(roots, modelRoot{Type: m.Ref, Prefix: p})
			}
		}
	}
	return roots
}

func deref(t types.Type) types.Type {
	if p, ok := t.(*types.Pointer); ok {
		return p.Elem()
	}
	return t
}

// fieldPathOfType finds the JSON path, within root, of a field of type t
// (one level of properties nesting).
func fieldPathOfType(root *types.Named, t types.Type) string {
	st, ok := root.Underlying().(*types.Struct)
	if !ok {
		return ""
	}
	for i := 0; i < st.NumFields(); i++ {
		if st.Field(i).Name() != "Properties" {
			continue
		}
		pn := namedOf(st.Field(i).Type())
		if pn == nil {
			return ""
		}
		ps, ok := pn.Underlying().(*types.Struct)
		if !ok {
			return ""
		}
		for j := 0; j < ps.NumFields(); j++ {
			if types.Identical(deref(ps.Field(j).Type()), t) {
				return "properties." + jsonName(ps.Tag(j))
			}
		}
	}
	return ""
}

func jsonName(tag string) string {
	const key = `json:"`
	i := strings.Index(tag, key)
	if i < 0 {
		return ""
	}
	rest := tag[i+len(key):]
	return strings.Split(strings.Split(rest, `"`)[0], ",")[0]
}
