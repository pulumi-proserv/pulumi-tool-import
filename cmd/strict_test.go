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
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// strictParent mirrors the resolve and patch-state parents: --strict is
// their persistent flag.
func strictParent(child *cobra.Command) *cobra.Command {
	parent := &cobra.Command{Use: "resolve"}
	addStrictFlag(parent)
	parent.AddCommand(child)
	return parent
}

func TestResolveImportFile_Strict(t *testing.T) {
	dir := t.TempDir()
	importPath := filepath.Join(dir, "import.json")
	previewPath := filepath.Join(dir, "preview.json")
	outPath := filepath.Join(dir, "out.json")
	require.NoError(t, os.WriteFile(importPath,
		[]byte(`{"resources":[{"type":"gcp:storage/bucket:Bucket","name":"b"}]}`), 0o600))
	require.NoError(t, os.WriteFile(previewPath, []byte(`{"steps":[]}`), 0o600))

	for _, strict := range []bool{false, true} {
		_ = os.Remove(outPath)
		var stderr bytes.Buffer
		root := strictParent(newResolveProgramCmd())
		root.SetErr(&stderr)
		args := []string{"program", "--import-file", importPath, "--preview-json", previewPath, "-o", outPath}
		if strict {
			args = append(args, "--strict")
		}
		root.SetArgs(args)
		err := root.Execute()

		assert.Contains(t, stderr.String(),
			"UNSUPPORTED: gcp:storage/bucket:Bucket b: gcp import IDs not supported; supply them in the import file")
		if strict {
			assert.ErrorContains(t, err, "1 resource(s) not supported (--strict)")
			assert.NoFileExists(t, outPath, "--strict fails before writing")
		} else {
			assert.NoError(t, err)
			assert.FileExists(t, outPath)
		}
	}
}

func TestStrictFlagOnResolveAndPatchState(t *testing.T) {
	for _, path := range [][]string{
		{"resolve", "tf"}, {"resolve", "cfn"}, {"resolve", "program"},
		{"patch-state", "tf"}, {"patch-state", "cfn"}, {"patch-state", "program"},
	} {
		cmd, _, err := rootCmd.Find(path)
		require.NoError(t, err)
		assert.NotNil(t, cmd.InheritedFlags().Lookup("strict"), "%v", path)
	}
}

func TestImportFileCommandsRenamedToProgram(t *testing.T) {
	for _, parent := range []string{"resolve", "patch-state"} {
		cmd, _, err := rootCmd.Find([]string{parent, "import-file"})
		require.NoError(t, err)
		assert.Equal(t, "import-file", cmd.Name(), "the old name still runs")
		assert.Contains(t, cmd.Deprecated, parent+" program", "and names the new command")
		assert.NotNil(t, cmd.InheritedFlags().Lookup("strict"))
	}
}
