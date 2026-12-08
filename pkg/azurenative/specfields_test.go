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

// A path through an array element finds a classified ancestor, so element
// paths from the array compare are covered by the spec data.
func TestSpecFields_LookupThroughArrayElement(t *testing.T) {
	s := &SpecFields{Resources: map[string]*SpecResource{
		"azure-native:network:VirtualNetwork": {
			APIVersion: "2024-05-01",
			Fields:     map[string]string{"subnets.routeTable": "read_only"},
		},
	}}
	f, ok := s.Lookup("azure-native:network:VirtualNetwork", "2024-05-01", "subnets[name=a].routeTable.provisioningState")
	require.True(t, ok)
	assert.Equal(t, "subnets.routeTable", f.Path)
	assert.Equal(t, "read_only", f.Category)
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
