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

package pkg

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A custom fields file may name types from any bridged package; patch-state
// applied it to every package before the strategy seam and still must.
func TestPatchState_NonAWSFieldsFileKeyStillPatched(t *testing.T) {
	t.Parallel()
	ff := fieldsFileFromJSON(t, `{"fields": {"random:index/randomPassword:RandomPassword": {"overrideSpecial": {"default": "!#"}}}}`)
	state := buildTestState("random:index/randomPassword:RandomPassword", "pw", map[string]any{"length": 16})

	for name, run := range map[string]func() ([]byte, *PatchStateResult, error){
		"tf": func() ([]byte, *PatchStateResult, error) {
			return PatchState(state, &ModuleMap{}, ff, nil, nil, nil, "")
		},
		"cfn": func() ([]byte, *PatchStateResult, error) { return PatchStateFromCFN(state, nil, ff, nil, "") },
	} {
		out, result, err := run()
		require.NoError(t, err, name)
		assert.Equal(t, 1, result.Patched, name)
		assert.Zero(t, result.NoFields, name)

		var patched map[string]interface{}
		require.NoError(t, json.Unmarshal(out, &patched))
		r := patched["deployment"].(map[string]interface{})["resources"].([]interface{})[0].(map[string]interface{})
		assert.Equal(t, "!#", r["inputs"].(map[string]interface{})["overrideSpecial"], name)
	}
}
