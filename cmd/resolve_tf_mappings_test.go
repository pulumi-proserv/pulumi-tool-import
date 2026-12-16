// Copyright 2016-2025, Pulumi Corporation.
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
	"os"
	"path/filepath"
	"testing"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveTfFillsOnlyMappedEntries(t *testing.T) {
	const bucket = "aws:s3/bucket:Bucket"
	dir := t.TempDir()
	digest := archiveCommandJSON(t, dir, "digest.json", &pkg.ModuleMap{RootResources: []pkg.ModuleResource{
		{Mode: "managed", TerraformAddress: "aws_s3_bucket.logs", ImportID: "logs-id",
			TranslatedURN: "urn:pulumi:dev::p::" + bucket + "::logs"},
		{Mode: "managed", TerraformAddress: "aws_s3_bucket.data", ImportID: "data-id",
			TranslatedURN: "urn:pulumi:dev::p::" + bucket + "::data"},
	}})
	skeleton := archiveCommandJSON(t, dir, "import.json", &pkg.ImportFile{Resources: []pkg.ImportEntry{
		{Type: bucket, Name: "logs", ID: "<PLACEHOLDER>"}, {Type: bucket, Name: "data", ID: "<PLACEHOLDER>"},
	}})
	mappings := filepath.Join(dir, "mappings.yaml")
	require.NoError(t, os.WriteFile(mappings, []byte("modules:\n  module.x: x\nresources:\n  aws_s3_bucket.logs: logs\n"), 0o600))
	out := filepath.Join(dir, "out.json")

	command := newResolveTfCmd()
	command.SetArgs([]string{"--digest", digest, "--import-file", skeleton, "--mapping-file", mappings, "--out", out})
	log, err := archiveCommandStderr(t, command.Execute)
	require.NoError(t, err)
	assert.Contains(t, log, "Filled:    1")
	assert.Contains(t, log, "Unmatched: 1\n  "+bucket+" data\n")
	assert.Contains(t, log, "module mappings are ignored")

	filled, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(filled), "logs-id")
	assert.NotContains(t, string(filled), "data-id")
}
