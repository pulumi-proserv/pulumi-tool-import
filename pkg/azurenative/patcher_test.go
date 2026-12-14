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
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
)

type obj = map[string]interface{}

func compare(t *testing.T, fields *FieldData, typ string, inputs, outputs, program obj) providers.Corrections {
	t.Helper()
	p := &Patcher{Meta: testMetadata(t), Fields: fields, Version: "3.27.0"}
	c, err := p.Compare(context.Background(), providers.CompareRequest{
		Match:   providers.Match{URN: "urn:pulumi:s::p::" + typ + "::r", Type: typ},
		Inputs:  inputs,
		Outputs: outputs,
		Program: program,
	})
	require.NoError(t, err)
	return c
}

func paths(changes []providers.FieldChange) map[string]providers.FieldChange {
	out := map[string]providers.FieldChange{}
	for _, c := range changes {
		out[c.Path] = c
	}
	return out
}

func diffPaths(ds []providers.Difference) map[string]providers.Difference {
	out := map[string]providers.Difference{}
	for _, d := range ds {
		out[d.Path] = d
	}
	return out
}

func TestCompare_PrivateEndpointSubnetDefaultsAreAdded(t *testing.T) {
	t.Parallel()
	subnetID := "/subscriptions/s/resourceGroups/rg/providers/Microsoft.Network/virtualNetworks/v/subnets/pe"
	c := compare(t, nil, "azure-native:network:PrivateEndpoint",
		obj{"resourceGroupName": "rg", "subnet": obj{"id": subnetID}},
		obj{"customDnsConfigs": []interface{}{}, "subnet": obj{"id": subnetID}},
		obj{
			"resourceGroupName": "rg",
			"customDnsConfigs":  []interface{}{},
			"subnet": obj{
				"id":                                subnetID,
				"privateEndpointNetworkPolicies":    "Disabled",
				"privateLinkServiceNetworkPolicies": "Enabled",
			},
		})

	adds := paths(c.Adds)
	require.Len(t, adds, 3, "%+v", c)
	assert.Equal(t, providers.FieldChange{Path: "subnet.privateEndpointNetworkPolicies", Value: "Disabled",
		Reason: "schema-default", Evidence: "metadata"}, adds["subnet.privateEndpointNetworkPolicies"])
	assert.Equal(t, "Enabled", adds["subnet.privateLinkServiceNetworkPolicies"].Value)
	assert.Equal(t, "matches-output", adds["customDnsConfigs"].Reason)
	assert.Empty(t, c.Drops)
	assert.Empty(t, c.Differences)
	assert.True(t, c.Changed)
}

func TestCompare_VirtualNetwork(t *testing.T) {
	t.Parallel()
	c := compare(t, nil, "azure-native:network:VirtualNetwork",
		obj{
			"addressSpace":           obj{"addressPrefixes": []interface{}{"10.0.0.0/16"}},
			"subnets":                []interface{}{obj{"name": "a"}},
			"virtualNetworkPeerings": []interface{}{obj{"name": "hub"}},
			"encryption":             obj{"enabled": false, "enforcement": "AllowUnencrypted"},
			"tags":                   obj{"env": "test", "hidden-link: /app-insights-resource-id": "x"},
		},
		obj{},
		obj{
			"addressSpace":       obj{"addressPrefixes": []interface{}{"10.0.0.0/16"}},
			"enableVmProtection": false,
			"tags":               obj{"env": "test"},
		})

	adds := paths(c.Adds)
	assert.Equal(t, providers.FieldChange{Path: "enableVmProtection", Value: false,
		Reason: "schema-default", Evidence: "metadata"}, adds["enableVmProtection"])

	drops := paths(c.Drops)
	require.Len(t, drops, 2)
	assert.Equal(t, "maintain-sub-resource", drops["subnets"].Reason)
	assert.Equal(t, "metadata", drops["virtualNetworkPeerings"].Evidence)

	diffs := diffPaths(c.Differences)
	require.Len(t, diffs, 2, "%+v", c.Differences)
	assert.Equal(t, "unverified", diffs["encryption"].Why)
	assert.Equal(t, "map replaced as whole: an up removes keys the program does not declare", diffs["tags"].Why)
	assert.Equal(t, obj{"env": "test"}, diffs["tags"].Program)
}

func TestCompare_TagsAlwaysReportedEvenWhenFieldDataSaysOmitSafe(t *testing.T) {
	t.Parallel()
	fields := mustFields(t, `{"provider":"azure-native","apiVersions":{"azure-native:web:WebApp":"2025-05-01"},"fields":{"azure-native:web:WebApp":{
		"tags":{"category":"omit_safe","evidence":"test"}}}}`)
	c := compare(t, fields, "azure-native:web:WebApp",
		obj{"tags": obj{"a": "b"}}, obj{}, obj{})
	assert.Empty(t, c.Drops)
	require.Len(t, c.Differences, 1)
	assert.Equal(t, "map replaced as whole: an up removes keys the program does not declare", c.Differences[0].Why)
}

func TestCompare_NestedOmitSafeFromFieldData(t *testing.T) {
	t.Parallel()
	inputs := obj{"siteConfig": obj{"http20Enabled": false, "netFrameworkVersion": "v4.0", "alwaysOn": true}}
	program := obj{"siteConfig": obj{"alwaysOn": true}}

	without := compare(t, nil, "azure-native:web:WebApp", inputs, obj{}, program)
	assert.Empty(t, without.Drops)
	assert.ElementsMatch(t, []string{"siteConfig.http20Enabled", "siteConfig.netFrameworkVersion"},
		keys(diffPaths(without.Differences)))

	fields := mustFields(t, `{"provider":"azure-native","apiVersions":{"azure-native:web:WebApp":"2025-05-01"},"fields":{"azure-native:web:WebApp":{
		"siteConfig.http20Enabled":{"category":"omit_safe","evidence":"write-test"}}}}`)
	with := compare(t, fields, "azure-native:web:WebApp", inputs, obj{}, program)
	drops := paths(with.Drops)
	require.Len(t, drops, 1)
	assert.Equal(t, providers.FieldChange{Path: "siteConfig.http20Enabled", Value: false,
		Reason: "omit_safe", Evidence: "write-test"}, drops["siteConfig.http20Enabled"])
	assert.Equal(t, []string{"siteConfig.netFrameworkVersion"}, keys(diffPaths(with.Differences)))
}

func TestCompare_OmitChangesIsReported(t *testing.T) {
	t.Parallel()
	fields := mustFields(t, `{"provider":"azure-native","apiVersions":{"azure-native:web:WebApp":"2025-05-01"},"fields":{"azure-native:web:WebApp":{
		"siteConfig.alwaysOn":{"category":"omit_changes","evidence":"write-test"}}}}`)
	c := compare(t, fields, "azure-native:web:WebApp",
		obj{"siteConfig": obj{"alwaysOn": true}}, obj{}, obj{"siteConfig": obj{}})
	require.Len(t, c.Differences, 1)
	assert.Equal(t, "omitting changes Azure (write-test)", c.Differences[0].Why)
}

func TestCompare_AbsentMeansFromFieldData(t *testing.T) {
	t.Parallel()
	fields := mustFields(t, `{"provider":"azure-native","apiVersions":{"azure-native:web:WebAppSlot":"2025-05-01"},"fields":{"azure-native:web:WebAppSlot":{
		"identity.type":{"category":"absent_means","value":"None","evidence":"import-test"}}}}`)
	program := obj{"identity": obj{"type": "None"}}

	without := compare(t, nil, "azure-native:web:WebAppSlot", obj{}, obj{}, program)
	assert.Empty(t, without.Adds)
	require.Len(t, without.Differences, 1)
	assert.Equal(t, "program sets a value the import lacks", without.Differences[0].Why)

	with := compare(t, fields, "azure-native:web:WebAppSlot", obj{}, obj{}, program)
	require.Len(t, with.Adds, 1)
	assert.Equal(t, providers.FieldChange{Path: "identity", Value: obj{"type": "None"},
		Reason: "absent_means", Evidence: "import-test"}, with.Adds[0])
}

func TestCompare_ProgramValueThatIsNotADefaultIsADifference(t *testing.T) {
	t.Parallel()
	c := compare(t, nil, "azure-native:network:VirtualNetwork", obj{}, obj{}, obj{"enableVmProtection": true})
	assert.Empty(t, c.Adds)
	require.Len(t, c.Differences, 1)
	assert.Equal(t, true, c.Differences[0].Program)
}

func TestCompare_NumbersCompareByValue(t *testing.T) {
	t.Parallel()
	c := compare(t, nil, "azure-native:web:AppServicePlan",
		obj{}, obj{"maximumElasticWorkerCount": json.Number("1")},
		obj{"maximumElasticWorkerCount": float64(1)})
	require.Len(t, c.Adds, 1)
	assert.Equal(t, "matches-output", c.Adds[0].Reason)
}

func TestCompare_SecretsAndUnknownsAreSkipped(t *testing.T) {
	t.Parallel()
	secret := obj{"4dabf18193072939515e22adb298388d": "1b47061264138c4ac30d75fd1eb44270", "value": "x"}
	c := compare(t, nil, "azure-native:web:WebApp",
		obj{}, obj{},
		obj{"clientCertExclusionPaths": secret, "serverFarmId": "04da6b54-80e4-46f7-96ec-b56ff0331ba9"})
	assert.Empty(t, c.Adds)
	assert.Empty(t, c.Differences)
	assert.Len(t, c.Notes, 2)
}

func TestCompare_NoProgramIsNotesOnly(t *testing.T) {
	t.Parallel()
	c := compare(t, nil, "azure-native:network:VirtualNetwork", obj{"subnets": []interface{}{}}, obj{}, nil)
	assert.Empty(t, c.Adds)
	assert.Empty(t, c.Drops)
	assert.Empty(t, c.Differences)
	assert.False(t, c.Changed)
	require.Len(t, c.Notes, 1)
	assert.Contains(t, c.Notes[0], "not in the preview")
	assert.Contains(t, c.Notes[0], "--show-sames", "preview --json leaves out unchanged resources")
	assert.NotContains(t, c.Notes[0], "run \"pulumi preview --json\" and pass it")
}

func TestCompare_UnknownTypeHasNoFieldData(t *testing.T) {
	t.Parallel()
	c := compare(t, nil, "azure-native:compute:VirtualMachine", obj{}, obj{}, obj{})
	assert.True(t, c.NoFieldData)
}

func TestCompare_DoesNotMutateRequest(t *testing.T) {
	t.Parallel()
	inputs := obj{"subnets": []interface{}{}, "subnet": obj{"id": "x"}}
	program := obj{"enableVmProtection": false}
	_ = compare(t, nil, "azure-native:network:VirtualNetwork", inputs, obj{}, program)
	assert.Equal(t, obj{"subnets": []interface{}{}, "subnet": obj{"id": "x"}}, inputs)
	assert.Equal(t, obj{"enableVmProtection": false}, program)
}

func TestWriteState_InputsOnly(t *testing.T) {
	t.Parallel()
	res := obj{
		"inputs":  obj{"subnet": obj{"id": "x"}, "subnets": []interface{}{obj{}}, "siteConfig": obj{"a": 1, "b": 2}},
		"outputs": obj{"subnets": []interface{}{obj{}}},
		"__meta":  "unchanged",
	}
	c := providers.Corrections{
		Adds: []providers.FieldChange{
			{Path: "subnet.privateEndpointNetworkPolicies", Value: "Disabled"},
			{Path: "identity.type", Value: "None"},
		},
		Drops: []providers.FieldChange{{Path: "subnets"}, {Path: "siteConfig.a"}, {Path: "missing.path"}},
	}
	require.NoError(t, (&Patcher{}).WriteState(res, c))
	assert.Equal(t, obj{
		"subnet":     obj{"id": "x", "privateEndpointNetworkPolicies": "Disabled"},
		"identity":   obj{"type": "None"},
		"siteConfig": obj{"b": 2},
	}, res["inputs"])
	assert.Equal(t, obj{"subnets": []interface{}{obj{}}}, res["outputs"])
	assert.Equal(t, "unchanged", res["__meta"])
}

func TestWriteState_NoInputsCreatesThem(t *testing.T) {
	t.Parallel()
	res := obj{}
	require.NoError(t, (&Patcher{}).WriteState(res, providers.Corrections{
		Adds: []providers.FieldChange{{Path: "a", Value: 1}},
	}))
	assert.Equal(t, obj{"a": 1}, res["inputs"])
}

func mustFields(t *testing.T, s string) *FieldData {
	t.Helper()
	f, err := ParseFieldData([]byte(s))
	require.NoError(t, err)
	return f
}

func keys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func compareWithSpec(t *testing.T, fields *FieldData, spec *SpecFields, typ string, inputs, program obj,
) providers.Corrections {
	t.Helper()
	p := &Patcher{Meta: testMetadata(t), Fields: fields, Spec: spec, Version: "3.27.0"}
	c, err := p.Compare(context.Background(), providers.CompareRequest{
		Match:   providers.Match{URN: "urn:pulumi:s::p::" + typ + "::r", Type: typ},
		Inputs:  inputs,
		Program: program,
	})
	require.NoError(t, err)
	return c
}

func subnetSpec(apiVersion string) *SpecFields {
	return &SpecFields{Provider: Package, Resources: map[string]*SpecResource{
		"azure-native:network:Subnet": {
			APIVersion: apiVersion, File: "virtualNetwork.json", OperationID: "Subnets_CreateOrUpdate",
			Fields: map[string]string{"etag": SpecReadOnly, "natGateway.id": SpecReadOnly, "sharingScope": SpecCreateOnly},
		},
	}}
}

func TestCompare_SpecReadOnlyIsDroppedAndCreateOnlyReportedWithFix(t *testing.T) {
	t.Parallel()
	c := compareWithSpec(t, nil, subnetSpec("2024-05-01"), "azure-native:network:Subnet",
		obj{"resourceGroupName": "rg", "etag": "W/1", "sharingScope": "Tenant", "addressPrefix": "10.0.0.0/24"},
		obj{"resourceGroupName": "rg"})

	drops := paths(c.Drops)
	require.Contains(t, drops, "etag", "%+v", c)
	assert.Equal(t, providers.FieldChange{Path: "etag", Value: "W/1", Reason: "read_only", Evidence: "spec"}, drops["etag"])
	assert.NotContains(t, drops, "sharingScope", "create-only stays in state")

	// Phase 6c/6e: create-only fields stay in state and are reported with
	// the program change that clears them without a replacement.
	diffs := diffPaths(c.Differences)
	require.Contains(t, diffs, "sharingScope")
	assert.Contains(t, diffs["sharingScope"].Why, "create-only")
	assert.Equal(t, `set sharingScope = "Tenant" in the program to match Azure`, diffs["sharingScope"].Fix)
	assert.Equal(t, "unverified", diffs["addressPrefix"].Why)
	assert.Empty(t, diffs["addressPrefix"].Fix, "no fix for a field nobody knows matters")
}

func TestCompare_SpecAncestorCoversNestedField(t *testing.T) {
	t.Parallel()
	c := compareWithSpec(t, nil, subnetSpec("2024-05-01"), "azure-native:network:Subnet",
		obj{"natGateway": obj{"id": "/x"}},
		obj{"natGateway": obj{}})
	assert.Equal(t, "spec", paths(c.Drops)["natGateway.id"].Evidence, "%+v", c)
}

func TestCompare_SpecForOtherAPIVersionIsIgnored(t *testing.T) {
	t.Parallel()
	c := compareWithSpec(t, nil, subnetSpec("2023-09-01"), "azure-native:network:Subnet",
		obj{"etag": "W/1"}, obj{})
	assert.Empty(t, c.Drops)
	assert.Equal(t, "unverified", diffPaths(c.Differences)["etag"].Why)
}

func TestCompare_WriteTestEvidenceWinsOverSpec(t *testing.T) {
	t.Parallel()
	fields := &FieldData{APIVersions: map[string]string{"azure-native:network:Subnet": "2024-05-01"}, Fields: map[string]map[string]FieldEntry{
		"azure-native:network:Subnet": {"etag": {Category: CategoryOmitChanges, Evidence: "write-test"}},
	}}
	c := compareWithSpec(t, fields, subnetSpec("2024-05-01"), "azure-native:network:Subnet",
		obj{"etag": "W/1"}, obj{})
	assert.Empty(t, c.Drops)
	assert.Contains(t, diffPaths(c.Differences)["etag"].Why, "write-test")
}

func compareWithID(t *testing.T, typ, id string, inputs, program obj) providers.Corrections {
	t.Helper()
	p := &Patcher{Meta: testMetadata(t), Version: "3.27.0"}
	c, err := p.Compare(context.Background(), providers.CompareRequest{
		Match:   providers.Match{URN: "urn:pulumi:s::p::" + typ + "::r", Type: typ, Source: providers.ImportFileSource{ID: id}},
		Inputs:  inputs,
		Program: program,
	})
	require.NoError(t, err)
	return c
}

const subnetARMID = "/subscriptions/s/resourceGroups/rg/providers/Microsoft.Network/virtualNetworks/v/subnets/app"

// Phase 6b: import-only values Azure derives from the resource's own ID are
// dropped, with evidence "arm-id".
func TestCompare_DropsValuesDerivedFromTheARMID(t *testing.T) {
	t.Parallel()
	delegationID := subnetARMID + "/delegations/Microsoft.Web/serverFarms"
	c := compareWithID(t, "azure-native:network:Subnet", subnetARMID,
		obj{
			"subnetName": "app", "name": "app", "type": "Microsoft.Network/virtualNetworks/subnets",
			"delegations": []interface{}{obj{
				"name": "Microsoft.Web/serverFarms", "serviceName": "Microsoft.Web/serverFarms",
				"id": delegationID, "type": "Microsoft.Network/virtualNetworks/subnets/delegations",
			}},
		},
		obj{
			"subnetName":  "app",
			"delegations": []interface{}{obj{"name": "Microsoft.Web/serverFarms", "serviceName": "Microsoft.Web/serverFarms"}},
		})
	drops := paths(c.Drops)
	for _, p := range []string{"name", "type",
		"delegations[name=Microsoft.Web/serverFarms].id", "delegations[name=Microsoft.Web/serverFarms].type"} {
		require.Contains(t, drops, p, "%+v", c.Differences)
		assert.Equal(t, "derived", drops[p].Reason, p)
		assert.Equal(t, "arm-id", drops[p].Evidence, p)
	}
	assert.Empty(t, c.Differences)
}

func TestCompare_KeepsValuesThatDifferFromTheARMID(t *testing.T) {
	t.Parallel()
	c := compareWithID(t, "azure-native:network:Subnet", subnetARMID,
		obj{
			"subnetName": "app", "name": "other", "type": "Microsoft.Network/virtualNetworks",
			"delegations": []interface{}{obj{
				"name": "d", "id": "/subscriptions/s/resourceGroups/rg/providers/Microsoft.Network/elsewhere/d",
				"type": "Microsoft.Network/virtualNetworks/subnets/delegations",
			}},
		},
		obj{"subnetName": "app", "delegations": []interface{}{obj{"name": "d"}}})
	assert.Empty(t, c.Drops)
	diffs := map[string]bool{}
	for _, d := range c.Differences {
		diffs[d.Path] = true
	}
	for _, p := range []string{"name", "type", "delegations[name=d].id", "delegations[name=d].type"} {
		assert.True(t, diffs[p], p)
	}
}

// A "name" that is the resource's path parameter input is never dropped:
// without it the provider would autoname the resource and replace it.
func TestCompare_NeverDropsThePathParameterName(t *testing.T) {
	t.Parallel()
	siteID := "/subscriptions/s/resourceGroups/rg/providers/Microsoft.Web/sites/api"
	c := compareWithID(t, "azure-native:web:WebApp", siteID,
		obj{"resourceGroupName": "rg", "name": "api"}, obj{"resourceGroupName": "rg"})
	assert.NotContains(t, paths(c.Drops), "name")
}

func TestCompare_NoIDNoDerivedDrops(t *testing.T) {
	t.Parallel()
	c := compareWithID(t, "azure-native:network:Subnet", "",
		obj{"subnetName": "app", "name": "app"}, obj{"subnetName": "app"})
	assert.Empty(t, c.Drops)
}

// omit_keeps is evidence for the values a write test saw kept, and for no
// other value.
func TestCompare_OmitKeepsDropsOnlyTestedValues(t *testing.T) {
	t.Parallel()
	fields := &FieldData{APIVersions: map[string]string{"azure-native:web:WebApp": "2025-05-01"}, Fields: map[string]map[string]FieldEntry{
		"azure-native:web:WebApp": {
			"siteConfig.phpVersion":      {Category: CategoryOmitKeeps, Evidence: "write-test", Values: []interface{}{"5.6"}},
			"siteConfig.numberOfWorkers": {Category: CategoryOmitKeeps, Evidence: "write-test", Values: []interface{}{float64(1)}},
			"clientCertMode":             {Category: CategoryOmitKeeps, Evidence: "write-test", Values: []interface{}{"Required"}},
		},
	}}
	c := compare(t, fields, "azure-native:web:WebApp",
		obj{"resourceGroupName": "rg", "name": "api", "clientCertMode": "Optional",
			"siteConfig": obj{"phpVersion": "5.6", "numberOfWorkers": json.Number("1"), "alwaysOn": true}},
		obj{},
		obj{"resourceGroupName": "rg", "name": "api", "siteConfig": obj{"alwaysOn": true}})
	drops := paths(c.Drops)
	for _, p := range []string{"siteConfig.phpVersion", "siteConfig.numberOfWorkers"} {
		require.Contains(t, drops, p)
		assert.Equal(t, CategoryOmitKeeps, drops[p].Reason)
		assert.Equal(t, "write-test", drops[p].Evidence)
	}
	d, ok := diffPaths(c.Differences)["clientCertMode"]
	require.True(t, ok, "an untested value stays reported")
	assert.Contains(t, d.Why, "Required")
	assert.NotContains(t, drops, "clientCertMode")
}

func TestCompare_FieldDataForAnotherAPIVersionIsNotApplied(t *testing.T) {
	t.Parallel()
	fields := mustFields(t, `{"provider":"azure-native","apiVersions":{"azure-native:web:WebApp":"2023-12-01"},
		"fields":{"azure-native:web:WebApp":{"siteConfig.http20Enabled":{"category":"omit_safe","evidence":"write-test"}}}}`)
	c := compare(t, fields, "azure-native:web:WebApp",
		obj{"siteConfig": obj{"http20Enabled": false}}, obj{}, obj{"siteConfig": obj{}})
	assert.Empty(t, c.Drops)
	assert.Equal(t, "unverified", diffPaths(c.Differences)["siteConfig.http20Enabled"].Why)
	require.Len(t, c.Notes, 1)
	assert.Contains(t, c.Notes[0], "field data is for API version 2023-12-01")
	assert.Contains(t, c.Notes[0], "2025-05-01")
}

func TestCompare_FixForTagsTheProgramLacks(t *testing.T) {
	t.Parallel()
	c := compare(t, nil, "azure-native:web:WebApp",
		obj{"tags": obj{"env": "test", "hidden-link: /x": "/subscriptions/s/c", "owner": "a"}}, obj{},
		obj{"tags": obj{"env": "test", "owner": "b"}})
	d := diffPaths(c.Differences)["tags"]
	assert.Equal(t, "map replaced as whole: an up removes keys the program does not declare", d.Why)
	assert.Equal(t, `add tags["hidden-link: /x"] = "/subscriptions/s/c"; set tags["owner"] = "a" in the program to match Azure`, d.Fix)

	c = compare(t, nil, "azure-native:web:WebApp", obj{"tags": obj{"env": "test"}}, obj{}, obj{})
	assert.Equal(t, `set tags = {"env":"test"} in the program to match Azure`, diffPaths(c.Differences)["tags"].Fix)
}

func TestCompare_FixForOmitChangesAndUnmatchedElements(t *testing.T) {
	t.Parallel()
	fields := mustFields(t, `{"provider":"azure-native","apiVersions":{"azure-native:network:VirtualNetwork":"2024-05-01"},
		"fields":{"azure-native:network:VirtualNetwork":{"enableDdosProtection":{"category":"omit_changes","evidence":"write-test"}}}}`)
	c := compare(t, fields, "azure-native:network:VirtualNetwork",
		obj{"enableDdosProtection": true, "subnets": arr{obj{"name": "a"}, obj{"name": "b", "addressPrefix": "10.0.1.0/24"}}},
		obj{},
		obj{"subnets": arr{obj{"name": "a"}}})
	diffs := diffPaths(c.Differences)
	assert.Equal(t, "set enableDdosProtection = true in the program to match Azure", diffs["enableDdosProtection"].Fix)
	// An imported element the program lacks may be one Azure adds and keeps
	// on its own (an implicit "Deny all" rule), so it gets no fix.
	assert.Equal(t, "imported element the program lacks", diffs["subnets[name=b]"].Why)
	assert.Empty(t, diffs["subnets[name=b]"].Fix)
}

// match narrows an omit_keeps comparison to the named subfields, for an
// object whose other subfields are free text Azure sets.
func TestCompare_OmitKeepsMatchesNamedSubfields(t *testing.T) {
	t.Parallel()
	const typ = "azure-native:network:PrivateEndpoint"
	fields := &FieldData{APIVersions: map[string]string{typ: "2024-05-01"}, Fields: map[string]map[string]FieldEntry{
		typ: {"privateLinkServiceConnections[].privateLinkServiceConnectionState": {
			Category: CategoryOmitKeeps, Evidence: "write-test", Match: []string{"status"},
			Values: []interface{}{map[string]interface{}{"actionsRequired": "None", "description": "Auto-Approved", "status": "Approved"}}}},
	}}
	conn := func(status, desc string) obj {
		return obj{"name": "c", "privateLinkServiceId": "/x",
			"privateLinkServiceConnectionState": obj{"actionsRequired": "None", "description": desc, "status": status}}
	}
	program := obj{"privateLinkServiceConnections": []interface{}{obj{"name": "c", "privateLinkServiceId": "/x"}}}

	c := compare(t, fields, typ, obj{"privateLinkServiceConnections": []interface{}{conn("Approved", "")}}, obj{}, program)
	assert.Contains(t, paths(c.Drops), "privateLinkServiceConnections[name=c].privateLinkServiceConnectionState",
		"status matches; description is not compared")

	c = compare(t, fields, typ, obj{"privateLinkServiceConnections": []interface{}{conn("Pending", "")}}, obj{}, program)
	d, ok := diffPaths(c.Differences)["privateLinkServiceConnections[name=c].privateLinkServiceConnectionState"]
	require.True(t, ok, "another status stays reported")
	assert.Contains(t, d.Why, "untested value")
}

// Azure appends a catch-all access rule to a site's restrictions: "Deny all"
// when there are Allow rules. An update that leaves it out keeps it, so it is
// dropped from state when it is exactly Azure's rule, and reported otherwise.
func TestCompare_ImplicitAccessRuleDropped(t *testing.T) {
	t.Parallel()
	allow := obj{"name": "Allow_x", "action": "Allow", "ipAddress": "10.0.0.0/8", "priority": 300.0}
	deny := obj{"name": "Deny all", "action": "Deny", "description": "Deny all access",
		"ipAddress": "Any", "priority": 2147483647.0}
	for _, field := range []string{"ipSecurityRestrictions", "scmIpSecurityRestrictions"} {
		c := compare(t, nil, "azure-native:web:WebApp",
			obj{"siteConfig": obj{field: arr{allow, deny}}}, obj{},
			obj{"siteConfig": obj{field: arr{allow}}})
		path := "siteConfig." + field + "[name=Deny all]"
		assert.Contains(t, paths(c.Drops), path, field)
		assert.NotContains(t, diffPaths(c.Differences), path, field)
	}

	// State read with UseNumber holds the priority as a json.Number.
	numbered := obj{"name": "Deny all", "action": "Deny", "ipAddress": "Any", "priority": json.Number("2147483647")}
	c := compare(t, nil, "azure-native:web:WebApp",
		obj{"siteConfig": obj{"ipSecurityRestrictions": arr{allow, numbered}}}, obj{},
		obj{"siteConfig": obj{"ipSecurityRestrictions": arr{allow}}})
	assert.Contains(t, paths(c.Drops), "siteConfig.ipSecurityRestrictions[name=Deny all]", "json.Number priority")

	custom := obj{"name": "Deny all", "action": "Deny", "ipAddress": "10.1.0.0/16", "priority": 2147483647.0}
	c = compare(t, nil, "azure-native:web:WebApp",
		obj{"siteConfig": obj{"ipSecurityRestrictions": arr{allow, custom}}}, obj{},
		obj{"siteConfig": obj{"ipSecurityRestrictions": arr{allow}}})
	assert.Contains(t, diffPaths(c.Differences), "siteConfig.ipSecurityRestrictions[name=Deny all]",
		"a rule that is not Azure's own is reported")
}

func TestWriteState_DropsArrayElement(t *testing.T) {
	t.Parallel()
	res := map[string]interface{}{"inputs": map[string]interface{}{"siteConfig": map[string]interface{}{
		"ipSecurityRestrictions": []interface{}{
			map[string]interface{}{"name": "Allow_x"}, map[string]interface{}{"name": "Deny all"}}}}}
	p := &Patcher{}
	require.NoError(t, p.WriteState(res, providers.Corrections{Drops: []providers.FieldChange{
		{Path: "siteConfig.ipSecurityRestrictions[name=Deny all]"}}}))
	assert.Equal(t, []interface{}{map[string]interface{}{"name": "Allow_x"}},
		res["inputs"].(map[string]interface{})["siteConfig"].(map[string]interface{})["ipSecurityRestrictions"])
}

// Azure builds a web app's publishing user name from its ARM ID, so an
// import-only copy of it is dropped when it matches, and reported otherwise.
func TestCompare_DropsDerivedPublishingUsername(t *testing.T) {
	t.Parallel()
	siteID := "/subscriptions/s/resourceGroups/rg/providers/Microsoft.Web/sites/api"
	cases := []struct {
		name, typ, id, value string
		drop                 bool
	}{
		{"site", "azure-native:web:WebApp", siteID, "$api", true},
		{"slot", "azure-native:web:WebAppSlot", siteID + "/slots/staging", "$api__staging", true},
		{"slot given the site's value", "azure-native:web:WebAppSlot", siteID + "/slots/staging", "$api", false},
		{"other value", "azure-native:web:WebApp", siteID, "$someone", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := compareWithID(t, tc.typ, tc.id,
				obj{"siteConfig": obj{"alwaysOn": true, "publishingUsername": tc.value}},
				obj{"siteConfig": obj{"alwaysOn": true}})
			const p = "siteConfig.publishingUsername"
			if tc.drop {
				require.Contains(t, paths(c.Drops), p, "%+v", c.Differences)
				assert.Equal(t, "derived", paths(c.Drops)[p].Reason)
				assert.Equal(t, "arm-id", paths(c.Drops)[p].Evidence)
				return
			}
			assert.NotContains(t, paths(c.Drops), p)
			assert.Contains(t, diffPaths(c.Differences), p)
		})
	}
}
