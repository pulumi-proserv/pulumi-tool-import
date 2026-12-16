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
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg"
)

func readPreview(path string) (*pkg.PreviewDigest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading preview JSON: %w", err)
	}
	return pkg.ParsePreviewJSON(data)
}

func subscriptionDefault(flag string) string {
	if flag != "" {
		return flag
	}
	return os.Getenv("ARM_SUBSCRIPTION_ID")
}

// renamed registers c under its old name: hidden, with a notice that
// names the new command.
func renamed(c *cobra.Command, oldName, newPath string) *cobra.Command {
	c.Use = oldName
	c.Deprecated = fmt.Sprintf("use %q; the source is the program, read from its preview", newPath)
	return c
}

func newResolveProgramCmd() *cobra.Command {
	var importPath, previewPath, fieldsPath, version, subscription, outPath string
	cmd := &cobra.Command{
		Use:   "program",
		Short: "Fill Azure import IDs from the program's inputs and ARM ID templates",
		Long: `Fill missing IDs in a Pulumi import file from the program that will own
the resources, for resources with no Terraform or CloudFormation source.

An Azure import ID is the resource's ARM ID, which the program's inputs
determine. Each ID fills its type's ARM ID template from the program's
inputs (from a preview of the same program), the ARM IDs the resource
refers to (a slot's web app, a database's server, a dependency's resolved
ID, a Pulumi ancestor) and the subscription.

  - azure (pulumi-azure): the built-in templates, from the azurerm release
    pulumi-azure bridges.
  - azure-native: the provider's ARM path templates, read from the installed
    plugin for --azure-native-version and cached.

Other packages are reported as unsupported; supply their IDs in the file.

  pulumi preview --import-file import.json --json > preview.json
  pulumi-tool-import resolve program --import-file import.json \
    --preview-json preview.json -o import.json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			data, err := os.ReadFile(importPath)
			if err != nil {
				return fmt.Errorf("reading import file: %w", err)
			}
			var importFile pkg.ImportFile
			if err := json.Unmarshal(data, &importFile); err != nil {
				return fmt.Errorf("parsing import file: %w", err)
			}
			preview, err := readPreview(previewPath)
			if err != nil {
				return err
			}
			s, err := pkg.NewAzureNativeStrategy(fieldsPath, subscriptionDefault(subscription))
			if err != nil {
				return err
			}
			res := pkg.ResolveProgramImportIDs(&importFile, preview, s, subscriptionDefault(subscription), version)
			if err := checkUnsupported(cmd, cmd.ErrOrStderr(), res.Unsupported); err != nil {
				return err
			}
			out, err := json.MarshalIndent(&importFile, "", "    ")
			if err != nil {
				return err
			}
			if err := os.WriteFile(outPath, out, 0o644); err != nil {
				return fmt.Errorf("writing output file: %w", err)
			}
			w := cmd.ErrOrStderr()
			fmt.Fprintf(w, "Filled:      %d\n", res.Filled)
			fmt.Fprintf(w, "Already set: %d\n", res.AlreadySet)
			fmt.Fprintf(w, "Unresolved:  %d\n", res.Unresolved)
			for _, n := range res.Notes {
				fmt.Fprintf(w, "  NOTE: %s\n", n)
			}
			fmt.Fprintf(w, "Output written to %s\n", outPath)
			return nil
		},
	}
	cmd.Flags().StringVar(&importPath, "import-file", "", "Pulumi import file to fill")
	cmd.Flags().StringVar(&previewPath, "preview-json", "", "\"pulumi preview --json\" output for the same program")
	cmd.Flags().StringVar(&version, "azure-native-version", "", "azure-native version for entries without one (azure-native entries only)")
	cmd.Flags().StringVar(&subscription, "subscription", "", "Subscription ID (default $ARM_SUBSCRIPTION_ID)")
	cmd.Flags().StringVar(&fieldsPath, "fields", "", fieldsOverrideHelp)
	cmd.Flags().StringVarP(&outPath, "out", "o", "", "Output path for the filled import file")
	for _, f := range []string{"import-file", "preview-json", "out"} {
		_ = cmd.MarkFlagRequired(f)
	}
	return cmd
}

func newPatchStateProgramCmd() *cobra.Command {
	var statePath, previewPath, fieldsPath, outPath, reportPath string
	var dryRun, withoutAzurerm bool
	cmd := &cobra.Command{
		Use:   "program",
		Short: "Correct imported state against the program's inputs",
		Long: `Compare each imported azure-native resource with the program's checked
inputs from "pulumi preview --json" and correct its stored inputs:

  add     program values the import lacks that equal the schema default, the
          live output, or what field data says Azure's absence means
  drop    import-only fields the provider re-reads (maintainSubResourceIfUnset),
          field data marks omit_safe, or the REST API spec marks read-only
  report  every other import-only field, every map (tags) the program would
          replace, and fields the spec marks create-only; these stay in
          state for preview to show. Where one program change clears a
          difference by matching Azure, it is printed as "fix:" and listed
          again under "Program changes". Prefer those program changes to
          ignoreChanges, which hides what the program manages; keep
          ignoreChanges for values the program cannot declare.

Outputs are never changed. Component resources get the program inputs that
import does not record. The field data, spec classes and azurerm data are
built in.

Terraform-bridged packages (pulumi-azure, aws): for the fields their Read
never returns (from the built-in field data), the schema default is written
where the program leaves the field out or sets the default. Nothing can
check any other program value against the cloud, so it, and every secret
such as a password, is reported and left unset: preview shows an update and
up sends the program's value. Fields Read does return always keep the
cloud's value.

  pulumi stack export > state.json
  pulumi preview --json > preview.json
  pulumi-tool-import patch-state program --state state.json \
    --preview-json preview.json -o patched.json
  pulumi stack import --file patched.json && pulumi preview`,
		RunE: func(cmd *cobra.Command, args []string) error {
			stateData, err := os.ReadFile(statePath)
			if err != nil {
				return fmt.Errorf("reading state: %w", err)
			}
			preview, err := readPreview(previewPath)
			if err != nil {
				return err
			}
			s, err := pkg.NewAzureNativeStrategy(fieldsPath, "")
			if err != nil {
				return err
			}
			if withoutAzurerm {
				s.Azurerm = nil
			}
			out, result, err := pkg.PatchStateFromPreview(stateData, preview,
				pkg.NewImportFilePatchRegistry(s, pkg.BuiltinFieldData()))
			if err != nil {
				return err
			}
			printCorrections(cmd.ErrOrStderr(), result)
			if reportPath != "" {
				if err := writeCorrectionsJSON(reportPath, result); err != nil {
					return err
				}
			}
			if err := checkUnsupported(cmd, cmd.ErrOrStderr(), result.Unsupported); err != nil {
				return err
			}
			if dryRun {
				return nil
			}
			if err := os.WriteFile(outPath, out, 0o644); err != nil {
				return fmt.Errorf("writing output file: %w", err)
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "Output written to %s\n", outPath)
			return nil
		},
	}
	cmd.Flags().StringVar(&statePath, "state", "", "\"pulumi stack export\" output after import")
	cmd.Flags().StringVar(&previewPath, "preview-json", "", "\"pulumi preview --json\" output against that state")
	cmd.Flags().StringVar(&fieldsPath, "fields", "", fieldsOverrideHelp)
	// The write test reads the report's reasons; it turns the azurerm
	// labels off so they read as plain "unverified".
	cmd.Flags().BoolVar(&withoutAzurerm, "without-azurerm-evidence", false,
		"Do not label fields that a pulumi-azure import would not record")
	_ = cmd.Flags().MarkHidden("without-azurerm-evidence")
	cmd.Flags().StringVarP(&outPath, "out", "o", "", "Output path for the patched state")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Print the report without writing state")
	cmd.Flags().StringVar(&reportPath, "report-json", "",
		"Also write the corrections as JSON (adds, drops, differences with fixes, notes), for tools")
	for _, f := range []string{"state", "preview-json"} {
		_ = cmd.MarkFlagRequired(f)
	}
	cmd.PreRunE = func(cmd *cobra.Command, args []string) error {
		if !dryRun && outPath == "" {
			return fmt.Errorf("--out is required unless --dry-run is set")
		}
		return nil
	}
	return cmd
}

func printCorrections(w io.Writer, r *pkg.PatchStateResult) {
	fmt.Fprintf(w, "Patched:   %d\n", r.Patched)
	fmt.Fprintf(w, "No data:   %d\n", r.NoFields)
	for _, rc := range r.Resources {
		fmt.Fprintf(w, "%s\n", rc.URN)
		for _, a := range rc.Adds {
			fmt.Fprintf(w, "  add     %s = %s (%s, %s)\n", a.Path, brief(a.Value), a.Reason, a.Evidence)
		}
		for _, d := range rc.Drops {
			fmt.Fprintf(w, "  drop    %s (%s, %s)\n", d.Path, d.Reason, d.Evidence)
		}
		for _, d := range rc.Differences {
			fmt.Fprintf(w, "  report  %s: %s\n", d.Path, d.Why)
			if d.Fix != "" {
				fmt.Fprintf(w, "          fix: %s\n", d.Fix)
			}
		}
		for _, n := range rc.Notes {
			fmt.Fprintf(w, "  note    %s\n", n)
		}
	}
	printProgramFixes(w, r)
}

// printProgramFixes gathers the program changes that would clear reported
// differences, so they can be made in one pass.
func printProgramFixes(w io.Writer, r *pkg.PatchStateResult) {
	n := 0
	for _, rc := range r.Resources {
		for _, d := range rc.Differences {
			if d.Fix != "" {
				n++
			}
		}
	}
	if n == 0 {
		return
	}
	fmt.Fprintf(w, "\nProgram changes (%d):\n", n)
	fmt.Fprintln(w, "  Declare these values in the program. Use ignoreChanges only for a value the")
	fmt.Fprintln(w, "  program cannot declare, with a comment saying why.")
	for _, rc := range r.Resources {
		header := false
		for _, d := range rc.Differences {
			if d.Fix == "" {
				continue
			}
			if !header {
				fmt.Fprintf(w, "  %s\n", rc.URN)
				header = true
			}
			fmt.Fprintf(w, "    %s\n", d.Fix)
		}
	}
}

// writeCorrectionsJSON writes the patch-state result for tools such as the
// azure-native write test, which reads the reported differences.
func writeCorrectionsJSON(path string, r *pkg.PatchStateResult) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling report: %w", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("writing report: %w", err)
	}
	return nil
}

func brief(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	if len(b) > 60 {
		return string(b[:57]) + "..."
	}
	return string(b)
}
