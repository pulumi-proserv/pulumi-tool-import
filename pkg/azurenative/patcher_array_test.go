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

package azurenative

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
)

type arr = []interface{}

func TestCompare_ArrayElementsMatchByName(t *testing.T) {
	t.Parallel()
	// The program lists the subnets in a different order from the import.
	c := compare(t, nil, "azure-native:network:VirtualNetwork",
		obj{"subnets": arr{
			obj{"name": "b", "addressPrefix": "10.0.2.0/24", "provisioningState": "Succeeded"},
			obj{"name": "a", "addressPrefix": "10.0.1.0/24"},
		}},
		obj{},
		obj{"subnets": arr{
			obj{"name": "a", "addressPrefix": "10.0.1.0/24", "privateEndpointNetworkPolicies": "Disabled"},
			obj{"name": "b", "addressPrefix": "10.0.2.0/24"},
		}})

	assert.Equal(t, []providers.FieldChange{{Path: "subnets[name=a].privateEndpointNetworkPolicies",
		Value: "Disabled", Reason: "schema-default", Evidence: "metadata"}}, c.Adds)
	assert.Empty(t, c.Drops)
	assert.Equal(t, []providers.Difference{{Path: "subnets[name=b].provisioningState",
		Imported: "Succeeded", Why: "unverified"}}, c.Differences)
}

func TestCompare_ArrayElementsWithoutKeysMatchByIndex(t *testing.T) {
	t.Parallel()
	c := compare(t, nil, "azure-native:network:Subnet",
		obj{"serviceEndpoints": arr{obj{"service": "Microsoft.Storage", "locations": arr{"westeurope"},
			"provisioningState": "Succeeded"}}},
		obj{},
		obj{"serviceEndpoints": arr{obj{"service": "Microsoft.Storage", "locations": arr{"westeurope"}}}})

	assert.Empty(t, c.Adds)
	assert.Equal(t, []providers.Difference{{Path: "serviceEndpoints[0].provisioningState",
		Imported: "Succeeded", Why: "unverified"}}, c.Differences)
}

func TestCompare_UnmatchedArrayElementsAreReported(t *testing.T) {
	t.Parallel()
	c := compare(t, nil, "azure-native:network:VirtualNetwork",
		obj{"subnets": arr{obj{"name": "a"}, obj{"name": "gone"}}},
		obj{},
		obj{"subnets": arr{obj{"name": "a"}, obj{"name": "new"}}})

	assert.Empty(t, c.Adds)
	assert.Empty(t, c.Drops)
	diffs := diffPaths(c.Differences)
	require.Len(t, diffs, 2, "%+v", c.Differences)
	assert.Equal(t, "imported element the program lacks", diffs["subnets[name=gone]"].Why)
	assert.Equal(t, "program element the import lacks", diffs["subnets[name=new]"].Why)
}

func TestCompare_ArrayElementAddsMatchOutputsElement(t *testing.T) {
	t.Parallel()
	id := "/subscriptions/s/resourceGroups/rg/providers/Microsoft.Network/virtualNetworks/v/subnets/a"
	c := compare(t, nil, "azure-native:network:VirtualNetwork",
		obj{"subnets": arr{obj{"id": id, "name": "a"}}},
		obj{"subnets": arr{obj{"id": id, "name": "a", "addressPrefix": "10.0.1.0/24"}}},
		obj{"subnets": arr{obj{"id": id, "name": "a", "addressPrefix": "10.0.1.0/24"}}})

	assert.Equal(t, []providers.FieldChange{{Path: "subnets[name=a].addressPrefix",
		Value: "10.0.1.0/24", Reason: "matches-output", Evidence: "outputs"}}, c.Adds)
}

func TestCompare_ArrayFieldDataUsesElementWildcard(t *testing.T) {
	t.Parallel()
	f := mustFields(t, `{"provider":"azure-native","apiVersions":{"azure-native:network:VirtualNetwork":"2024-05-01"},"fields":{
		"azure-native:network:VirtualNetwork":{"subnets[].provisioningState":{"category":"omit_safe","evidence":"test"}}}}`)
	c := compare(t, f, "azure-native:network:VirtualNetwork",
		obj{"subnets": arr{obj{"name": "a", "provisioningState": "Succeeded"}}},
		obj{},
		obj{"subnets": arr{obj{"name": "a"}}})

	assert.Equal(t, []providers.FieldChange{{Path: "subnets[name=a].provisioningState", Value: "Succeeded",
		Reason: CategoryOmitSafe, Evidence: "test"}}, c.Drops)
}

func TestWriteState_ArraySelectors(t *testing.T) {
	t.Parallel()
	id := "/subscriptions/s/providers/Microsoft.Network/x"
	res := obj{"inputs": obj{
		"subnets": arr{obj{"name": "b", "x": 1}, obj{"name": "a", "x": 2}},
		"rules":   arr{obj{"id": id}},
		"eps":     arr{obj{"service": "s", "provisioningState": "Succeeded"}},
	}}
	require.NoError(t, (&Patcher{}).WriteState(res, providers.Corrections{
		Adds: []providers.FieldChange{
			{Path: "subnets[name=a].privateEndpointNetworkPolicies", Value: "Disabled"},
			{Path: "rules[id=" + id + "].priority", Value: 100},
			{Path: "subnets[name=missing].x", Value: 3},
		},
		Drops: []providers.FieldChange{{Path: "eps[0].provisioningState"}, {Path: "subnets[name=b].x"}},
	}))
	assert.Equal(t, obj{
		"subnets": arr{obj{"name": "b"}, obj{"name": "a", "x": 2, "privateEndpointNetworkPolicies": "Disabled"}},
		"rules":   arr{obj{"id": id, "priority": 100}},
		"eps":     arr{obj{"service": "s"}},
	}, res["inputs"])
}

func TestPropertyAt_ElementWildcard(t *testing.T) {
	t.Parallel()
	m := testMetadata(t)
	props := m.Resource("azure-native:network:VirtualNetwork").InputProperties()
	p := propertyAt(m, props, "subnets[].privateEndpointNetworkPolicies")
	require.NotNil(t, p)
	assert.Equal(t, "Disabled", p.Default)
}
