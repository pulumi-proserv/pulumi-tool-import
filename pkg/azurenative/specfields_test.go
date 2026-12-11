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
)

// Entries inside object arrays are written "subnets[].x" and match every
// element, whether the compare paired it by key or by position. A classified
// array or ancestor still covers the paths under it.
func TestSpecFields_LookupThroughArrayElement(t *testing.T) {
	t.Parallel()
	s := &SpecFields{Resources: map[string]*SpecResource{
		"azure-native:network:VirtualNetwork": {
			APIVersion: "2024-05-01",
			Fields: map[string]string{
				"subnets[].routeTable":                 "read_only",
				"subnets[].delegations[].actions":      "read_only",
				"subnets[].ipConfigurations":           "read_only",
				"subnets[].serviceEndpoints[].service": "create_only",
			},
		},
	}}
	for path, want := range map[string]string{
		"subnets[name=a].routeTable.provisioningState": "subnets[].routeTable",
		"subnets[0].routeTable":                        "subnets[].routeTable",
		"subnets[name=a].delegations[name=d].actions":  "subnets[].delegations[].actions",
		"subnets[name=a].ipConfigurations[0].id":       "subnets[].ipConfigurations",
		"subnets[name=a].serviceEndpoints[0].service":  "subnets[].serviceEndpoints[].service",
	} {
		f, ok := s.Lookup("azure-native:network:VirtualNetwork", "2024-05-01", path)
		require.True(t, ok, path)
		assert.Equal(t, want, f.Path, path)
	}
	for _, path := range []string{"subnets.routeTable", "subnets[name=a].delegations.actions", "subnets[name=a].name"} {
		_, ok := s.Lookup("azure-native:network:VirtualNetwork", "2024-05-01", path)
		assert.False(t, ok, path)
	}
}

const specFieldsJSON = `{
  "provider": "azure-native",
  "providerVersion": "3.27.0",
  "specs": {"repo": "Azure/azure-rest-api-specs", "revision": "abc"},
  "resources": {
    "azure-native:web:WebApp": {
      "apiVersion": "2025-05-01",
      "file": "specification/web/x/openapi.json",
      "operationId": "WebApps_CreateOrUpdate",
      "fields": {
        "siteConfig.machineKey": "read_only",
        "hostingEnvironmentProfile": "create_only"
      }
    }
  }
}`

func TestParseSpecFields_LookupMatchesAPIVersionAndAncestors(t *testing.T) {
	t.Parallel()
	s, err := ParseSpecFields([]byte(specFieldsJSON))
	require.NoError(t, err)

	got, ok := s.Lookup("azure-native:web:WebApp", "2025-05-01", "siteConfig.machineKey")
	require.True(t, ok)
	assert.Equal(t, SpecReadOnly, got.Category)
	assert.Equal(t, "siteConfig.machineKey", got.Path)

	got, ok = s.Lookup("azure-native:web:WebApp", "2025-05-01", "siteConfig.machineKey.validation")
	require.True(t, ok, "a read-only ancestor covers its children")
	assert.Equal(t, "siteConfig.machineKey", got.Path)

	got, ok = s.Lookup("azure-native:web:WebApp", "2025-05-01", "hostingEnvironmentProfile")
	require.True(t, ok)
	assert.Equal(t, SpecCreateOnly, got.Category)

	_, ok = s.Lookup("azure-native:web:WebApp", "2024-04-01", "siteConfig.machineKey")
	assert.False(t, ok, "a different API version is not covered")
	_, ok = s.Lookup("azure-native:web:WebApp", "2025-05-01", "siteConfig")
	assert.False(t, ok)
	_, ok = s.Lookup("azure-native:web:Other", "2025-05-01", "x")
	assert.False(t, ok)

	var nilSpec *SpecFields
	_, ok = nilSpec.Lookup("azure-native:web:WebApp", "2025-05-01", "siteConfig.machineKey")
	assert.False(t, ok)
}

func TestParseSpecFields_Rejects(t *testing.T) {
	t.Parallel()
	for name, data := range map[string]string{
		"provider":   `{"provider":"aws","resources":{}}`,
		"category":   `{"provider":"azure-native","resources":{"t":{"apiVersion":"1","fields":{"a":"weird"}}}}`,
		"apiVersion": `{"provider":"azure-native","resources":{"t":{"fields":{"a":"read_only"}}}}`,
	} {
		_, err := ParseSpecFields([]byte(data))
		assert.Error(t, err, name)
	}
}
