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

func newCheckCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "check",
		Short: "Review a program against the cloud without changing anything",
	}
	cmd.AddCommand(newCheckCoverageCmd())
	return cmd
}

func init() { rootCmd.AddCommand(newCheckCmd()) }

func newCheckCoverageCmd() *cobra.Command {
	var importPath, previewPath, statePath, inventoryPath, excludePath, subscription, version, jsonPath string
	var failOnGaps bool
	cmd := &cobra.Command{
		Use:   "coverage",
		Short: "Compare the resources a program declares with a list of live resources",
		Long: `Report whether a program covers the live resources it should manage. It
never imports, writes state or edits the program.

The program's resources come from one of:
  --import-file   an import file from "pulumi preview --import-file", before
                  import. Give --preview-json to fill missing Azure IDs from
                  the program first, as "resolve program" does.
  --state         "pulumi stack export" output, after import. Use this for
                  AWS, whose IDs are assigned by AWS; each resource is matched
                  by its ID and its ARN.

--inventory lists the live resources: one ID per line, or the JSON from
Azure Resource Graph, "az resource list", AWS Resource Explorer or the
Resource Groups Tagging API. --exclude lists live resources left unmanaged
on purpose, in the same formats; * matches within one path segment, and a
trailing /** matches everything under a path.

  az resource list -g my-rg --query "[].id" -o tsv > live.txt
  pulumi preview --import-file import.json --json > preview.json
  pulumi-tool-import check coverage --import-file import.json \
    --preview-json preview.json --inventory live.txt

The report has:
  undeclared     live resources the program doesn't declare
  no live match  declared resources whose ID isn't in the inventory
  not listed     declared Azure resources the inventory leaves out by design
                 (children such as subnets, and resource groups)
  no ID          declared resources whose ID isn't known yet
  matched        declared resources found in the inventory`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if (importPath == "") == (statePath == "") {
				return errors.New("give exactly one of --import-file or --state")
			}
			program, err := coverageProgram(cmd, importPath, previewPath, statePath, subscription, version)
			if err != nil {
				return err
			}
			inventory, err := readIDList(inventoryPath, "inventory")
			if err != nil {
				return err
			}
			var exclusions []string
			if excludePath != "" {
				if exclusions, err = readIDList(excludePath, "exclusions"); err != nil {
					return err
				}
			}
			rep := pkg.CheckCoverage(program, inventory, exclusions)
			printCoverage(cmd.OutOrStdout(), &rep)
			if jsonPath != "" {
				out, err := json.MarshalIndent(&rep, "", "  ")
				if err != nil {
					return err
				}
				if err := os.WriteFile(jsonPath, out, 0o644); err != nil {
					return fmt.Errorf("writing report: %w", err)
				}
			}
			if failOnGaps && rep.HasGaps() {
				cmd.SilenceUsage = true
				return errors.New("the program and the inventory disagree")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&importPath, "import-file", "", "Import file for the program (before import)")
	cmd.Flags().StringVar(&previewPath, "preview-json", "", "\"pulumi preview --json\" output, to fill missing Azure IDs in --import-file")
	cmd.Flags().StringVar(&statePath, "state", "", "\"pulumi stack export\" output (after import)")
	cmd.Flags().StringVar(&inventoryPath, "inventory", "", "Live resource IDs: one per line, or inventory JSON")
	cmd.Flags().StringVar(&excludePath, "exclude", "", "Live resources left unmanaged on purpose, in the same formats")
	cmd.Flags().StringVar(&subscription, "subscription", "", "Subscription ID (default $ARM_SUBSCRIPTION_ID)")
	cmd.Flags().StringVar(&version, "azure-native-version", "", "azure-native version for entries without one (azure-native entries only)")
	cmd.Flags().StringVar(&jsonPath, "json", "", "Also write the report as JSON to this path")
	cmd.Flags().BoolVar(&failOnGaps, "fail-on-gaps", false, "Exit non-zero when there are undeclared resources or declared resources with no live match")
	_ = cmd.MarkFlagRequired("inventory")
	return cmd
}

func coverageProgram(cmd *cobra.Command, importPath, previewPath, statePath, subscription, version string,
) ([]pkg.CoverageResource, error) {
	if statePath != "" {
		data, err := os.ReadFile(statePath)
		if err != nil {
			return nil, fmt.Errorf("reading state: %w", err)
		}
		return pkg.CoverageFromStackExport(data)
	}
	data, err := os.ReadFile(importPath)
	if err != nil {
		return nil, fmt.Errorf("reading import file: %w", err)
	}
	var f pkg.ImportFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("parsing import file: %w", err)
	}
	if previewPath != "" {
		preview, err := readPreview(previewPath)
		if err != nil {
			return nil, err
		}
		s, err := pkg.NewAzureNativeStrategy("", subscriptionDefault(subscription))
		if err != nil {
			return nil, err
		}
		res := pkg.ResolveProgramImportIDs(&f, preview, s, subscriptionDefault(subscription), version)
		for _, n := range res.Notes {
			fmt.Fprintf(cmd.ErrOrStderr(), "  NOTE: %s\n", n)
		}
	}
	return pkg.CoverageFromImportFile(&f), nil
}

func readIDList(path, what string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", what, err)
	}
	ids, err := pkg.ParseInventory(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return ids, nil
}

func printCoverage(w io.Writer, r *pkg.CoverageReport) {
	section := func(title, hint string, lines []string) {
		fmt.Fprintf(w, "%s (%d)", title, len(lines))
		if hint != "" && len(lines) > 0 {
			fmt.Fprintf(w, ": %s", hint)
		}
		fmt.Fprintln(w)
		for _, l := range lines {
			fmt.Fprintf(w, "  %s\n", l)
		}
	}
	resources := func(rs []pkg.CoverageResource) []string {
		var out []string
		for _, r := range rs {
			if len(r.IDs) > 0 {
				out = append(out, fmt.Sprintf("%s  %s", r.Label, r.IDs[0]))
			} else {
				out = append(out, r.Label)
			}
		}
		return out
	}
	var matched []string
	for _, m := range r.Matched {
		matched = append(matched, fmt.Sprintf("%s  %s", m.Label, m.ID))
	}
	section("Undeclared", "declare these in the program, or list them in --exclude", r.Undeclared)
	section("No live match", "check the names and inputs that build these IDs", resources(r.NoLiveMatch))
	section("Not listed", "the inventory leaves these out by design", resources(r.NotListed))
	section("No ID", "fill IDs with --preview-json or resolve program, or check after import with --state", resources(r.NoID))
	section("Excluded", "", r.Excluded)
	section("Matched", "", matched)
}
