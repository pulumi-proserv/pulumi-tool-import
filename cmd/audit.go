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
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg"
)

func newAuditCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "audit",
		Short: "Report on imported resources without changing anything",
	}
	addStrictFlag(cmd)
	cmd.AddCommand(newAuditUnmanagedCmd())
	return cmd
}

func init() { rootCmd.AddCommand(newAuditCmd()) }

func newAuditUnmanagedCmd() *cobra.Command {
	var statePath, previewPath, jsonPath string
	var failOnUnmanaged bool
	cmd := &cobra.Command{
		Use:   "unmanaged",
		Short: "List live settings the program doesn't declare that preview can never show",
		Long: `List, per imported resource, the settings that hold a live value the
program doesn't declare and that preview will never show changing.

For Terraform-bridged packages (pulumi-azure, aws), an Optional+Computed
field the program leaves out keeps whatever value the cloud holds: preview
shows no difference, a change made outside Pulumi stays unseen, and
removing the field from the program doesn't reset it. A clean preview after
import can hide settings someone made by hand. Declare the ones that matter
(security, scaling, networking) with their current value.

Fields the program leaves out whose value is the schema default are only
counted: a change to them would show in preview.

The schema comes from the bridged provider version each resource uses, so
the provider plugin must be installed (pulumi import installs it). Nothing
in state or the cloud changes.

  pulumi stack export > state.json
  pulumi preview --json --show-sames > preview.json
  pulumi-tool-import audit unmanaged --state state.json --preview-json preview.json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			stateData, err := os.ReadFile(statePath)
			if err != nil {
				return fmt.Errorf("reading state: %w", err)
			}
			preview, err := readPreview(previewPath)
			if err != nil {
				return err
			}
			rep, err := pkg.AuditUnmanaged(stateData, preview, pkg.BridgedTFSchemas())
			if err != nil {
				return err
			}
			printUnmanaged(cmd.OutOrStdout(), rep)
			if err := checkUnsupported(cmd, cmd.ErrOrStderr(), rep.Unsupported); err != nil {
				return err
			}
			if jsonPath != "" {
				out, err := json.MarshalIndent(rep, "", "  ")
				if err != nil {
					return err
				}
				if err := os.WriteFile(jsonPath, out, 0o644); err != nil {
					return fmt.Errorf("writing report: %w", err)
				}
			}
			if failOnUnmanaged && rep.Count() > 0 {
				cmd.SilenceUsage = true
				return errors.New("the program leaves live settings unmanaged")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&statePath, "state", "", "\"pulumi stack export\" output, after import")
	cmd.Flags().StringVar(&previewPath, "preview-json", "", "\"pulumi preview --json --show-sames\" output for the same stack")
	cmd.Flags().StringVar(&jsonPath, "json", "", "Also write the report as JSON to this path")
	cmd.Flags().BoolVar(&failOnUnmanaged, "fail-on-unmanaged", false, "Exit non-zero when any setting is unmanaged")
	for _, f := range []string{"state", "preview-json"} {
		_ = cmd.MarkFlagRequired(f)
	}
	return cmd
}

func printUnmanaged(w io.Writer, r *pkg.UnmanagedReport) {
	fmt.Fprintf(w, "Unmanaged settings: %d\n", r.Count())
	for _, res := range r.Resources {
		if len(res.Settings) == 0 {
			continue
		}
		fmt.Fprintf(w, "%s\n", res.URN)
		for _, s := range res.Settings {
			fmt.Fprintf(w, "  unmanaged  %s = %s\n", s.Path, brief(s.Value))
		}
		if res.MatchesDefault > 0 {
			fmt.Fprintf(w, "  (%d more left out at the schema default)\n", res.MatchesDefault)
		}
	}
	if r.Count() > 0 {
		fmt.Fprintln(w, "\nPreview never shows these changing. Declare the ones that matter with their")
		fmt.Fprintln(w, "current value, so the program describes the resource and changes show up.")
	}
}
