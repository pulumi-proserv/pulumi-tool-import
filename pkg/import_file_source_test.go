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
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/azurenative"
)

type fixtureLoader struct{ m *azurenative.Metadata }

func (l fixtureLoader) Load(v string) (*azurenative.Metadata, error) {
	if v != "3.27.0" {
		return nil, fmt.Errorf("no metadata for %s", v)
	}
	return l.m, nil
}

func azureNativeTestStrategy(t *testing.T) *azurenative.Strategy {
	t.Helper()
	data, err := os.ReadFile("azurenative/testdata/metadata-3.27.0-subset.json")
	require.NoError(t, err)
	m, err := azurenative.Parse(data)
	require.NoError(t, err)
	fields, err := azurenative.LoadFieldData("../data/azure-native-import-diff-fields.json")
	require.NoError(t, err)
	return &azurenative.Strategy{Loader: fixtureLoader{m}, Fields: fields, SubscriptionID: "sub"}
}

const anStack = "urn:pulumi:dev::app::"

func anPreview(t *testing.T, steps ...map[string]interface{}) *PreviewDigest {
	t.Helper()
	data, err := json.Marshal(map[string]interface{}{"steps": steps})
	require.NoError(t, err)
	d, err := ParsePreviewJSON(data)
	require.NoError(t, err)
	return d
}

func step(urn string, inputs map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{"op": "create", "urn": urn, "newState": map[string]interface{}{"urn": urn, "inputs": inputs}}
}

func TestResolveImportFileIDs_AzureNative(t *testing.T) {
	t.Parallel()
	importFile := &ImportFile{Resources: []ImportEntry{
		{Type: "pulumi:providers:azure-native", Name: "workload"},
		{Type: "example:networking:Network", Name: "net", Component: true},
		{Type: "azure-native:network:Subnet", Name: "app", Parent: "vnet"},
		{Type: "azure-native:network:VirtualNetwork", Name: "vnet", Parent: "net", ID: "<PLACEHOLDER>"},
		{Type: "azure-native:web:WebApp", Name: "api", ID: "/subscriptions/sub/resourceGroups/rg/providers/Microsoft.Web/sites/api-1"},
		{Type: "azure-native:web:WebAppSlot", Name: "staging", Parent: "api"},
		{Type: "gcp:storage/bucket:Bucket", Name: "b"},
	}}
	preview := anPreview(t,
		step(anStack+"example:networking:Network$azure-native:network:VirtualNetwork::vnet",
			map[string]interface{}{"resourceGroupName": "rg", "virtualNetworkName": "vnet-1"}),
		step(anStack+"example:networking:Network$azure-native:network:VirtualNetwork$azure-native:network:Subnet::app",
			map[string]interface{}{"subnetName": "snet-app"}),
		step(anStack+"azure-native:web:WebAppSlot::staging", map[string]interface{}{"slot": "staging"}),
	)

	res := ResolveImportFileIDs(importFile, preview, NewImportFileRegistry(azureNativeTestStrategy(t)),
		map[string]string{"azure-native": "3.27.0"})

	assert.Equal(t, "/subscriptions/sub/resourceGroups/rg/providers/Microsoft.Network/virtualNetworks/vnet-1/subnets/snet-app",
		importFile.Resources[2].ID, "subnet takes the VNet name and group from its resolved parent ID")
	assert.Equal(t, "/subscriptions/sub/resourceGroups/rg/providers/Microsoft.Network/virtualNetworks/vnet-1",
		importFile.Resources[3].ID)
	assert.Equal(t, "/subscriptions/sub/resourceGroups/rg/providers/Microsoft.Web/sites/api-1/slots/staging",
		importFile.Resources[5].ID)
	assert.Empty(t, importFile.Resources[6].ID)
	assert.Empty(t, importFile.Resources[0].ID, "a provider entry needs no import ID")
	assert.Equal(t, 3, res.Filled)
	assert.Equal(t, 1, res.AlreadySet)
	assert.Equal(t, 1, res.Unresolved)
	assert.Equal(t, []string{"gcp:storage/bucket:Bucket b: gcp import IDs not supported; supply them in the import file"},
		res.Unsupported)
}

func TestResolveImportFileIDs_SiblingThroughPropertyDependency(t *testing.T) {
	t.Parallel()
	// The subnet is listed before its VNet and is not its child: both sit
	// under a component, and the VNet name is an unknown output of it.
	importFile := &ImportFile{Resources: []ImportEntry{
		{Type: "example:networking:Network", Name: "net", Component: true},
		{Type: "azure-native:network:Subnet", Name: "net-app", Parent: "net"},
		{Type: "azure-native:network:VirtualNetwork", Name: "net-vnet", Parent: "net"},
	}}
	vnetURN := anStack + "example:networking:Network$azure-native:network:VirtualNetwork::net-vnet"
	subnet := step(anStack+"example:networking:Network$azure-native:network:Subnet::net-app",
		map[string]interface{}{"resourceGroupName": "rg", "subnetName": "snet-app",
			"virtualNetworkName": "04da6b54-80e4-46f7-96ec-b56ff0331ba9"})
	subnet["newState"].(map[string]interface{})["propertyDependencies"] = map[string]interface{}{
		"virtualNetworkName": []interface{}{vnetURN},
	}
	preview := anPreview(t,
		step(vnetURN, map[string]interface{}{"resourceGroupName": "rg", "virtualNetworkName": "vnet-1"}),
		subnet)

	res := ResolveImportFileIDs(importFile, preview, NewImportFileRegistry(azureNativeTestStrategy(t)),
		map[string]string{"azure-native": "3.27.0"})

	assert.Equal(t, "/subscriptions/sub/resourceGroups/rg/providers/Microsoft.Network/virtualNetworks/vnet-1/subnets/snet-app",
		importFile.Resources[1].ID)
	assert.Equal(t, 2, res.Filled, res.Notes)
}

func TestPatchStateFromPreview_ExplicitProviderImportedWithoutInputs(t *testing.T) {
	t.Parallel()
	// pulumi import records an explicit provider with no inputs; its
	// version and config come only from the program.
	provURN := anStack + "pulumi:providers:azure-native::workload"
	peURN := anStack + "azure-native:network:PrivateEndpoint::pe"
	state := map[string]interface{}{"version": 3, "deployment": map[string]interface{}{"resources": []interface{}{
		map[string]interface{}{"urn": provURN, "type": "pulumi:providers:azure-native", "custom": true, "id": "p1"},
		map[string]interface{}{"urn": peURN, "type": "azure-native:network:PrivateEndpoint", "custom": true,
			"id": "/x", "provider": provURN + "::p1",
			"inputs":  map[string]interface{}{"resourceGroupName": "rg"},
			"outputs": map[string]interface{}{"customDnsConfigs": []interface{}{}}},
	}}}
	stateData, err := json.Marshal(state)
	require.NoError(t, err)
	preview := anPreview(t,
		step(provURN, map[string]interface{}{"version": "3.27.0", "location": "eastus2", "subscriptionId": "sub"}),
		step(peURN, map[string]interface{}{"resourceGroupName": "rg", "customDnsConfigs": []interface{}{}}),
	)

	out, result, err := PatchStateFromPreview(stateData, preview, NewImportFileRegistry(azureNativeTestStrategy(t)))
	require.NoError(t, err)

	var patched map[string]interface{}
	require.NoError(t, json.Unmarshal(out, &patched))
	res := patched["deployment"].(map[string]interface{})["resources"].([]interface{})
	assert.Equal(t, map[string]interface{}{"version": "3.27.0", "location": "eastus2", "subscriptionId": "sub"},
		res[0].(map[string]interface{})["inputs"])
	assert.Equal(t, []interface{}{}, res[1].(map[string]interface{})["inputs"].(map[string]interface{})["customDnsConfigs"])
	assert.Equal(t, 2, result.Patched)
}

func TestPatchStateFromPreview_AzureNative(t *testing.T) {
	t.Parallel()
	peURN := anStack + "example:pe:PrivateEndpoint$azure-native:network:PrivateEndpoint::pe"
	compURN := anStack + "example:pe:PrivateEndpoint::pe"
	provURN := anStack + "pulumi:providers:azure-native::default_3_27_0"
	subnetID := "/subscriptions/sub/resourceGroups/rg/providers/Microsoft.Network/virtualNetworks/v/subnets/pe"
	state := map[string]interface{}{"version": 3, "deployment": map[string]interface{}{"resources": []interface{}{
		map[string]interface{}{"urn": provURN, "type": "pulumi:providers:azure-native", "custom": true,
			"inputs": map[string]interface{}{"version": "3.27.0"}},
		map[string]interface{}{"urn": compURN, "type": "example:pe:PrivateEndpoint", "custom": false},
		map[string]interface{}{"urn": peURN, "type": "azure-native:network:PrivateEndpoint", "custom": true,
			"id": "/x", "provider": provURN + "::abc",
			"inputs": map[string]interface{}{
				"resourceGroupName":          "rg",
				"subnet":                     map[string]interface{}{"id": subnetID},
				"customNetworkInterfaceName": "pe-nic",
				"tags":                       map[string]interface{}{"hidden-link": "x"},
			},
			"outputs": map[string]interface{}{"customDnsConfigs": []interface{}{}},
		},
	}}}
	stateData, err := json.Marshal(state)
	require.NoError(t, err)
	preview := anPreview(t,
		step(compURN, map[string]interface{}{"subnetId": subnetID}),
		step(peURN, map[string]interface{}{
			"resourceGroupName": "rg",
			"customDnsConfigs":  []interface{}{},
			"subnet": map[string]interface{}{"id": subnetID,
				"privateEndpointNetworkPolicies": "Disabled", "privateLinkServiceNetworkPolicies": "Enabled"},
		}),
	)

	out, result, err := PatchStateFromPreview(stateData, preview, NewImportFileRegistry(azureNativeTestStrategy(t)))
	require.NoError(t, err)

	var patched map[string]interface{}
	require.NoError(t, json.Unmarshal(out, &patched))
	resources := patched["deployment"].(map[string]interface{})["resources"].([]interface{})
	pe := resources[2].(map[string]interface{})
	assert.Equal(t, map[string]interface{}{
		"resourceGroupName": "rg",
		"customDnsConfigs":  []interface{}{},
		"subnet": map[string]interface{}{"id": subnetID,
			"privateEndpointNetworkPolicies": "Disabled", "privateLinkServiceNetworkPolicies": "Enabled"},
		"tags": map[string]interface{}{"hidden-link": "x"},
	}, pe["inputs"])
	assert.Equal(t, map[string]interface{}{"customDnsConfigs": []interface{}{}}, pe["outputs"])

	comp := resources[1].(map[string]interface{})
	assert.Equal(t, map[string]interface{}{"subnetId": subnetID}, comp["inputs"])

	assert.Equal(t, 2, result.Patched)
	require.Len(t, result.Resources, 2)
	report := result.Resources[0]
	assert.Equal(t, peURN, report.URN)
	assert.Len(t, report.Adds, 3)
	require.Len(t, report.Drops, 1)
	assert.Equal(t, "customNetworkInterfaceName", report.Drops[0].Path)
	require.Len(t, report.Differences, 1)
	assert.Equal(t, "tags", report.Differences[0].Path)
}

func TestNewAzureNativeStrategy_LoadsSpecFields(t *testing.T) {
	t.Parallel()
	s, err := NewAzureNativeStrategy("../data/azure-native-import-diff-fields.json",
		"../data/azure-native-spec-fields.json", "")
	require.NoError(t, err)
	require.NotNil(t, s.Fields)
	require.NotNil(t, s.Spec)
	assert.Contains(t, s.Spec.Resources, "azure-native:web:WebApp")

	_, err = NewAzureNativeStrategy("", "testdata/does-not-exist.json", "")
	assert.Error(t, err)
}
