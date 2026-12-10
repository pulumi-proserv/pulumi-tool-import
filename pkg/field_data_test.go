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
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeFieldData(t *testing.T, dir, name, body string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600))
}

func TestLoadFieldData_DirectoryKeyedByPackage(t *testing.T) {
	dir := t.TempDir()
	writeFieldData(t, dir, "aws-import-diff-fields.json", `{"falsyDefaultSuppression": {"aws": "7.27.0"},
		"fields": {"aws:s3/bucket:Bucket": {"forceDestroy": {"default": false}}}}`)
	writeFieldData(t, dir, "azure-import-diff-fields.json", `{"provider": "pulumi-azure",
		"fields": {"azure:storage/account:Account": {"not_read": {"x": {"default": true}}}}}`)
	writeFieldData(t, dir, "notes.json", `not json`)

	ff, err := LoadFieldData(dir)
	require.NoError(t, err)
	assert.Equal(t, false, ff.Fields["aws:s3/bucket:Bucket"].NotRead["forceDestroy"].Default)
	assert.Equal(t, true, ff.Fields["azure:storage/account:Account"].NotRead["x"].Default)
	assert.Equal(t, map[string]string{"aws": "7.27.0"}, ff.FalsyDefaultSuppression)
}

func TestLoadFieldData_RejectsForeignPackage(t *testing.T) {
	dir := t.TempDir()
	writeFieldData(t, dir, "azure-import-diff-fields.json", `{"fields": {"aws:s3/bucket:Bucket": {"forceDestroy": {"default": false}}}}`)

	_, err := LoadFieldData(dir)
	require.ErrorContains(t, err, `aws:s3/bucket:Bucket does not belong to package "azure"`)
}

func TestLoadFieldData_File(t *testing.T) {
	dir := t.TempDir()
	writeFieldData(t, dir, "custom.json", `{"fields": {"aws:s3/bucket:Bucket": {"forceDestroy": {"default": false}}}}`)

	ff, err := LoadFieldData(filepath.Join(dir, "custom.json"))
	require.NoError(t, err)
	assert.Contains(t, ff.Fields, "aws:s3/bucket:Bucket")
}

func TestFieldDataPath(t *testing.T) {
	assert.Equal(t, filepath.Join("data", "azure-import-diff-fields.json"), FieldDataPath("data", "azure"))
}

// The repository's own data files must load through the directory form.
func TestLoadFieldData_RepositoryData(t *testing.T) {
	ff, err := LoadFieldData(filepath.Join("..", "data"))
	require.NoError(t, err)
	assert.NotEmpty(t, ff.Fields)
}

func TestLoadFieldData_AzureData(t *testing.T) {
	ff, err := LoadFieldData(FieldDataPath(filepath.Join("..", "data"), "azure"))
	require.NoError(t, err)
	server := ff.Fields["azure:mssql/server:Server"].NotRead
	require.Contains(t, server, "administratorLoginPassword")
	assert.Nil(t, server["administratorLoginPassword"].Default, "the password comes from the TF digest or config secrets, never a default")
	assert.Contains(t, ff.Fields["azure:appservice/linuxWebApp:LinuxWebApp"].NotRead, "zipDeployFile")
}
