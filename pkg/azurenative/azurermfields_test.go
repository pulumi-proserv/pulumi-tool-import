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
	"context"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
)

func subnetAzurerm(apiVersion string) *AzurermFields {
	f := &AzurermFields{Provider: Package, Resources: map[string]*AzurermFieldsEntry{
		"azure-native:network:Subnet": {
			APIVersion: apiVersion, Azurerm: []string{"azurerm_subnet"},
			NotRecorded: map[string]string{
				"etag":                           "not read",
				"sharingScope":                   "not read",
				"privateEndpointNetworkPolicies": "output only (azurerm_subnet:x)",
				"delegations[].actions":          "not read",
				"tags":                           "not read",
			},
		},
	}}
	f.Azurerm.Version = "v4.81.0"
	return f
}

func compareWithAzurerm(t *testing.T, fields *FieldData, spec *SpecFields, az *AzurermFields, inputs, program obj,
) providers.Corrections {
	t.Helper()
	typ := "azure-native:network:Subnet"
	p := &Patcher{Meta: testMetadata(t), Fields: fields, Spec: spec, Azurerm: az, Version: "3.27.0"}
	c, err := p.Compare(context.Background(), providers.CompareRequest{
		Match:   providers.Match{URN: "urn:pulumi:s::p::" + typ + "::r", Type: typ},
		Inputs:  inputs,
		Program: program,
	})
	require.NoError(t, err)
	return c
}

// azurerm evidence only labels a field: what azurerm's import records says
// nothing about whether Azure keeps the value when azure-native's update
// leaves it out, so the field stays a difference.
func TestCompare_AzurermNotRecordedIsLabelledNotDropped(t *testing.T) {
	t.Parallel()
	c := compareWithAzurerm(t, nil, nil, subnetAzurerm("2024-05-01"),
		obj{"etag": "W/1", "addressPrefix": "10.0.0.0/24"}, obj{})
	assert.Empty(t, c.Drops)
	diffs := diffPaths(c.Differences)
	assert.Equal(t, "unverified; a pulumi-azure import would not record it (azurerm v4.81.0: not read)",
		diffs["etag"].Why, "%+v", c)
	assert.Equal(t, "unverified", diffs["addressPrefix"].Why, "azurerm records it")
}

func TestCompare_AzurermCoversArrayElementFields(t *testing.T) {
	t.Parallel()
	c := compareWithAzurerm(t, nil, nil, subnetAzurerm("2024-05-01"),
		obj{"delegations": []interface{}{obj{"name": "d", "actions": []interface{}{"a"}}}},
		obj{"delegations": []interface{}{obj{"name": "d"}}})
	assert.Empty(t, c.Drops)
	assert.Contains(t, diffPaths(c.Differences)["delegations[name=d].actions"].Why,
		"a pulumi-azure import would not record it", "%+v", c)
}

func TestCompare_AzurermForOtherAPIVersionIsIgnored(t *testing.T) {
	t.Parallel()
	c := compareWithAzurerm(t, nil, nil, subnetAzurerm("2023-09-01"), obj{"etag": "W/1"}, obj{})
	assert.Empty(t, c.Drops)
	assert.Equal(t, "unverified", diffPaths(c.Differences)["etag"].Why)
}

// Maps, write tests and spec classes all come before azurerm: tags stay a
// difference, an omit_changes field stays, and create-only keeps its fix.
func TestCompare_AzurermIsTheLastEvidence(t *testing.T) {
	t.Parallel()
	fields := &FieldData{APIVersions: map[string]string{"azure-native:network:Subnet": "2024-05-01"},
		Fields: map[string]map[string]FieldEntry{
			"azure-native:network:Subnet": {"etag": {Category: CategoryOmitChanges, Evidence: "write-test"}},
		}}
	c := compareWithAzurerm(t, fields, subnetSpec("2024-05-01"), subnetAzurerm("2024-05-01"),
		obj{"etag": "W/1", "sharingScope": "Tenant", "privateEndpointNetworkPolicies": "Disabled"},
		obj{})
	drops, diffs := paths(c.Drops), diffPaths(c.Differences)
	assert.NotContains(t, drops, "etag")
	assert.Contains(t, diffs["etag"].Why, "write-test")
	assert.NotContains(t, drops, "sharingScope")
	assert.Contains(t, diffs["sharingScope"].Why, "create-only")
	assert.NotContains(t, drops, "privateEndpointNetworkPolicies")
	assert.Contains(t, diffs["privateEndpointNetworkPolicies"].Why,
		"azurerm v4.81.0: output only (azurerm_subnet:x)")
}

func TestAzurermFieldsRepoData(t *testing.T) {
	t.Parallel()
	_, file, _, _ := runtime.Caller(0)
	f, err := LoadAzurermFields(filepath.Join(filepath.Dir(file), "..", "..", "data", "azure-native-azurerm-fields.json"))
	require.NoError(t, err)
	// The fields that changed Azure when left out in write tests must never
	// be dropped by this data.
	for _, c := range []struct{ typ, path string }{
		{"azure-native:web:WebApp", "tags"},
		{"azure-native:web:WebAppSlot", "tags"},
		{"azure-native:network:VirtualNetwork", "encryption"},
		{"azure-native:network:VirtualNetwork", "encryption.enabled"},
	} {
		e := f.Resources[c.typ]
		require.NotNil(t, e, c.typ)
		_, ok := f.Lookup(c.typ, e.APIVersion, c.path)
		assert.False(t, ok, "%s %s", c.typ, c.path)
	}
}
