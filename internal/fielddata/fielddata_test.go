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

package fielddata

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg"
	"github.com/pulumi-proserv/pulumi-tool-import/pkg/azurenative"
)

// Each generated file must be exactly what its compiled-in value renders
// to, so a hand edit of a generated file fails here rather than being lost
// at the next regeneration. The header's provenance lines are kept as found.
func TestGeneratedFilesMatchTheirData(t *testing.T) {
	t.Parallel()
	values := map[string]any{
		"azure":                pkg.BuiltinFieldsFor("azure"),
		"azure-native":         azurenative.BuiltinFieldData(),
		"azure-native-spec":    azurenative.BuiltinSpecFields(),
		"azure-native-azurerm": azurenative.BuiltinAzurermFields(),
	}
	for name, v := range values {
		k := Kinds[name]
		existing, err := os.ReadFile(filepath.Join("..", "..", k.File))
		require.NoError(t, err, name)
		src, err := k.Source(v, provenance(existing, k)...)
		require.NoError(t, err, name)
		assert.True(t, bytes.Equal(existing, src), "%s does not match its data; regenerate it rather than editing it", k.File)
	}
}

// provenance reads the header lines a generator added after k.Maintained.
func provenance(src []byte, k Kind) []string {
	var out []string
	seen := false
	for _, line := range strings.Split(string(src), "\n") {
		if !strings.HasPrefix(line, "//") {
			if seen {
				break
			}
			continue
		}
		text := strings.TrimPrefix(strings.TrimPrefix(line, "//"), " ")
		if seen {
			out = append(out, text)
		}
		if text == k.Maintained {
			seen = true
		}
	}
	return out
}

func TestWriteJSONRejectsInvalidData(t *testing.T) {
	t.Parallel()
	err := Kinds["azure-native"].WriteJSON(t.TempDir(), []byte(`{"provider": "aws"}`), false)
	assert.ErrorContains(t, err, "azure-native")
}
