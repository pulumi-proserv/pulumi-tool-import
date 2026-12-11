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
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

// addStrictFlag adds --strict to a parent command, so each of its
// subcommands inherits it.
func addStrictFlag(cmd *cobra.Command) {
	cmd.PersistentFlags().Bool("strict", false,
		"Exit non-zero, before writing anything, when a resource's provider does not support this step")
}

// checkUnsupported prints one line per resource whose provider does not
// support the step. Under --strict it returns an error, which callers
// return before writing output; otherwise those resources are left as they
// are and the command carries on.
func checkUnsupported(cmd *cobra.Command, w io.Writer, lines []string) error {
	for _, l := range lines {
		fmt.Fprintf(w, "  UNSUPPORTED: %s\n", l)
	}
	strict, _ := cmd.Flags().GetBool("strict")
	if strict && len(lines) > 0 {
		return fmt.Errorf("%d resource(s) not supported (--strict)", len(lines))
	}
	return nil
}
