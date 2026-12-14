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
)

func TestClassifyOmissions(t *testing.T) {
	t.Parallel()
	meta := testMetadata(t)
	before := obj{
		"privateEndpointNetworkPolicies":    "Enabled", // default is Disabled
		"privateLinkServiceNetworkPolicies": "Enabled", // equals the default
		"defaultOutboundAccess":             false,
		"delegations":                       []interface{}{obj{"name": "d"}},
		"natGateway":                        obj{"id": "/ng"},
	}
	after := obj{
		"privateEndpointNetworkPolicies":    "Enabled",
		"privateLinkServiceNetworkPolicies": "Enabled",
		"defaultOutboundAccess":             true,
		"natGateway":                        obj{"id": "/ng"},
	}
	got := ClassifyOmissions(meta, "azure-native:network:Subnet", []string{
		"privateEndpointNetworkPolicies", "privateLinkServiceNetworkPolicies",
		"defaultOutboundAccess", "delegations", "natGateway.id", "sharingScope",
	}, before, after, "run-1")
	assert.Equal(t, "2024-05-01", got.APIVersion, "entries go under apiVersions for this type")

	assert.Equal(t, map[string]FieldEntry{
		// a non-default value Azure kept: it is not resetting the field
		"privateEndpointNetworkPolicies": {Category: CategoryOmitSafe, Evidence: "write-test",
			Note: "run-1: unchanged after omission; Enabled is not the schema default"},
		// equal to the default: a reset would look the same, so the
		// evidence covers this value only
		"privateLinkServiceNetworkPolicies": {Category: CategoryOmitKeeps, Evidence: "write-test",
			Values: []interface{}{"Enabled"}, Note: "run-1: unchanged after omission; equals the schema default"},
		// no known default: as above
		"natGateway.id": {Category: CategoryOmitKeeps, Evidence: "write-test",
			Values: []interface{}{"/ng"}, Note: "run-1: unchanged after omission; no schema default to compare"},
		"defaultOutboundAccess": {Category: CategoryOmitChanges, Evidence: "write-test",
			Note: "run-1: false before, true after omission"},
		"delegations": {Category: CategoryOmitChanges, Evidence: "write-test",
			Note: `run-1: [{"name":"d"}] before, absent after omission`},
	}, got.Entries)
	assert.Equal(t, map[string]string{
		"sharingScope": "absent before the run",
	}, got.Inconclusive)
}

// A default value that omission changed is still omit_changes.
func TestClassifyOmissions_ChangedDefaultIsOmitChanges(t *testing.T) {
	t.Parallel()
	got := ClassifyOmissions(testMetadata(t), "azure-native:network:Subnet",
		[]string{"privateLinkServiceNetworkPolicies"},
		obj{"privateLinkServiceNetworkPolicies": "Enabled"},
		obj{"privateLinkServiceNetworkPolicies": "Disabled"}, "run-2")
	assert.Equal(t, CategoryOmitChanges, got.Entries["privateLinkServiceNetworkPolicies"].Category)
	assert.Empty(t, got.Inconclusive)
}

// Candidates from the compare can name array elements by key or position.
func TestClassifyOmissions_ElementPaths(t *testing.T) {
	t.Parallel()
	deny := obj{"name": "Deny all", "action": "Deny", "priority": 2147483647}
	before := obj{"siteConfig": obj{"ipSecurityRestrictions": []interface{}{
		obj{"name": "Allow_APIM", "action": "Allow"}, deny}}}
	after := obj{"siteConfig": obj{"ipSecurityRestrictions": []interface{}{
		obj{"name": "Allow_APIM", "action": "Allow"}}}}
	got := ClassifyOmissions(testMetadata(t), "azure-native:web:WebApp", []string{
		"siteConfig.ipSecurityRestrictions[name=Deny all]",
		"siteConfig.ipSecurityRestrictions[0].action",
		"siteConfig.ipSecurityRestrictions[name=Nope]",
	}, before, after, "run-3")
	assert.Equal(t, CategoryOmitChanges, got.Entries["siteConfig.ipSecurityRestrictions[]"].Category,
		"the element is gone after omission; entries use the [] form field data is looked up by")
	assert.Equal(t, CategoryOmitKeeps, got.Entries["siteConfig.ipSecurityRestrictions[].action"].Category)
	assert.Equal(t, []interface{}{"Allow"}, got.Entries["siteConfig.ipSecurityRestrictions[].action"].Values)
	assert.NotContains(t, got.Entries, "siteConfig.ipSecurityRestrictions[0].action")
	assert.Equal(t, "absent before the run", got.Inconclusive["siteConfig.ipSecurityRestrictions[name=Nope]"])
}

// Elements that share a [] path combine: kept values add up, and any change
// makes the field omit_changes.
func TestClassifyOmissions_ElementsCombine(t *testing.T) {
	t.Parallel()
	before := obj{"subnets": []interface{}{
		obj{"name": "a", "privateEndpointNetworkPolicies": "Disabled", "defaultOutboundAccess": true},
		obj{"name": "b", "privateEndpointNetworkPolicies": "Enabled", "defaultOutboundAccess": true}}}
	after := obj{"subnets": []interface{}{
		obj{"name": "a", "privateEndpointNetworkPolicies": "Disabled", "defaultOutboundAccess": false},
		obj{"name": "b", "privateEndpointNetworkPolicies": "Enabled", "defaultOutboundAccess": true}}}
	got := ClassifyOmissions(testMetadata(t), "azure-native:network:VirtualNetwork", []string{
		"subnets[name=a].privateEndpointNetworkPolicies", "subnets[name=b].privateEndpointNetworkPolicies",
		"subnets[name=b].defaultOutboundAccess", "subnets[name=a].defaultOutboundAccess",
	}, before, after, "run-4")
	pol := got.Entries["subnets[].privateEndpointNetworkPolicies"]
	assert.Equal(t, CategoryOmitKeeps, pol.Category)
	assert.ElementsMatch(t, []interface{}{"Disabled", "Enabled"}, pol.Values)
	out := got.Entries["subnets[].defaultOutboundAccess"]
	assert.Equal(t, CategoryOmitChanges, out.Category, "one element changed")
	assert.Empty(t, out.Values)
	assert.Contains(t, out.Note, "true before, false after")
}
