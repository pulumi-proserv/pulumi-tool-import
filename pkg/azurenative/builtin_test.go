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

func TestFieldDataMergeOmissions(t *testing.T) {
	t.Parallel()
	base := &FieldData{Provider: Package,
		APIVersions: map[string]string{"t:a": "1", "t:b": "1"},
		Fields: map[string]map[string]FieldEntry{
			"t:a": {
				"keeps":       {Category: CategoryOmitKeeps, Evidence: "write-test", Values: []interface{}{"x"}, Note: "run1: kept"},
				"changes":     {Category: CategoryOmitSafe, Evidence: "write-test"},
				"implicit":    {Category: CategoryAbsentMeans, Evidence: "metadata", Value: "d"},
				"reviewed":    {Category: CategoryOmitSafe, Evidence: "write-test-harness"},
				"other":       {Category: CategoryOmitSafe, Evidence: "write-test"},
				"subnets[].x": {Category: CategoryOmitSafe, Evidence: "write-test"},
			},
			"t:b": {"old": {Category: CategoryOmitSafe}},
		},
	}
	w := func(c string, values ...interface{}) FieldEntry {
		return FieldEntry{Category: c, Evidence: "write-test", Values: values}
	}
	merged, err := base.MergeOmissions("t:a", OmissionResult{APIVersion: "1", Entries: map[string]FieldEntry{
		"keeps":             {Category: CategoryOmitKeeps, Evidence: "write-test", Values: []interface{}{"y"}, Note: "run1: kept"},
		"changes":           w(CategoryOmitChanges),
		"implicit":          w(CategoryOmitChanges),
		"reviewed":          w(CategoryOmitChanges),
		"new":               w(CategoryOmitSafe),
		"subnets[name=a].x": w(CategoryOmitChanges),
	}})
	require.NoError(t, err)
	a := merged.Fields["t:a"]
	assert.Equal(t, []interface{}{"x", "y"}, a["keeps"].Values, "omit_keeps values are joined")
	assert.Equal(t, "run1: kept", a["keeps"].Note, "merging a run again does not repeat its note")
	assert.Equal(t, CategoryOmitChanges, a["changes"].Category, "a change seen in any run wins")
	assert.Equal(t, CategoryAbsentMeans, a["implicit"].Category, "evidence of another kind is kept")
	assert.Equal(t, CategoryOmitSafe, a["reviewed"].Category, "an entry reviewed by hand is kept")
	assert.Equal(t, CategoryOmitChanges, a["subnets[].x"].Category, "result keys are normalised to []")
	assert.NotContains(t, a, "subnets[name=a].x")
	assert.Contains(t, a, "other")
	assert.Contains(t, a, "new")
	assert.Equal(t, CategoryOmitSafe, base.Fields["t:a"]["changes"].Category, "the base is not modified")

	merged, err = merged.MergeOmissions("t:b", OmissionResult{APIVersion: "2", Entries: map[string]FieldEntry{
		"w": {Category: CategoryOmitSafe}}})
	require.NoError(t, err)
	assert.Equal(t, map[string]FieldEntry{"w": {Category: CategoryOmitSafe}}, merged.Fields["t:b"],
		"a new API version replaces the old version's evidence")
	assert.Equal(t, "2", merged.APIVersions["t:b"])

	_, err = base.MergeOmissions("t:a", OmissionResult{})
	assert.Error(t, err)
}
