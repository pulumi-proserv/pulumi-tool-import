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
	"github.com/stretchr/testify/require"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/azurenative"
)

const fixtureMetadata = `{
  "types": {
    "azure-native:foo:Config": {"properties": {}}
  },
  "resources": {
    "azure-native:foo:Widget": {
      "apiVersion": "2024-01-01",
      "path": "/subscriptions/{subscriptionId}/resourceGroups/{resourceGroupName}/providers/Microsoft.Foo/widgets/{widgetName}",
      "PUT": [{"name": "name", "location": "path", "value": {"type": "string"}},
        {"name": "widget", "location": "body", "body": {"properties": {
        "kind": {"type": "string", "containers": ["properties"]},
        "config": {"type": "object", "$ref": "#/types/azure-native:foo:Config", "sdkName": "configuration", "containers": ["properties"]},
        "items": {"type": "array", "items": {"type": "object", "$ref": "#/types/azure-native:foo:Config"}, "sdkName": "entries", "containers": ["properties"]}
      }}}]
    },
    "azure-native:foo:Gadget": {
      "apiVersion": "2024-01-01",
      "path": "/subscriptions/{subscriptionId}/resourcegroups/{resourceGroupName}/providers/Microsoft.Foo/widgets/{widgetName}/gadgets/{gadgetName}"
    },
    "azure-native:foo:Missing": {
      "apiVersion": "2024-01-01",
      "path": "/subscriptions/{subscriptionId}/providers/Microsoft.Foo/nope/{n}"
    },
    "azure-native:foo:Old": {
      "apiVersion": "2020-01-01",
      "path": "/subscriptions/{subscriptionId}/resourceGroups/{resourceGroupName}/providers/Microsoft.Foo/widgets/{widgetName}"
    }
  }
}`

func generateFixture(t *testing.T, types ...string) *azurenative.SpecFields {
	t.Helper()
	meta, err := azurenative.Parse([]byte(fixtureMetadata))
	require.NoError(t, err)
	out, err := generate(meta, "testdata/specs", types)
	require.NoError(t, err)
	return out
}

func TestGenerate_ClassifiesWidget(t *testing.T) {
	t.Parallel()
	out := generateFixture(t, "azure-native:foo:Widget")
	r := out.Resources["azure-native:foo:Widget"]
	require.NotNil(t, r, "%+v", out.Unresolved)
	assert.Equal(t, "2024-01-01", r.APIVersion)
	assert.Equal(t, "Widgets_CreateOrUpdate", r.OperationID)
	assert.Equal(t, "specification/foo/resource-manager/Microsoft.Foo/stable/2024-01-01/foo.json", r.File)
	assert.Equal(t, map[string]string{
		// allOf from another file
		"id": azurenative.SpecReadOnly,
		// "name" is read-only in the body, but the metadata exposes the path
		// parameter as the input "name"; it is never classified.
		"location": azurenative.SpecCreateOnly,
		"etag":     azurenative.SpecReadOnly,
		// flattened "properties"
		"provisioningState": azurenative.SpecReadOnly,
		"kind":              azurenative.SpecCreateOnly,
		"hidden":            azurenative.SpecReadOnly,
		// SDK name from the metadata, a read-only object, and a flattened
		// object inside a nested one
		"configuration.machineKey": azurenative.SpecReadOnly,
		"configuration.depth":      azurenative.SpecReadOnly,
		// object array elements, with SDK names from the metadata's items
		// type; a primitive array and a map are not entered
		"entries[].machineKey": azurenative.SpecReadOnly,
		"entries[].depth":      azurenative.SpecReadOnly,
		"tagList":              azurenative.SpecReadOnly,
	}, r.Fields)
}

func TestGenerate_MatchesPathsByShapeAndXMsPaths(t *testing.T) {
	t.Parallel()
	out := generateFixture(t, "azure-native:foo:Gadget")
	r := out.Resources["azure-native:foo:Gadget"]
	require.NotNil(t, r, "%+v", out.Unresolved)
	assert.Equal(t, "Gadgets_CreateOrUpdate", r.OperationID)
	assert.Equal(t, map[string]string{"size": azurenative.SpecReadOnly}, r.Fields)
}

func TestGenerate_UnresolvedTypesAreRecorded(t *testing.T) {
	t.Parallel()
	out := generateFixture(t, "azure-native:foo:Missing", "azure-native:foo:Old", "azure-native:foo:Unknown")
	assert.Empty(t, out.Resources)
	assert.Contains(t, out.Unresolved["azure-native:foo:Missing"], "no PUT")
	assert.Contains(t, out.Unresolved["azure-native:foo:Old"], "2020-01-01")
	assert.Contains(t, out.Unresolved["azure-native:foo:Unknown"], "not in the metadata")
}
