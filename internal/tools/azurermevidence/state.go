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
	"go/types"
	"sort"
	"strings"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/azurenative"
)

// stateAttr is one azurerm attribute and whether a pulumi-azure import
// writes it into the state's inputs.
type stateAttr struct {
	TF          string   `json:"tf"`
	Pulumi      string   `json:"pulumi,omitempty"`
	Argument    bool     `json:"argument"`
	ReadSets    bool     `json:"readSets"`
	InState     bool     `json:"inState"`
	Default     string   `json:"default,omitempty"`
	ARM         []string `json:"arm,omitempty"`    // normalised wire paths the value comes from
	Native      []string `json:"native,omitempty"` // azure-native input paths at those wire paths
	ReadPos     string   `json:"readPos,omitempty"`
	SchemaPos   string   `json:"schemaPos,omitempty"`
	NotInPulumi bool     `json:"notInPulumi,omitempty"` // a TF argument with no Pulumi input
}

type stateResource struct {
	Name   string      `json:"name"`
	Token  string      `json:"token"`
	Native string      `json:"native"`
	Attrs  []stateAttr `json:"attrs"`
}

// importState lists every attribute of one azurerm resource with what an
// import through pulumi-azure records: an attribute is in the state's
// inputs when it (and every block above it) is a schema argument, Read
// sets it, and pulumi-azure has an input for it.
func importState(a *analyzer, md *azurenative.Metadata, ps *pulumiSchema, r rmResource) (*stateResource, error) {
	read, err := a.closure(r.Package, r.Read)
	if err != nil {
		return nil, err
	}
	schemaDecls, err := a.closure(r.Package, r.Schema)
	if err != nil {
		return nil, err
	}
	schema := a.tfSchema(schemaDecls, r.Schema)
	if len(schema) == 0 {
		return nil, fmt.Errorf("no schema found from %v", r.Schema)
	}
	var typed *types.Named
	if r.TypedModel != "" {
		for _, p := range a.pkgs {
			if strings.HasSuffix(p.PkgPath, "/"+r.Package) {
				if obj := p.Types.Scope().Lookup(r.TypedModel); obj != nil {
					typed = obj.Type().(*types.Named)
				}
			}
		}
		if typed == nil {
			return nil, fmt.Errorf("typed model %s not found", r.TypedModel)
		}
	}
	sets := a.readSets(read, typed)

	// SDK field → normalised wire paths, over every model root.
	fieldPaths := map[string][]string{}
	for _, m := range r.Models {
		root, err := a.sdkType(m.Type)
		if err != nil {
			return nil, err
		}
		for k, ps := range modelPaths(root, m.Prefix) {
			fieldPaths[k] = append(fieldPaths[k], ps...)
		}
	}
	res := md.Resource(r.Native)
	native := nativeIndex(md, res)
	pulumi := ps.inputs(r.Token)

	// Raw wire paths per attribute, before disambiguation.
	raw := map[string]map[string]bool{}
	ambiguous := map[string]bool{}
	for path, rs := range sets {
		raw[path] = map[string]bool{}
		for f := range rs.Fields {
			uniq := map[string]bool{}
			for _, p := range fieldPaths[f] {
				uniq[p] = true
			}
			for p := range uniq {
				raw[path][p] = true
				if len(uniq) > 1 {
					ambiguous[p] = true
				}
			}
		}
	}

	out := &stateResource{Name: r.Name, Token: r.Token, Native: r.Native}
	for _, path := range sortedKeys(schema) {
		attr := schema[path]
		sa := stateAttr{TF: path, Argument: argumentChain(schema, path), Default: attr.Default, SchemaPos: attr.Pos}
		if pu, ok := pulumi[path]; ok {
			sa.Pulumi = pu
		} else if sa.Argument {
			sa.NotInPulumi = true
		}
		if rs, ok := sets[path]; ok {
			sa.ReadSets, sa.ReadPos = true, rs.Pos
			sa.ARM = deepest(anchored(raw, ambiguous, path))
			nat := map[string]bool{}
			for _, w := range sa.ARM {
				for _, n := range native[w] {
					nat[n] = true
				}
			}
			for n := range nat {
				sa.Native = append(sa.Native, n)
			}
			sort.Strings(sa.Native)
		}
		sa.InState = sa.Argument && sa.ReadSets && sa.Pulumi != ""
		out.Attrs = append(out.Attrs, sa)
	}
	return out, nil
}

// anchored resolves shared SDK types. A field of a type used at several
// places in the model (AddressSpace.AddressPrefixes, SubResource.ID) maps
// to all of them; such a path is kept only if it is top-level or its
// parent object is also read, by this attribute or a block above it.
func anchored(raw map[string]map[string]bool, ambiguous map[string]bool, path string) map[string]bool {
	context := map[string]bool{}
	parts := strings.Split(path, ".")
	for i := 1; i <= len(parts); i++ {
		for p := range raw[strings.Join(parts[:i], ".")] {
			context[p] = true
		}
	}
	keep := map[string]bool{}
	for changed := true; changed; {
		changed = false
		for p := range raw[path] {
			if keep[p] {
				continue
			}
			i := strings.LastIndex(p, ".")
			if !ambiguous[p] || i < 0 || keep[p[:i]] || (context[p[:i]] && supported(context, p[:i])) {
				keep[p] = true
				changed = true
			}
		}
	}
	return keep
}

// supported reports whether every ancestor of p is in set.
func supported(set map[string]bool, p string) bool {
	for i := strings.LastIndex(p, "."); i >= 0; i = strings.LastIndex(p, ".") {
		p = p[:i]
		if !set[p] {
			return false
		}
	}
	return true
}

// argumentChain reports whether the attribute and every block above it
// are arguments.
func argumentChain(schema map[string]tfAttr, path string) bool {
	parts := strings.Split(path, ".")
	for i := 1; i <= len(parts); i++ {
		a, ok := schema[strings.Join(parts[:i], ".")]
		if !ok || !a.isArgument() {
			return false
		}
	}
	return true
}

// nativeIndex maps normalised wire paths to azure-native input paths.
func nativeIndex(md *azurenative.Metadata, res *azurenative.Resource) map[string][]string {
	out := map[string][]string{}
	var walk func(props map[string]*azurenative.Property, nat, wire string, depth int)
	walk = func(props map[string]*azurenative.Property, nat, wire string, depth int) {
		if depth > 6 {
			return
		}
		for name, p := range props {
			np := join(nat, name)
			wp := wire
			for _, c := range p.Containers {
				wp = join(wp, c)
			}
			wp = join(wp, apiName(name, p))
			n := normWire(wp)
			out[n] = append(out[n], np)
			next := p
			if p.Type == "array" && p.Items != nil {
				next = p.Items
				np += "[]"
			}
			if next.Ref != "" {
				walk(md.ResolveRef(next.Ref).SDKProperties(), np, wp, depth+1)
			}
		}
	}
	walk(res.InputProperties(), "", "", 0)
	return out
}

// importCoverage says how azurerm's import treats one azure-native field.
type importCoverage struct {
	Status string   // in-state, output-only, not-recorded, unmapped
	Attrs  []string // azurerm attributes that carry it
}

func coverage(states []*stateResource, md *azurenative.Metadata, t truthField) importCoverage {
	res := md.Resource(t.Type)
	wire, ok := wirePath(md, res, t.Path)
	if !ok {
		return importCoverage{Status: "unmapped"}
	}
	n := normWire(wire)
	best := importCoverage{Status: "not-recorded"}
	for _, s := range states {
		if s.Native != t.Type {
			continue
		}
		for _, a := range s.Attrs {
			hit := false
			for _, w := range a.ARM {
				if w == n || strings.HasPrefix(w, n+".") {
					hit = true
				}
			}
			if !hit {
				continue
			}
			label := s.Name + ":" + a.TF
			switch {
			case a.InState:
				if best.Status != "in-state" {
					best = importCoverage{Status: "in-state"}
				}
				best.Attrs = append(best.Attrs, label)
			case best.Status == "not-recorded" || best.Status == "output-only":
				best.Status = "output-only"
				best.Attrs = append(best.Attrs, label)
			}
		}
	}
	return best
}
