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
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNotRecorded(t *testing.T) {
	t.Parallel()
	index := map[string][]string{
		"siteconfig":                      {"siteConfig"},
		"siteconfig.alwayson":             {"siteConfig.alwaysOn"},
		"siteconfig.publishingusername":   {"siteConfig.publishingUsername"},
		"hostnamesslstates":               {"hostNameSslStates"},
		"hostnamesslstates.name":          {"hostNameSslStates[].name"},
		"hostnamesslstates.sslstate":      {"hostNameSslStates[].sslState"},
		"outboundvnetrouting":             {"outboundVnetRouting"},
		"defaulthostname":                 {"defaultHostName"},
		"tags":                            {"tags"},
		"siteconfig.iprestriction.action": {"siteConfig.ipSecurityRestrictions[].action"},
	}
	known := map[string]bool{}
	for n := range index {
		known[n] = n != "outboundvnetrouting" // newer than azurerm's API version
	}
	facts := []*rmFacts{{knownPaths: known}}
	states := []*stateResource{{Name: "azurerm_x", Attrs: []stateAttr{
		{TF: "site_config.always_on", InState: true, ARM: []string{"siteconfig.alwayson"}},
		{TF: "tags", InState: true, ARM: []string{"tags"}},
		{TF: "site_config.ip_restriction", InState: true, ARM: []string{"siteconfig.iprestriction"}},
		{TF: "default_hostname", ARM: []string{"defaulthostname"}},
	}}}
	assert.Equal(t, map[string]string{
		"siteConfig.publishingUsername": "not read",
		"hostNameSslStates":             "not read", // covers its elements' fields
		"defaultHostName":               "output only (azurerm_x:default_hostname)",
	}, notRecorded(index, facts, states))
}

func TestDiscoveryHelpers(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "/subscriptions/{s}/resourceGroups/{rg}/providers/Microsoft.Network/privateEndpoints/{pe}",
		parentTemplate("/subscriptions/{s}/resourceGroups/{rg}/providers/Microsoft.Network/privateEndpoints/{pe}/privateDnsZoneGroups/{g}"))
	assert.Empty(t, parentTemplate("/subscriptions/{s}/resourceGroups/{rg}/providers/Microsoft.Network/virtualNetworks/{v}"),
		"a top-level resource has no parent to read it")
	assert.Equal(t, "web", nativeModule("azure-native:web:WebApp"))
	assert.True(t, readModel{Method: "Get", IDBase: "AppService"}.primary())
	assert.True(t, readModel{Method: "GetSlot", IDBase: "Slot"}.primary())
	assert.False(t, readModel{Method: "GetConfiguration", IDBase: "AppService"}.primary())
	assert.Equal(t, "properties.siteConfig", jsonName(`json:"properties.siteConfig,omitempty"`))
}
