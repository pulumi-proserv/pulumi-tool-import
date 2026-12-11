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

func TestRepoFieldData(t *testing.T) {
	t.Parallel()
	f, err := LoadFieldData("../../data/azure-native-import-diff-fields.json")
	require.NoError(t, err)

	m := testMetadata(t)
	for typ, fields := range f.Fields {
		res := m.Resource(typ)
		require.NotNil(t, res, typ)
		assert.Equal(t, res.APIVersion, f.APIVersions[typ], "%s: evidence is for the 3.27.0 API version", typ)
		for path := range fields {
			assert.NotNil(t, propertyAt(m, res.InputProperties(), path), "%s %s is not an input", typ, path)
		}
	}
}

func TestParseFieldData_Rejects(t *testing.T) {
	t.Parallel()
	for name, data := range map[string]string{
		"wrong provider":     `{"provider":"aws"}`,
		"versions range":     `{"provider":"azure-native","versions":">=3.27.0 <4.0.0"}`,
		"no apiVersion":      `{"provider":"azure-native","fields":{"t":{"a":{"category":"omit_safe","evidence":"e"}}}}`,
		"unknown category":   `{"provider":"azure-native","apiVersions":{"t":"1"},"fields":{"t":{"a":{"category":"x","evidence":"e"}}}}`,
		"no evidence":        `{"provider":"azure-native","apiVersions":{"t":"1"},"fields":{"t":{"a":{"category":"omit_safe"}}}}`,
		"absent no value":    `{"provider":"azure-native","apiVersions":{"t":"1"},"fields":{"t":{"a":{"category":"absent_means","evidence":"e"}}}}`,
		"keeps no values":    `{"provider":"azure-native","apiVersions":{"t":"1"},"fields":{"t":{"a":{"category":"omit_keeps","evidence":"e"}}}}`,
		"keeps empty":        `{"provider":"azure-native","apiVersions":{"t":"1"},"fields":{"t":{"a":{"category":"omit_keeps","evidence":"e","values":[]}}}}`,
		"element selector":   `{"provider":"azure-native","apiVersions":{"t":"1"},"fields":{"t":{"s[name=a].x":{"category":"omit_safe","evidence":"e"}}}}`,
		"element position":   `{"provider":"azure-native","apiVersions":{"t":"1"},"fields":{"t":{"s[0].x":{"category":"omit_safe","evidence":"e"}}}}`,
		"match not keeps":    `{"provider":"azure-native","apiVersions":{"t":"1"},"fields":{"t":{"a":{"category":"omit_safe","evidence":"e","match":["status"]}}}}`,
		"match not in value": `{"provider":"azure-native","apiVersions":{"t":"1"},"fields":{"t":{"a":{"category":"omit_keeps","evidence":"e","values":[{"x":1}],"match":["status"]}}}}`,
	} {
		_, err := ParseFieldData([]byte(data))
		assert.Error(t, err, name)
	}
}

func propertyAt(m *Metadata, props map[string]*Property, path string) *Property {
	var prop *Property
	for i, st := range parsePath(path) {
		if i > 0 {
			if prop == nil || prop.Ref == "" {
				return nil
			}
			props = m.ResolveRef(prop.Ref).SDKProperties()
		}
		prop = props[st.key]
		if st.sel != "" {
			if !prop.IsObjectArray() {
				return nil
			}
			prop = prop.Items
		}
	}
	return prop
}

func TestParseFieldData_OmitKeeps(t *testing.T) {
	t.Parallel()
	f, err := ParseFieldData([]byte(`{"provider":"azure-native","apiVersions":{"t":"1"},"fields":{"t":{"a.b":
		{"category":"omit_keeps","evidence":"write-test","values":["5.6",false,1]}}}}`))
	require.NoError(t, err)
	e, ok := f.Lookup("t", "1", "a.b")
	require.True(t, ok)
	assert.Equal(t, CategoryOmitKeeps, e.Category)
	assert.Len(t, e.Values, 3)
}

func TestFieldData_LookupMatchesTheAPIVersion(t *testing.T) {
	t.Parallel()
	f, err := ParseFieldData([]byte(`{"provider":"azure-native","apiVersions":{"t":"2025-05-01"},
		"fields":{"t":{"a":{"category":"omit_safe","evidence":"e"}}}}`))
	require.NoError(t, err)
	_, ok := f.Lookup("t", "2025-05-01", "a")
	assert.True(t, ok)
	_, ok = f.Lookup("t", "2023-12-01", "a")
	assert.False(t, ok, "evidence for one API version says nothing about another")
	var none *FieldData
	_, ok = none.Lookup("t", "2025-05-01", "a")
	assert.False(t, ok)
}
