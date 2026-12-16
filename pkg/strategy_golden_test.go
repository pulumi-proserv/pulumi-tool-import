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
	"flag"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// These goldens pin patch-state and import-ID translation output across the
// provider-strategy refactor. Re-record only for an intended behaviour change.
var updateGolden = flag.Bool("update", false, "rewrite golden files")

const goldenDir = "testdata/strategy_golden"

func goldenCompare(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join(goldenDir, name+".golden")
	if *updateGolden {
		require.NoError(t, os.WriteFile(path, got, 0o644))
		return
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err, "missing golden %s; run with -update", path)
	assert.Equal(t, string(want), string(got))
}

func readGoldenFixture(t *testing.T, name string, v interface{}) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(goldenDir, name))
	require.NoError(t, err)
	if v != nil {
		require.NoError(t, json.Unmarshal(data, v))
	}
	return data
}

func goldenJSON(t *testing.T, v interface{}) []byte {
	t.Helper()
	out, err := json.MarshalIndent(v, "", "  ")
	require.NoError(t, err)
	return append(out, '\n')
}

func TestGolden_PatchStateTF(t *testing.T) {
	state := readGoldenFixture(t, "state.json", nil)
	var digest ModuleMap
	readGoldenFixture(t, "digest.json", &digest)
	fields := BuiltinFieldsFor("aws")

	out, result, err := PatchStateWithArchiveOptions(state, &digest, fields, map[string]string{
		"aws_s3_bucket.matched_bucket":        "matched-bucket",
		"aws_secretsmanager_secret.my_secret": "my-secret",
	}, nil, "", ArchiveOptions{})
	require.NoError(t, err)
	sort.Strings(result.NoMatchNotes)

	assert.GreaterOrEqual(t, result.Patched, 1)
	assert.GreaterOrEqual(t, result.NoFields, 1)
	assert.GreaterOrEqual(t, result.NoMatch+result.Patched, 2)

	goldenCompare(t, "patch_tf_state", out)
	goldenCompare(t, "patch_tf_result", goldenJSON(t, result))
}

func TestGolden_PatchStateCFN(t *testing.T) {
	state := readGoldenFixture(t, "state.json", nil)
	var nameMap map[string]*ModuleResource
	readGoldenFixture(t, "cfn_namemap.json", &nameMap)
	fields := BuiltinFieldsFor("aws")

	out, result, err := PatchStateFromCFN(state, nameMap, fields, nil, "")
	require.NoError(t, err)
	sort.Strings(result.NoMatchNotes)

	assert.GreaterOrEqual(t, result.Patched, 1)
	assert.GreaterOrEqual(t, result.NoFields, 1)

	goldenCompare(t, "patch_cfn_state", out)
	goldenCompare(t, "patch_cfn_result", goldenJSON(t, result))
}

func TestGolden_TranslateImportIDs(t *testing.T) {
	var digest ModuleMap
	readGoldenFixture(t, "digest.json", &digest)
	var importFile ImportFile
	readGoldenFixture(t, "import.json", &importFile)

	result := TranslateImportIDsForProviders(&importFile, &digest, nil)
	sort.Strings(result.Notes)

	assert.GreaterOrEqual(t, result.Translated, 1)

	goldenCompare(t, "translate_import", goldenJSON(t, importFile))
	goldenCompare(t, "translate_result", goldenJSON(t, result))
}
