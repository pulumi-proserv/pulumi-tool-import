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
	"encoding/json"
	"fmt"
	"os"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg"
	"github.com/pulumi-proserv/pulumi-tool-import/pkg/importid"
	"github.com/spf13/cobra"
)

// buildImportIDMatchCommand builds the import-id-match (TF resolve) command body.
// Reused by the hidden `import-id-match` alias and the `resolve tf` subcommand.
func buildImportIDMatchCommand(use string, hidden bool) *cobra.Command {
	var digestPath string
	var importFilePath string
	var mappingFile string
	var outPath string
	var formatsPath string

	cmd := &cobra.Command{
		Use:    use,
		Hidden: hidden,
		Short:  "Fill Pulumi import file IDs from a TF digest, using a mappings file",
		Long: `Fill the placeholder IDs in a Pulumi import file from a Terraform digest.

An entry is filled only when the mappings file pairs it with a Terraform
resource. Nothing is matched by type or by similar names. Entries no mapping
names keep their placeholder and are listed in the output.

Example:

  pulumi plugin run import -- resolve tf \
    --digest tf-digest.json \
    --import-file import.json \
    --mapping-file mappings.yaml \
    --out filled-import.json

Mapping file format, Terraform address to Pulumi resource:

  resources:
    "aws_s3_bucket.my_bucket": "my_bucket"
    "module.certs[\"a\"].aws_iot_certificate.cert": "certs-a/cert"

The value is the name the program gives the resource. When several resources
share that name, put the component's name in front of it: component/child.
`,
		RunE: func(cmd *cobra.Command, args []string) error {
			// Load TF digest.
			digestPtr, err := pkg.LoadDigest(digestPath)
			if err != nil {
				return err
			}
			digest := *digestPtr

			// Load import file.
			importData, err := os.ReadFile(importFilePath)
			if err != nil {
				return fmt.Errorf("reading import file: %w", err)
			}
			var importFile pkg.ImportFile
			if err := json.Unmarshal(importData, &importFile); err != nil {
				return fmt.Errorf("parsing import file: %w", err)
			}

			var resourceMappings map[string]string
			var mappingWarnings []string
			if mappingFile != "" {
				resourceMappings, mappingWarnings, err = pkg.LoadResourceMappings(mappingFile)
				if err != nil {
					return err
				}
			}

			// Run the fill logic (provider fields and nameTable are preserved
			// automatically since ImportEntry has Provider and ImportFile has NameTable).
			result, err := pkg.FillImportFile(&digest, &importFile, resourceMappings)
			if err != nil {
				return err
			}

			// Translate TF import IDs to Pulumi-expected formats.
			var formats *importid.Formats
			if formatsPath != "" {
				var err error
				formats, err = importid.LoadFormats(formatsPath)
				if err != nil {
					return err
				}
			}
			translation := pkg.TranslateImportIDsForProviders(&importFile, &digest, formats)
			translated := translation.Translated
			for _, note := range translation.Notes {
				fmt.Fprintf(os.Stderr, "  import ID: %s\n", note)
			}
			if err := checkUnsupported(cmd, os.Stderr, translation.Unsupported); err != nil {
				return err
			}

			// Write output.
			outData, err := json.MarshalIndent(&importFile, "", "    ")
			if err != nil {
				return fmt.Errorf("marshaling output: %w", err)
			}
			if err := os.WriteFile(outPath, outData, 0o644); err != nil {
				return fmt.Errorf("writing output file: %w", err)
			}

			// Print stats to stderr.
			fmt.Fprintf(os.Stderr, "Filled:    %d\n", result.Filled)
			fmt.Fprintf(os.Stderr, "Skipped:   %d (components)\n", result.Skipped)
			fmt.Fprintf(os.Stderr, "Unmatched: %d\n", result.Unmatched)
			for _, entry := range result.UnmatchedEntries {
				fmt.Fprintf(os.Stderr, "  %s\n", entry)
			}
			if result.Unmatched > 0 {
				fmt.Fprintln(os.Stderr, "Map each of these under \"resources\" in the mappings file, or remove it from the program if Terraform does not manage it.")
			}
			if translated > 0 {
				fmt.Fprintf(os.Stderr, "Translated: %d IDs\n", translated)
			}
			if translation.Unverified > 0 {
				fmt.Fprintf(os.Stderr, "Unverified: %d IDs retained without successful catalog composition; verify their import formats before importing.\n", translation.Unverified)
			}
			fmt.Fprintln(os.Stderr, "Filled counts matched IDs, not verified imports; catalog composition does not validate against the live provider.")
			for _, w := range append(mappingWarnings, result.Warnings...) {
				fmt.Fprintf(os.Stderr, "  WARNING: %s\n", w)
			}
			fmt.Fprintf(os.Stderr, "Output written to %s\n", outPath)

			// Always call this: with nothing to record it clears a sidecar
			// left by an earlier run.
			sidecarPath := nonImportablePath(outPath)
			if err := writeNonImportable(sidecarPath, result.NonImportable); err != nil {
				return fmt.Errorf("writing non-importable resources: %w", err)
			}
			if len(result.NonImportable) > 0 {
				printNonImportableWarning(result.NonImportable, sidecarPath)
			} else if !digest.ImportSupportChecked {
				// No resource was flagged, but nothing was checked either —
				// say so rather than letting silence read as a clean bill.
				fmt.Fprintf(os.Stderr, "\nNote: this digest was built without checking which resource "+
					"types support import,\nso resources that cannot be imported were not detected. "+
					"Re-run \"digest tf\" without\n--skip-import-check to have them found and left out "+
					"of the import file.\n")
			}

			return nil
		},
	}

	cmd.Flags().StringVar(&digestPath, "digest", "", "Path to tf-digest.json")
	cmd.Flags().StringVar(&importFilePath, "import-file", "", "Path to Pulumi import file (from pulumi preview --import-file)")
	cmd.Flags().StringVar(&mappingFile, "mapping-file", "", "YAML file mapping Terraform addresses to Pulumi resources; unmapped entries are not filled")
	cmd.Flags().StringVarP(&outPath, "out", "o", "", "Output path for the filled import file")
	cmd.Flags().StringVar(&formatsPath, "import-id-formats", "",
		"Override a provider-major catalog table with a file declaring its provider, pulumiVersion, and upstream version")

	cmd.MarkFlagRequired("digest")
	cmd.MarkFlagRequired("import-file")
	cmd.MarkFlagRequired("out")

	return cmd
}

func newImportIDMatchCmd() *cobra.Command { return buildImportIDMatchCommand("import-id-match", true) } // hidden alias

func init() {
	rootCmd.AddCommand(newImportIDMatchCmd())
}
