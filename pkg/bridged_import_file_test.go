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

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
)

const bridgedDBType = "azure:mssql/database:Database"

func bridgedImportFileFields() *FieldsFile {
	return &FieldsFile{Fields: map[string]FieldCategory{
		bridgedDBType: {NotRead: map[string]FieldInfo{
			"sampleName":         {},
			"restorePointInTime": {},
			"createMode":         {Default: "Default"},
			"recoverDatabaseId":  {},
		}},
	}}
}

// bridgedImportFileState is a pulumi-azure database as "pulumi import" left
// it: Read never returns the fields in bridgedImportFileFields.
func bridgedImportFileState(t *testing.T) ([]byte, string) {
	t.Helper()
	provURN := anStack + "pulumi:providers:azure::default_6_40_2"
	dbURN := anStack + bridgedDBType + "::db"
	state := map[string]interface{}{"version": 3, "deployment": map[string]interface{}{"resources": []interface{}{
		map[string]interface{}{"urn": provURN, "type": "pulumi:providers:azure", "custom": true, "id": "p1",
			"inputs": map[string]interface{}{"version": "6.40.2"}},
		map[string]interface{}{"urn": dbURN, "type": bridgedDBType, "custom": true, "id": "/db",
			"provider": provURN + "::p1",
			"inputs":   map[string]interface{}{"name": "appdb"},
			"outputs":  map[string]interface{}{"name": "appdb"}},
	}}}
	data, err := json.Marshal(state)
	require.NoError(t, err)
	return data, dbURN
}

func patchedInputs(t *testing.T, out []byte, urn string) map[string]interface{} {
	t.Helper()
	var patched map[string]interface{}
	require.NoError(t, json.Unmarshal(out, &patched))
	for _, raw := range patched["deployment"].(map[string]interface{})["resources"].([]interface{}) {
		r := raw.(map[string]interface{})
		if r["urn"] == urn {
			inputs, _ := r["inputs"].(map[string]interface{})
			return inputs
		}
	}
	t.Fatalf("%s not in patched state", urn)
	return nil
}

func TestPatchStateFromPreview_BridgedFillsNotReadFieldsFromProgram(t *testing.T) {
	t.Parallel()
	stateData, dbURN := bridgedImportFileState(t)
	preview := anPreview(t, step(dbURN, map[string]interface{}{
		"name":               "appdb",
		"sampleName":         "AdventureWorksLT",
		"restorePointInTime": "[secret]",
		"recoverDatabaseId":  "04da6b54-80e4-46f7-96ec-b56ff0331ba9",
	}))

	out, result, err := PatchStateFromPreview(stateData, preview,
		NewImportFilePatchRegistry(azureNativeTestStrategy(t), bridgedImportFileFields()))
	require.NoError(t, err)

	assert.Empty(t, result.Unsupported)
	assert.Equal(t, map[string]interface{}{
		"name":       "appdb",
		"sampleName": "AdventureWorksLT", // from the program: Read never returns it
		"createMode": "Default",          // the program leaves it out: the schema default
	}, patchedInputs(t, out, dbURN), "a [secret] or unknown program value is never written to state")
	assert.Equal(t, 1, result.Patched)
	assert.Equal(t, 1, result.SkippedSensitive)

	require.Len(t, result.Resources, 1)
	rc := result.Resources[0]
	assert.Equal(t, []providers.FieldChange{
		{Path: "createMode", Value: "Default", Reason: "not_read", Evidence: "fields-file"},
		{Path: "sampleName", Value: "AdventureWorksLT", Reason: "not_read", Evidence: "program"},
	}, rc.Adds)
	assert.Equal(t, []string{
		"restorePointInTime: Read never returns it and the program's value is secret, which preview --json " +
			"redacts; left unset, so preview shows the program setting it",
	}, rc.Notes)
}

func TestPatchStateFromPreview_BridgedWithoutRegistryStaysUnsupported(t *testing.T) {
	t.Parallel()
	stateData, dbURN := bridgedImportFileState(t)
	preview := anPreview(t, step(dbURN, map[string]interface{}{"sampleName": "AdventureWorksLT"}))

	_, result, err := PatchStateFromPreview(stateData, preview, NewImportFileRegistry(azureNativeTestStrategy(t)))
	require.NoError(t, err)
	assert.Equal(t, []string{dbURN + ": azure state patching not supported from an import file; state left as imported"},
		result.Unsupported)
}

func TestPatchStateFromPreview_BridgedFalsyDefaultSuppressionUsesProviderVersion(t *testing.T) {
	t.Parallel()
	stateData, dbURN := bridgedImportFileState(t)
	fields := bridgedImportFileFields()
	fields.Fields[bridgedDBType].NotRead["ledgerEnabled"] = FieldInfo{Default: false}
	fields.FalsyDefaultSuppression = map[string]string{"azure": "6.0.0"}
	preview := anPreview(t, step(dbURN, map[string]interface{}{"name": "appdb"}))

	out, result, err := PatchStateFromPreview(stateData, preview,
		NewImportFilePatchRegistry(azureNativeTestStrategy(t), fields))
	require.NoError(t, err)

	_, has := patchedInputs(t, out, dbURN)["ledgerEnabled"]
	assert.False(t, has, "provider 6.40.2 suppresses falsy defaults, so none is written")
	assert.Equal(t, 1, result.SkippedFalsySuppressed)
}
