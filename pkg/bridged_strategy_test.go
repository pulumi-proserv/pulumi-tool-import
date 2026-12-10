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

package pkg

import (
	"context"
	"strings"
	"testing"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// countingStrategy records each Open so tests can check per-version caching.
type countingStrategy struct {
	inner providers.Strategy
	opens map[string]int
}

func (c *countingStrategy) Package() string { return c.inner.Package() }
func (c *countingStrategy) Open(ctx context.Context, req providers.OpenRequest) (providers.Provider, error) {
	c.opens[req.Version]++
	return c.inner.Open(ctx, req)
}

func bridgedRouteDigest(providers map[string]string) *ModuleMap {
	return &ModuleMap{
		Providers: providers,
		RootResources: []ModuleResource{{Mode: "managed", TerraformAddress: "aws_route.r", ImportID: "r-opaque",
			Attributes: map[string]interface{}{"route_table_id": "rtb-1", "destination_cidr_block": "0.0.0.0/0"}}},
	}
}

func TestBridgedImportID_PerEntryVersion(t *testing.T) {
	t.Parallel()
	counter := &countingStrategy{inner: newBridgedStrategy("aws", bridgedOptions{}), opens: map[string]int{}}
	reg := providers.NewRegistry(counter)
	file := &ImportFile{Resources: []ImportEntry{
		{Type: "aws:ec2/route:Route", Name: "a", ID: "r-opaque", Version: "6.83.4"},
		{Type: "aws:ec2/route:Route", Name: "b", ID: "r-opaque"},
		{Type: "aws:ec2/route:Route", Name: "c", ID: "r-opaque"},
	}}

	result := translateImportIDsWithRegistry(file, bridgedRouteDigest(map[string]string{"registry.opentofu.org/hashicorp/aws": "aws@v7.24.0"}), reg)

	assert.Equal(t, 3, result.Translated)
	for _, e := range file.Resources {
		assert.Equal(t, "rtb-1_0.0.0.0/0", e.ID, e.Name)
	}
	assert.Equal(t, map[string]int{"6.83.4": 1, "": 1}, counter.opens)
}

func TestBridgedImportID_OpenFailureNotedOnce(t *testing.T) {
	t.Parallel()
	file := &ImportFile{Resources: []ImportEntry{
		{Type: "aws:ec2/route:Route", Name: "a", ID: "r-opaque"},
		{Type: "aws:ec2/route:Route", Name: "b", ID: "r-opaque"},
		{Type: "aws:ec2/route:Route", Name: "c", ID: "r-opaque"},
	}}

	result := translateImportIDsWithRegistry(file, bridgedRouteDigest(nil), newRegistry(bridgedOptions{}))

	require.Len(t, result.Notes, 1)
	assert.True(t, strings.HasPrefix(result.Notes[0], "AWS import IDs not composed: "), result.Notes[0])
	for _, e := range file.Resources {
		assert.Equal(t, "r-opaque", e.ID)
	}
}

func TestTranslate_NonAWSUntouched(t *testing.T) {
	t.Parallel()
	digest := &ModuleMap{RootResources: []ModuleResource{{Mode: "managed", TerraformAddress: "random_string.s", ImportID: "abcd"}}}
	file := &ImportFile{Resources: []ImportEntry{{Type: "random:index/randomString:RandomString", Name: "s", ID: "abcd"}}}

	result := translateImportIDsWithRegistry(file, digest, newRegistry(bridgedOptions{}))

	assert.Equal(t, "abcd", file.Resources[0].ID)
	assert.Empty(t, result.Notes)
	assert.Zero(t, result.Translated)
}

func azurermSubnetDigest(providers map[string]string) *ModuleMap {
	id := "/subscriptions/0000/resourceGroups/rg/providers/Microsoft.Network/virtualNetworks/vnet/subnets/snet"
	return &ModuleMap{
		Providers: providers,
		RootResources: []ModuleResource{{Mode: "managed", TerraformAddress: "azurerm_subnet.s", ImportID: id,
			Attributes: map[string]interface{}{"id": id, "name": "snet"}}},
	}
}

func TestBridgedImportID_AzureUsesAzurermCatalog(t *testing.T) {
	t.Parallel()
	reg := newRegistry(bridgedOptions{})
	assert.Equal(t, "azure", reg.Lookup("azure:network/subnet:Subnet").Package())

	id := "/subscriptions/0000/resourceGroups/rg/providers/Microsoft.Network/virtualNetworks/vnet/subnets/snet"
	file := &ImportFile{Resources: []ImportEntry{{Type: "azure:network/subnet:Subnet", Name: "s", ID: id}}}
	result := translateImportIDsWithRegistry(file,
		azurermSubnetDigest(map[string]string{"registry.opentofu.org/hashicorp/azurerm": "azure@v6.40.2"}), reg)

	assert.Empty(t, result.Notes)
	assert.Equal(t, 0, result.Unverified, "the azurerm catalog verifies a {id} pass-through")
	assert.Equal(t, id, file.Resources[0].ID)
}

func TestBridgedImportID_AzureMissingPinNoted(t *testing.T) {
	t.Parallel()
	id := "/subscriptions/0000/resourceGroups/rg/providers/Microsoft.Network/virtualNetworks/vnet/subnets/snet"
	file := &ImportFile{Resources: []ImportEntry{{Type: "azure:network/subnet:Subnet", Name: "s", ID: id}}}
	result := translateImportIDsWithRegistry(file, azurermSubnetDigest(nil), newRegistry(bridgedOptions{}))

	require.Len(t, result.Notes, 1)
	assert.True(t, strings.HasPrefix(result.Notes[0], "Azure import IDs not composed: "), result.Notes[0])
	assert.Contains(t, result.Notes[0], "supported majors: 6")
	assert.Equal(t, id, file.Resources[0].ID)
}

func TestBridgedImportID_AzureUnsupportedMajor(t *testing.T) {
	t.Parallel()
	file := &ImportFile{Resources: []ImportEntry{{Type: "azure:network/subnet:Subnet", Name: "s", ID: "x", Version: "5.89.0"}}}
	result := translateImportIDsWithRegistry(file, azurermSubnetDigest(nil), newRegistry(bridgedOptions{}))

	require.Len(t, result.Notes, 1)
	assert.Contains(t, result.Notes[0], "unsupported Pulumi Azure major 5 (supported: 6)")
}
