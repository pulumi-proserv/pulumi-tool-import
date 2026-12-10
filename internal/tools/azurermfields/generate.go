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
	"encoding/json"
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
	"unicode"
)

const evidenceRoot = "terraform-provider-azurerm/"

// field is one not_read entry. Only Default is read by patch-state.
type field struct {
	Default any    `json:"default,omitempty"`
	Comment string `json:"_comment,omitempty"`
}

type result struct {
	// Fields maps Pulumi type -> Pulumi field -> not_read entry.
	Fields map[string]map[string]field
	// Excluded maps azurerm type -> field -> why it is not not_read.
	Excluded map[string]map[string]string
	// Unresolved maps azurerm type -> positions of ImportStep arguments
	// that are not string literals.
	Unresolved map[string][]string
}

type ignore struct {
	pos string
}

// generate sweeps an azurerm checkout: every field an acceptance-test
// ImportStep ignores is not_read unless the resource's Read or importer
// (or a package function they reach) sets it.
func generate(checkout, bridgeMetadataPath, schemaPath string) (*result, error) {
	ignores, unresolved, err := scanIgnores(checkout)
	if err != nil {
		return nil, err
	}
	prov, err := indexProvider(checkout)
	if err != nil {
		return nil, err
	}
	pm, err := loadPulumi(bridgeMetadataPath, schemaPath)
	if err != nil {
		return nil, err
	}
	out := &result{Fields: map[string]map[string]field{}, Excluded: map[string]map[string]string{}, Unresolved: unresolved}
	exclude := func(typ, f, reason string) {
		if out.Excluded[typ] == nil {
			out.Excluded[typ] = map[string]string{}
		}
		out.Excluded[typ][f] = reason
	}
	for typ, fields := range ignores {
		res, ok := prov.resources[typ]
		token := pm.tokens[typ]
		for f, ig := range fields {
			switch {
			case !ok:
				exclude(typ, f, "resource implementation not found")
				continue
			case token == "":
				exclude(typ, f, "no Pulumi azure resource")
				continue
			case strings.ContainsAny(f, ".%#"):
				exclude(typ, f, "nested path; only top-level fields are swept")
				continue
			}
			entry, found := res.schemaEntry(f)
			if !found {
				exclude(typ, f, "no schema entry")
				continue
			}
			if v, _ := literal(keyValue(entry, "WriteOnly")); v == true {
				exclude(typ, f, "write-only; never in state")
				continue
			}
			reason, readPos := prov.classify(res, f)
			if reason != "" {
				exclude(typ, f, reason)
				continue
			}
			pulumiName := pm.fieldName(token, f)
			if !pm.inputs[token][pulumiName] {
				exclude(typ, f, fmt.Sprintf("%s is not an input of %s", pulumiName, token))
				continue
			}
			comment := fmt.Sprintf("ImportStep ignores it (%s); Read never sets it (%s)", ig.pos, readPos)
			e := field{}
			if v, ok := literal(keyValue(entry, "Default")); ok {
				e.Default = v
				comment += "; schema default"
			}
			if v, _ := literal(keyValue(entry, "Sensitive")); v == true {
				comment += "; sensitive, so the digest value comes from stack config"
			}
			e.Comment = comment
			if out.Fields[token] == nil {
				out.Fields[token] = map[string]field{}
			}
			out.Fields[token][pulumiName] = e
		}
	}
	return out, nil
}

// classify returns a non-empty reason when Read or the importer sets f, and
// otherwise the position of Read.
func (p *provider) classify(r resource, f string) (reason, readPos string) {
	var roots []ast.Node
	if r.typed {
		read := r.pkg.methods[r.recv]["Read"]
		if read == nil {
			return "no Read method", ""
		}
		readPos = p.pos(read)
		roots = append(roots, read)
		if imp := r.pkg.methods[r.recv]["CustomImporter"]; imp != nil {
			roots = append(roots, imp)
		}
	} else {
		read, importer := r.untypedRoots()
		if read == nil {
			return "no Read function", ""
		}
		readPos = p.pos(read)
		if id, ok := read.(*ast.Ident); ok && r.pkg.funcs[id.Name] != nil {
			readPos = p.pos(r.pkg.funcs[id.Name])
		}
		roots = append(roots, read)
		if importer != nil {
			roots = append(roots, importer)
		}
	}
	nodes := r.closure(roots...)
	fromState := stateCopies(nodes, f)

	var model, goName string
	if r.typed {
		model, goName = r.modelField(f)
		if goName == "" {
			return "no model field tagged " + strconv.Quote(f), readPos
		}
	}
	for _, n := range nodes {
		ast.Inspect(n, func(n ast.Node) bool {
			if reason != "" {
				return false
			}
			switch n := n.(type) {
			case *ast.CallExpr:
				// d.Set("f", v) / metadata.ResourceData.Set("f", v)
				sel, ok := n.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "Set" || len(n.Args) != 2 || stringLit(n.Args[0]) != f {
					return true
				}
				if !fromState(n.Args[1]) {
					reason = "set by " + p.pos(n)
				}
			case *ast.AssignStmt:
				if goName == "" {
					return true
				}
				for i, lhs := range n.Lhs {
					sel, ok := lhs.(*ast.SelectorExpr)
					if !ok || sel.Sel.Name != goName {
						continue
					}
					if len(n.Rhs) == len(n.Lhs) && fromState(n.Rhs[i]) {
						continue
					}
					reason = "assigned by " + p.pos(n)
				}
			case *ast.CompositeLit:
				if goName == "" {
					return true
				}
				if id, ok := n.Type.(*ast.Ident); ok && id.Name == model {
					if v := keyValue(n, goName); v != nil && !fromState(v) {
						reason = "assigned by " + p.pos(n)
					}
				}
			}
			return true
		})
		if reason != "" {
			return reason, readPos
		}
	}
	return "", readPos
}

// stateCopies reports whether an expression is the prior-state value of f:
// a Get/GetOk("f") call, or an identifier assigned from one in nodes.
func stateCopies(nodes []ast.Node, f string) func(ast.Expr) bool {
	readsState := func(e ast.Node) bool {
		found := false
		ast.Inspect(e, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && (sel.Sel.Name == "Get" || sel.Sel.Name == "GetOk") &&
					len(call.Args) == 1 && stringLit(call.Args[0]) == f {
					found = true
				}
			}
			return !found
		})
		return found
	}
	idents := map[string]bool{}
	for _, n := range nodes {
		ast.Inspect(n, func(n ast.Node) bool {
			if as, ok := n.(*ast.AssignStmt); ok && len(as.Rhs) == 1 && readsState(as.Rhs[0]) {
				for _, lhs := range as.Lhs {
					if id, ok := lhs.(*ast.Ident); ok && id.Name != "_" {
						idents[id.Name] = true
					}
				}
			}
			return true
		})
	}
	return func(e ast.Expr) bool {
		if readsState(e) {
			return true
		}
		if id, ok := e.(*ast.Ident); ok {
			return idents[id.Name]
		}
		return false
	}
}

// scanIgnores collects, per azurerm type, the string arguments of every
// data.ImportStep(...) in internal/services/**/*_test.go. The first position
// per field wins; files are visited in lexical order.
func scanIgnores(checkout string) (map[string]map[string]ignore, map[string][]string, error) {
	ignores := map[string]map[string]ignore{}
	unresolved := map[string][]string{}
	fset := token.NewFileSet()
	root := filepath.Join(checkout, "internal", "services")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return err
		}
		rel, err := filepath.Rel(checkout, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			vars := map[string]string{}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if as, ok := n.(*ast.AssignStmt); ok && len(as.Lhs) == 1 && len(as.Rhs) == 1 {
					if id, ok := as.Lhs[0].(*ast.Ident); ok {
						if typ := buildTestDataType(as.Rhs[0]); typ != "" {
							vars[id.Name] = typ
						}
					}
				}
				return true
			})
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "ImportStep" {
					return true
				}
				x, ok := sel.X.(*ast.Ident)
				if !ok || vars[x.Name] == "" {
					return true
				}
				typ := vars[x.Name]
				for _, arg := range call.Args {
					pos := fmt.Sprintf("%s%s:%d", evidenceRoot, rel, fset.Position(arg.Pos()).Line)
					f := stringLit(arg)
					if f == "" {
						unresolved[typ] = append(unresolved[typ], pos)
						continue
					}
					if ignores[typ] == nil {
						ignores[typ] = map[string]ignore{}
					}
					if _, seen := ignores[typ][f]; !seen {
						ignores[typ][f] = ignore{pos: pos}
					}
				}
				return true
			})
		}
		return nil
	})
	for typ := range unresolved {
		sort.Strings(unresolved[typ])
	}
	return ignores, unresolved, err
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
	typ := stringLit(call.Args[1])
	if !strings.HasPrefix(typ, "azurerm_") {
		return ""
	}
	return typ
}

// pulumiMap maps azurerm names to Pulumi azure names from the provider's
// bridge-metadata.json and schema.json.
type pulumiMap struct {
	tokens  map[string]string            // azurerm type -> token
	renames map[string]map[string]string // token -> tf field -> Pulumi field
	inputs  map[string]map[string]bool   // token -> Pulumi input names
}

func loadPulumi(bridgeMetadataPath, schemaPath string) (*pulumiMap, error) {
	var meta struct {
		Renames struct {
			Resources         map[string]string            `json:"resources"`
			RenamedProperties map[string]map[string]string `json:"renamedProperties"`
		} `json:"renames"`
	}
	if err := readJSON(bridgeMetadataPath, &meta); err != nil {
		return nil, err
	}
	var schema struct {
		Resources map[string]struct {
			InputProperties map[string]json.RawMessage `json:"inputProperties"`
		} `json:"resources"`
	}
	if err := readJSON(schemaPath, &schema); err != nil {
		return nil, err
	}
	pm := &pulumiMap{tokens: map[string]string{}, renames: map[string]map[string]string{}, inputs: map[string]map[string]bool{}}
	for token, tf := range meta.Renames.Resources {
		if _, ok := schema.Resources[token]; !ok {
			continue // a renamed (aliased) token, not the current one
		}
		pm.tokens[tf] = token
	}
	for token, props := range meta.Renames.RenamedProperties {
		pm.renames[token] = map[string]string{}
		for pulumi, tf := range props {
			pm.renames[token][tf] = pulumi
		}
	}
	for token, r := range schema.Resources {
		pm.inputs[token] = map[string]bool{}
		for name := range r.InputProperties {
			pm.inputs[token][name] = true
		}
	}
	return pm, nil
}

func (pm *pulumiMap) fieldName(token, tf string) string {
	if name, ok := pm.renames[token][tf]; ok {
		return name
	}
	parts := strings.Split(tf, "_")
	for i := 1; i < len(parts); i++ {
		if parts[i] != "" {
			r := []rune(parts[i])
			r[0] = unicode.ToUpper(r[0])
			parts[i] = string(r)
		}
	}
	return strings.Join(parts, "")
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
