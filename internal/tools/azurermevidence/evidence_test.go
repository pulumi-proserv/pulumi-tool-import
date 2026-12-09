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
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/azurenative"
)

func TestNormWireDropsPropertiesAndArrays(t *testing.T) {
	// azure-native flattens properties; go-azure-sdk nests them.
	assert.Equal(t, "siteconfig.alwayson", normWire("properties.siteConfig.alwaysOn"))
	assert.Equal(t, "siteconfig.alwayson", normWire("properties.siteConfig.properties.alwaysOn"))
	assert.Equal(t, "delegations.actions", normWire("properties.delegations[].properties.actions"))
}

func TestGenericPath(t *testing.T) {
	assert.Equal(t, "subnets[].x", genericPath("subnets[name=a.b].x"))
	assert.Equal(t, "serviceEndpoints[].locations", genericPath("serviceEndpoints[0].locations"))
}

func TestNormTemplateMatchesBothNotations(t *testing.T) {
	native := "/subscriptions/{subscriptionId}/resourceGroups/{resourceGroupName}/providers/Microsoft.Network/virtualNetworks/{virtualNetworkName}/subnets/{subnetName}"
	sdk := "/subscriptions/%s/resourceGroups/%s/providers/Microsoft.Network/virtualNetworks/%s/subnets/%s"
	assert.Equal(t, normTemplate(native), normTemplate(sdk))
}

func TestWirePathFollowsContainersAndRenames(t *testing.T) {
	md := &azurenative.Metadata{
		Types: map[string]*azurenative.ObjectType{
			"azure-native:web:SiteConfig": {Properties: map[string]*azurenative.Property{
				"http20Enabled": {Type: "boolean"},
			}},
			"azure-native:network:Delegation": {Properties: map[string]*azurenative.Property{
				"actions": {Type: "array", Containers: []string{"properties"}},
			}},
		},
	}
	res := &azurenative.Resource{PUT: []azurenative.Parameter{{
		Location: "body",
		Body: &azurenative.ObjectType{Properties: map[string]*azurenative.Property{
			"siteConfig":     {Ref: "#/types/azure-native:web:SiteConfig", Containers: []string{"properties"}},
			"enableVmProt":   {Type: "boolean", SdkName: "enableVmProtection", Containers: []string{"properties"}},
			"delegationList": {Type: "array", SdkName: "delegations", Items: &azurenative.Property{Ref: "#/types/azure-native:network:Delegation"}},
		}},
	}}}
	md.Resources = map[string]*azurenative.Resource{"t": res}
	indexWireNames(md)

	w, ok := wirePath(md, res, "siteConfig.http20Enabled")
	require.True(t, ok)
	assert.Equal(t, "properties.siteConfig.http20Enabled", w)

	w, ok = wirePath(md, res, "enableVmProtection")
	require.True(t, ok)
	assert.Equal(t, "properties.enableVmProt", w)

	w, ok = wirePath(md, res, "delegations[name=x].actions")
	require.True(t, ok)
	assert.Equal(t, "delegationList[].properties.actions", w)

	_, ok = wirePath(md, res, "notAnInput")
	assert.False(t, ok)
}

func TestUpdateStyle(t *testing.T) {
	own := []string{"network/2025-01-01/subnets"}
	get := sdkCall{Client: "network/2025-01-01/subnets.SubnetsClient", Method: "Get", Verb: "GET"}
	put := sdkCall{Client: "network/2025-01-01/subnets.SubnetsClient", Method: "CreateOrUpdate", Verb: "PUT"}
	patch := sdkCall{Client: "network/2025-01-01/subnets.SubnetsClient", Method: "Update", Verb: "PATCH"}
	other := sdkCall{Client: "network/2025-01-01/virtualnetworks.VirtualNetworksClient", Method: "Get", Verb: "GET"}

	assert.Equal(t, "read-modify-write", updateStyle([]sdkCall{get, put}, own, true))
	assert.Equal(t, "fresh-put+merge", updateStyle([]sdkCall{get, put}, own, false))
	assert.Equal(t, "fresh-put", updateStyle([]sdkCall{other, put}, own, false), "a GET on another client is not a merge")
	assert.Equal(t, "patch", updateStyle([]sdkCall{get, patch}, own, false))
}

func TestLeafKey(t *testing.T) {
	assert.Equal(t, leafKey("privateLinkServiceNetworkPolicies"), leafKey("private_link_service_network_policies_enabled"))
	assert.Equal(t, leafKey("enableVmProtection"), leafKey("vm_protection_enabled"))
	assert.Equal(t, leafKey("alwaysOn"), leafKey("always_on"))
}

func TestLoadTruthPrefersFieldData(t *testing.T) {
	dir := t.TempDir()
	fd := filepath.Join(dir, "fd.json")
	rep := filepath.Join(dir, "rep.json")
	require.NoError(t, os.WriteFile(fd, []byte(`{"fields":{
		"azure-native:web:WebApp":{"siteConfig.alwaysOn":{"category":"omit_keeps"},"tags":{"category":"omit_changes"}},
		"azure-native:web:WebAppSlot":{"identity.type":{"category":"absent_means"}},
		"azure-native:storage:StorageAccount":{"x":{"category":"omit_keeps"}}}}`), 0o600))
	require.NoError(t, os.WriteFile(rep, []byte(`{"Resources":[{"Type":"azure-native:web:WebApp",
		"Drops":[{"Path":"siteConfig.alwaysOn","Reason":"omit_keeps"},{"Path":"name","Reason":"derived"}],
		"Differences":[{"Path":"reserved","Why":"create-only in the spec (x)"}]}]}`), 0o600))

	truth, err := loadTruth(fd, rep)
	require.NoError(t, err)
	got := map[string]truthField{}
	for _, f := range truth {
		got[f.Type+" "+f.Path] = f
	}
	assert.Equal(t, NoChange, got["azure-native:web:WebApp siteConfig.alwaysOn"].Outcome)
	assert.True(t, got["azure-native:web:WebApp siteConfig.alwaysOn"].InVal)
	assert.Equal(t, Changed, got["azure-native:web:WebApp tags"].Outcome)
	assert.Equal(t, NotTested, got["azure-native:web:WebApp name"].Outcome)
	assert.Equal(t, "create_only", got["azure-native:web:WebApp reserved"].Label)
	assert.Equal(t, Changed, got["azure-native:web:WebAppSlot tags"].Outcome, "fixture 2 tags")
	_, hasAbsent := got["azure-native:web:WebAppSlot identity.type"]
	assert.False(t, hasAbsent, "absent_means is a group-1 add, not an omission")
	_, hasStorage := got["azure-native:storage:StorageAccount x"]
	assert.False(t, hasStorage, "outside the #128 types")
}
