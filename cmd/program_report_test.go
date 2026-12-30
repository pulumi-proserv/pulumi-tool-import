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

	"github.com/pulumi-proserv/pulumi-tool-import/pkg"
	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
)

func TestPrintCorrections_ListsProgramFixes(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	printCorrections(&buf, &pkg.PatchStateResult{Resources: []pkg.ResourceCorrections{
		{URN: "urn:a", Differences: []providers.Difference{
			{Path: "tags", Why: "map replaced as whole: an up removes keys the program does not declare", Fix: `add tags["k"] = "v" in the program to match Azure`},
			{Path: "phpVersion", Why: "unverified"},
		}},
		{URN: "urn:b", Differences: []providers.Difference{
			{Path: "reserved", Why: "create-only", Fix: "set reserved = false in the program to match Azure"},
		}},
	}})
	assert.Equal(t, `Patched:   0
No data:   0
urn:a
  report  tags: map replaced as whole: an up removes keys the program does not declare
          fix: add tags["k"] = "v" in the program to match Azure
  report  phpVersion: unverified
urn:b
  report  reserved: create-only
          fix: set reserved = false in the program to match Azure

Program changes (2):
  Declare these values in the program. Use ignoreChanges only for a value the
  program cannot declare, with a comment saying why.
  urn:a
    add tags["k"] = "v" in the program to match Azure
  urn:b
    set reserved = false in the program to match Azure
`, buf.String())
}

func TestWriteCorrectionsJSON(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "report.json")
	in := &pkg.PatchStateResult{Patched: 1, Resources: []pkg.ResourceCorrections{
		{URN: "urn:a", Type: "azure-native:web:WebApp",
			Drops:       []providers.FieldChange{{Path: "name", Value: "api", Reason: "derived", Evidence: "arm-id"}},
			Differences: []providers.Difference{{Path: "siteConfig.phpVersion", Imported: "5.6", Why: "unverified"}}},
	}}
	require.NoError(t, writeCorrectionsJSON(path, in))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var got pkg.PatchStateResult
	require.NoError(t, json.Unmarshal(data, &got))
	assert.Equal(t, 1, got.Patched)
	require.Len(t, got.Resources, 1)
	assert.Equal(t, "azure-native:web:WebApp", got.Resources[0].Type)
	assert.Equal(t, "siteConfig.phpVersion", got.Resources[0].Differences[0].Path)
	assert.Equal(t, "5.6", got.Resources[0].Differences[0].Imported)
}

// A resource with only a removed placeholder and a note still appears in both
// reports: those lines are the only sign that an input is missing.
func TestCorrectionReports_DropAndNoteOnly(t *testing.T) {
	t.Parallel()
	const note = "subscriptionId left unset: the program's value is secret in the preview"
	in := &pkg.PatchStateResult{Patched: 1, Resources: []pkg.ResourceCorrections{{
		URN:   "urn:p",
		Type:  "pulumi:providers:azure",
		Drops: []providers.FieldChange{{Path: "subscriptionId", Value: "[secret]", Reason: "saved-placeholder", Evidence: "secret"}},
		Notes: []string{note},
	}}}

	var buf bytes.Buffer
	printCorrections(&buf, in)
	assert.Contains(t, buf.String(), "drop    subscriptionId (saved-placeholder, secret)")
	assert.Contains(t, buf.String(), "note    "+note)

	path := filepath.Join(t.TempDir(), "report.json")
	require.NoError(t, writeCorrectionsJSON(path, in))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var got pkg.PatchStateResult
	require.NoError(t, json.Unmarshal(data, &got))
	require.Len(t, got.Resources, 1)
	assert.Equal(t, []string{note}, got.Resources[0].Notes)
	assert.Equal(t, "subscriptionId", got.Resources[0].Drops[0].Path)
}
