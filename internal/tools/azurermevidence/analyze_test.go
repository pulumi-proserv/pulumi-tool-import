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
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/tools/go/packages"
)

// A go-azure-sdk-shaped package with the code azurerm would have next to it.
const sdkSrc = `package subnets

type Subnet struct {
	Name       *string                   ` + "`json:\"name,omitempty\"`" + `
	Properties *SubnetPropertiesFormat   ` + "`json:\"properties,omitempty\"`" + `
}

type SubnetPropertiesFormat struct {
	AddressPrefix    *string             ` + "`json:\"addressPrefix,omitempty\"`" + `
	ServiceEndpoints *[]ServiceEndpoint  ` + "`json:\"serviceEndpoints,omitempty\"`" + `
	Tags             *map[string]string  ` + "`json:\"tags,omitempty\"`" + `
}

type ServiceEndpoint struct {
	Service   *string   ` + "`json:\"service,omitempty\"`" + `
	Locations *[]string ` + "`json:\"locations,omitempty\"`" + `
}

type GetOperationResponse struct{ Model *Subnet }

type SubnetsClient struct{}

func (c SubnetsClient) Get() GetOperationResponse      { return GetOperationResponse{} }
func (c SubnetsClient) CreateOrUpdate(s Subnet) error  { return nil }

func read(c SubnetsClient) string {
	resp := c.Get()
	if resp.Model == nil {
		return ""
	}
	for _, e := range *resp.Model.Properties.ServiceEndpoints {
		_ = e.Service
	}
	return *resp.Model.Properties.AddressPrefix
}

func rmw(c SubnetsClient) {
	existing := c.Get()
	props := *existing.Model.Properties
	_ = c.CreateOrUpdate(Subnet{Properties: &props})
}

type ResourceData struct{}

func (d *ResourceData) Set(key string, v interface{}) error { return nil }

func readState(d *ResourceData, c SubnetsClient) {
	resp := c.Get()
	props := resp.Model.Properties
	d.Set("address_prefix", props.AddressPrefix)
	d.Set("service_endpoint", flattenEndpoints(props.ServiceEndpoints))
}

func flattenEndpoints(in *[]ServiceEndpoint) []interface{} {
	out := make([]interface{}, 0)
	for _, e := range *in {
		item := make(map[string]interface{})
		item["service"] = *e.Service
		inner := make(map[string]interface{})
		inner["locations"] = *e.Locations
		item["detail"] = []interface{}{inner}
		out = append(out, item)
	}
	return out
}

func fresh(c SubnetsClient) {
	existing := c.Get()
	body := Subnet{Properties: &SubnetPropertiesFormat{Tags: existing.Model.Properties.Tags}}
	_ = c.CreateOrUpdate(body)
}
`

func checkSDK(t *testing.T) (*token.FileSet, *types.Package, map[string]fnDecl) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "subnets.go", sdkSrc, 0)
	require.NoError(t, err)
	info := &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{},
		Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{},
	}
	conf := types.Config{Importer: importer.Default()}
	pkg, err := conf.Check("github.com/hashicorp/go-azure-sdk/resource-manager/network/2025-01-01/subnets", fset, []*ast.File{f}, info)
	require.NoError(t, err)
	lp := &packages.Package{TypesInfo: info, Types: pkg}
	decls := map[string]fnDecl{}
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok {
			decls[declName(fd)] = fnDecl{fd, lp}
		}
	}
	return fset, pkg, decls
}

func analyzerFor(fset *token.FileSet, decls map[string]fnDecl) *analyzer {
	a := &analyzer{fset: fset, funcs: map[*types.Func]fnDecl{}}
	for _, fd := range decls {
		if fn, ok := fd.pkg.TypesInfo.Defs[fd.decl.Name].(*types.Func); ok {
			a.funcs[fn] = fd
		}
	}
	return a
}

func TestModelPathsAndReads(t *testing.T) {
	fset, pkg, decls := checkSDK(t)
	root := pkg.Scope().Lookup("Subnet").Type().(*types.Named)
	paths := modelPaths(root, "")
	prefix := pkg.Path() + "."
	assert.Equal(t, []string{"serviceendpoints.locations"}, paths[prefix+"ServiceEndpoint.Locations"])
	assert.Equal(t, []string{"addressprefix"}, paths[prefix+"SubnetPropertiesFormat.AddressPrefix"])

	uses := fieldUses([]fnDecl{decls["read"]}, fset)
	var read []string
	for k := range uses {
		read = append(read, paths[k]...)
	}
	sort.Strings(read)
	assert.Equal(t, []string{"addressprefix", "serviceendpoints", "serviceendpoints.service"}, read,
		"locations is never read")
}

func TestModelReuse(t *testing.T) {
	fset, _, decls := checkSDK(t)
	a := &analyzer{fset: fset}
	own := []string{"network/2025-01-01/subnets"}
	assert.Len(t, a.modelReuse([]fnDecl{decls["rmw"]}, own), 1, "props := *existing.Model.Properties")
	assert.Empty(t, a.modelReuse([]fnDecl{decls["fresh"]}, own), "one field copied is a merge, not a reuse")
	assert.Empty(t, a.modelReuse([]fnDecl{decls["read"]}, own), "nil checks and field reads are not reuse")
}

func TestReadSetsFollowsDSetAndIndexMaps(t *testing.T) {
	fset, pkg, decls := checkSDK(t)
	a := analyzerFor(fset, decls)
	sets := a.readSets([]fnDecl{decls["readState"], decls["flattenEndpoints"]}, nil)
	paths := modelPaths(pkg.Scope().Lookup("Subnet").Type().(*types.Named), "")

	linked := func(attr string) []string {
		rs, ok := sets[attr]
		require.True(t, ok, "%s not set; have %v", attr, keys(sets))
		w := map[string]bool{}
		for f := range rs.Fields {
			for _, p := range paths[f] {
				w[p] = true
			}
		}
		return deepest(w)
	}
	assert.Equal(t, []string{"addressprefix"}, linked("address_prefix"))
	assert.Equal(t, []string{"serviceendpoints.service"}, linked("service_endpoint.service"))
	assert.Equal(t, []string{"serviceendpoints.locations"}, linked("service_endpoint.detail.locations"),
		"a map that feeds another map's key nests under it")
}

func keys[V any](m map[string]V) []string { return sortedKeys(m) }
