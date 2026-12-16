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

package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A pulumi-azure SQL server imported from an import file: Read never returns
// the password or its write-only version, so the built-in field data names
// both. Nothing can check the program's values for them against Azure, so
// both are reported and left unset.
func TestPatchStateImportFile_PulumiAzureNotReadFieldsFromProgram(t *testing.T) {
	dir := t.TempDir()
	const stack = "urn:pulumi:dev::app::"
	provURN := stack + "pulumi:providers:azure::default_6_40_2"
	sqlURN := stack + "azure:mssql/server:Server::sql"
	state := map[string]interface{}{"version": 3, "deployment": map[string]interface{}{"resources": []interface{}{
		map[string]interface{}{"urn": provURN, "type": "pulumi:providers:azure", "custom": true, "id": "p1",
			"inputs": map[string]interface{}{"version": "6.40.2"}},
		map[string]interface{}{"urn": sqlURN, "type": "azure:mssql/server:Server", "custom": true, "id": "/sql",
			"provider": provURN + "::p1",
			"inputs":   map[string]interface{}{"name": "sql", "administratorLogin": "admin"},
			"outputs":  map[string]interface{}{"name": "sql"}},
	}}}
	preview := map[string]interface{}{"steps": []interface{}{
		map[string]interface{}{"op": "update", "urn": sqlURN, "newState": map[string]interface{}{"urn": sqlURN,
			"inputs": map[string]interface{}{
				"name": "sql", "administratorLogin": "admin",
				"administratorLoginPassword":          "[secret]",
				"administratorLoginPasswordWoVersion": 2,
			}}},
	}}
	statePath := filepath.Join(dir, "state.json")
	previewPath := filepath.Join(dir, "preview.json")
	outPath := filepath.Join(dir, "out.json")
	for path, v := range map[string]interface{}{statePath: state, previewPath: preview} {
		data, err := json.Marshal(v)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(path, data, 0o600))
	}

	var stderr bytes.Buffer
	root := strictParent(newPatchStateProgramCmd())
	root.SetErr(&stderr)
	root.SetArgs([]string{"program", "--state", statePath, "--preview-json", previewPath, "-o", outPath, "--strict"})
	require.NoError(t, root.Execute(), stderr.String())

	data, err := os.ReadFile(outPath)
	require.NoError(t, err)
	var out map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &out))
	sql := out["deployment"].(map[string]interface{})["resources"].([]interface{})[1].(map[string]interface{})
	assert.Equal(t, map[string]interface{}{"name": "sql", "administratorLogin": "admin"}, sql["inputs"])
	assert.NotContains(t, stderr.String(), "UNSUPPORTED")
	assert.Contains(t, stderr.String(), "report  administratorLoginPassword: the cloud never returns this field")
	assert.Contains(t, stderr.String(), "report  administratorLoginPasswordWoVersion: the cloud never returns this field")
}
