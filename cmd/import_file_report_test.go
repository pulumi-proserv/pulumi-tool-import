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
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg"
	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
)

func TestPrintCorrections_ListsProgramFixes(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	printCorrections(&buf, &pkg.PatchStateResult{Resources: []pkg.ResourceCorrections{
		{URN: "urn:a", Differences: []providers.Difference{
			{Path: "tags", Why: "map replaced as whole", Fix: `add tags["k"] = "v" in the program to match Azure`},
			{Path: "phpVersion", Why: "unverified"},
		}},
		{URN: "urn:b", Differences: []providers.Difference{
			{Path: "reserved", Why: "create-only", Fix: "set reserved = false in the program to match Azure"},
		}},
	}})
	assert.Equal(t, `Patched:   0
No data:   0
urn:a
  report  tags: map replaced as whole
          fix: add tags["k"] = "v" in the program to match Azure
  report  phpVersion: unverified
urn:b
  report  reserved: create-only
          fix: set reserved = false in the program to match Azure

Program changes (2):
  urn:a
    add tags["k"] = "v" in the program to match Azure
  urn:b
    set reserved = false in the program to match Azure
`, buf.String())
}
