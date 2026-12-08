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
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/azurenative"
)

type node = map[string]interface{}

// generate classifies the PUT body of each type at the API version and ARM
// path the azure-native metadata records for it.
func generate(meta *azurenative.Metadata, specsRoot string, types []string) (*azurenative.SpecFields, error) {
	g := &generator{root: specsRoot, docs: map[string]node{}, index: map[string]map[string]putOp{}}
	out := &azurenative.SpecFields{
		Provider:   azurenative.Package,
		Resources:  map[string]*azurenative.SpecResource{},
		Unresolved: map[string]string{},
	}
	for _, typ := range types {
		res := meta.Resource(typ)
		if res == nil {
			out.Unresolved[typ] = "not in the metadata"
			continue
		}
		idx, err := g.puts(res.APIVersion)
		if err != nil {
			return nil, err
		}
		op, ok := idx[normalizePath(res.Path)]
		if !ok {
			out.Unresolved[typ] = fmt.Sprintf("no PUT for %s at api-version %s", res.Path, res.APIVersion)
			continue
		}
		fields := map[string]string{}
		if err := g.classifyBody(meta, res, op, fields); err != nil {
			return nil, fmt.Errorf("%s: %w", typ, err)
		}
		// azure-native also exposes path parameters as inputs. The body's
		// read-only "name" is not the input "name" that names the resource.
		for apiName, p := range res.PathParams() {
			name := apiName
			if p.Value != nil && p.Value.SdkName != "" {
				name = p.Value.SdkName
			}
			delete(fields, name)
		}
		rel, _ := filepath.Rel(g.root, op.file)
		out.Resources[typ] = &azurenative.SpecResource{
			APIVersion:  res.APIVersion,
			File:        filepath.ToSlash(rel),
			OperationID: op.operationID,
			Fields:      fields,
		}
	}
	if len(out.Unresolved) == 0 {
		out.Unresolved = nil
	}
	return out, nil
}

type putOp struct {
	file        string
	operationID string
	op          node
}

type generator struct {
	root  string
	docs  map[string]node
	index map[string]map[string]putOp // api version → normalized path → op
}

var paramRE = regexp.MustCompile(`\{[^}]*\}`)

// normalizePath compares ARM paths by shape: case-insensitive, with
// parameter names and any x-ms-paths query suffix removed.
func normalizePath(p string) string {
	if i := strings.IndexByte(p, '?'); i >= 0 {
		p = p[:i]
	}
	return strings.ToLower(paramRE.ReplaceAllString(p, "{}"))
}

// puts indexes every PUT operation in spec files under a
// {stable,preview}/<apiVersion> directory. Files are visited in lexical
// order, and the first file defining a path wins.
func (g *generator) puts(apiVersion string) (map[string]putOp, error) {
	if idx, ok := g.index[apiVersion]; ok {
		return idx, nil
	}
	idx := map[string]putOp{}
	var files []string
	err := filepath.WalkDir(filepath.Join(g.root, "specification"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "examples" {
				return filepath.SkipDir
			}
			return nil
		}
		dir := filepath.Dir(path)
		stability := filepath.Base(filepath.Dir(dir))
		if filepath.Base(dir) == apiVersion && (stability == "stable" || stability == "preview") &&
			strings.HasSuffix(path, ".json") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	for _, f := range files {
		doc, err := g.doc(f)
		if err != nil {
			return nil, err
		}
		for _, key := range []string{"paths", "x-ms-paths"} {
			paths, _ := doc[key].(node)
			for _, p := range sortedKeys(paths) {
				item, _ := paths[p].(node)
				put, ok := item["put"].(node)
				if !ok {
					continue
				}
				n := normalizePath(p)
				if _, seen := idx[n]; !seen {
					id, _ := put["operationId"].(string)
					idx[n] = putOp{file: f, operationID: id, op: put}
				}
			}
		}
	}
	g.index[apiVersion] = idx
	return idx, nil
}

func (g *generator) doc(path string) (node, error) {
	if d, ok := g.docs[path]; ok {
		return d, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var d node
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	g.docs[path] = d
	return d, nil
}

// deref follows a $ref, relative to file, until it reaches a node without
// one. It returns the node, its file and the last reference followed.
func (g *generator) deref(file string, n node) (string, node, string, error) {
	key := ""
	for i := 0; i < 32; i++ {
		ref, ok := n["$ref"].(string)
		if !ok {
			return file, n, key, nil
		}
		target, ptr, _ := strings.Cut(ref, "#")
		if target != "" {
			file = filepath.Join(filepath.Dir(file), filepath.FromSlash(target))
		}
		doc, err := g.doc(file)
		if err != nil {
			return "", nil, "", err
		}
		var cur interface{} = doc
		for _, part := range strings.Split(strings.TrimPrefix(ptr, "/"), "/") {
			if part == "" {
				continue
			}
			part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
			m, _ := cur.(node)
			cur = m[part]
		}
		next, ok := cur.(node)
		if !ok {
			return "", nil, "", fmt.Errorf("%s: unresolved $ref %q", file, ref)
		}
		key = file + "#" + ptr
		n = next
	}
	return "", nil, "", fmt.Errorf("%s: $ref chain too long", file)
}

func (g *generator) classifyBody(meta *azurenative.Metadata, res *azurenative.Resource, op putOp, out map[string]string,
) error {
	params, _ := op.op["parameters"].([]interface{})
	for _, raw := range params {
		p, _ := raw.(node)
		file, p, _, err := g.deref(op.file, p)
		if err != nil {
			return err
		}
		if p["in"] != "body" {
			continue
		}
		schema, _ := p["schema"].(node)
		var metaProps map[string]*azurenative.Property
		if body := res.Body(); body != nil {
			metaProps = body.Properties
		}
		return g.walk(meta, file, schema, "", metaProps, "", map[string]bool{}, out)
	}
	return nil
}

type property struct {
	name string
	file string
	n    node
}

// properties lists a schema's properties, including those of its allOf
// bases. A property declared directly wins over an inherited one.
func (g *generator) properties(file string, schema node, seen map[string]bool) ([]property, error) {
	file, schema, key, err := g.deref(file, schema)
	if err != nil {
		return nil, err
	}
	if key != "" {
		if seen[key] {
			return nil, nil
		}
		seen[key] = true
	}
	byName := map[string]property{}
	all, _ := schema["allOf"].([]interface{})
	for _, raw := range all {
		base, _ := raw.(node)
		inherited, err := g.properties(file, base, seen)
		if err != nil {
			return nil, err
		}
		for _, p := range inherited {
			byName[p.name] = p
		}
	}
	props, _ := schema["properties"].(node)
	for name, raw := range props {
		n, _ := raw.(node)
		byName[name] = property{name: name, file: file, n: n}
	}
	out := make([]property, 0, len(byName))
	for _, name := range sortedKeys(byName) {
		out = append(out, byName[name])
	}
	return out, nil
}

// walk classifies schema's properties under prefix. metaProps are the
// matching metadata properties by API name, for SDK names and nested types.
// forced classifies every leaf, for a flattened read-only container. stack
// holds the definitions being walked, so recursive types stop.
func (g *generator) walk(meta *azurenative.Metadata, file string, schema node, prefix string,
	metaProps map[string]*azurenative.Property, forced string, stack map[string]bool, out map[string]string,
) error {
	_, _, key, err := g.deref(file, schema)
	if err != nil {
		return err
	}
	if key != "" {
		if stack[key] {
			return nil
		}
		stack[key] = true
		defer delete(stack, key)
	}
	props, err := g.properties(file, schema, map[string]bool{})
	if err != nil {
		return err
	}
	for _, p := range props {
		targetFile, target, _, err := g.deref(p.file, p.n)
		if err != nil {
			return err
		}
		class := forced
		if class == "" {
			class = classOf(p.n)
		}
		if class == "" {
			class = classOf(target)
		}
		if flatten, _ := p.n["x-ms-client-flatten"].(bool); flatten {
			if err := g.walk(meta, p.file, p.n, prefix, metaProps, class, stack, out); err != nil {
				return err
			}
			continue
		}
		mp := metaProps[p.name]
		name := p.name
		if mp != nil && mp.SdkName != "" {
			name = mp.SdkName
		}
		path := name
		if prefix != "" {
			path = prefix + "." + name
		}
		if class != "" {
			out[path] = class
			continue
		}
		if target["additionalProperties"] != nil {
			// Compare treats maps as whole values.
			continue
		}
		if target["type"] == "array" {
			// Compare pairs object array elements, and writes their paths
			// "x[name=a].y"; Lookup matches those to "x[].y".
			items, _ := target["items"].(node)
			if items == nil {
				continue
			}
			itemsFile, itemsTarget, _, err := g.deref(targetFile, items)
			if err != nil {
				return err
			}
			if !isObject(g, itemsFile, itemsTarget) {
				continue
			}
			var nested map[string]*azurenative.Property
			if mp != nil && mp.Items != nil && mp.Items.Ref != "" {
				if t := meta.ResolveRef(mp.Items.Ref); t != nil {
					nested = t.Properties
				}
			}
			if err := g.walk(meta, targetFile, items, path+"[]", nested, "", stack, out); err != nil {
				return err
			}
			continue
		}
		var nested map[string]*azurenative.Property
		if mp != nil && mp.Ref != "" {
			if t := meta.ResolveRef(mp.Ref); t != nil {
				nested = t.Properties
			}
		}
		if err := g.walk(meta, p.file, p.n, path, nested, "", stack, out); err != nil {
			return err
		}
	}
	return nil
}

// isObject reports whether a schema has properties of its own or through
// allOf.
func isObject(g *generator, file string, schema node) bool {
	props, err := g.properties(file, schema, map[string]bool{})
	return err == nil && len(props) > 0
}

// classOf classifies one schema node from its own readOnly and
// x-ms-mutability.
func classOf(n node) string {
	if ro, _ := n["readOnly"].(bool); ro {
		return azurenative.SpecReadOnly
	}
	raw, ok := n["x-ms-mutability"].([]interface{})
	if !ok {
		return ""
	}
	has := map[string]bool{}
	for _, m := range raw {
		s, _ := m.(string)
		has[s] = true
	}
	switch {
	case has["update"]:
		return ""
	case has["create"]:
		return azurenative.SpecCreateOnly
	default:
		return azurenative.SpecReadOnly
	}
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
