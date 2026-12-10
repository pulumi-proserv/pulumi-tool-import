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

// Command azurermimportids generates an importids/azure/v<N>/formats.json from
// a terraform-provider-azurerm checkout at the source pin's revision.
//
// azurerm's acceptance tests import with acceptance.TestData.ImportStep, which
// imports by the resource's state ID. Each such step is recorded as a "{id}"
// entry. A passing step with an explicit ImportStateId or ImportStateIdFunc
// is recorded as manual; one with ExpectError is a negative test and proves
// nothing. Types with no import step are left out.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/pulumi-proserv/pulumi-tool-import/importids/catalog"
)

func main() {
	sourcePath := flag.String("source", "", "importids/azure/v<N>/source.json")
	out := flag.String("out", "", "formats.json to write")
	checkout := flag.String("checkout", "", "terraform-provider-azurerm checkout at the source's upstreamRevision")
	check := flag.Bool("check", false, "compare with --out instead of writing it")
	flag.Parse()
	if err := run(*sourcePath, *out, *checkout, *check); err != nil {
		fmt.Fprintln(os.Stderr, "azurermimportids:", err)
		os.Exit(1)
	}
}

func run(sourcePath, out, checkout string, check bool) error {
	if sourcePath == "" || out == "" || checkout == "" {
		return fmt.Errorf("--source, --out and --checkout are required")
	}
	data, err := os.ReadFile(sourcePath)
	if err != nil {
		return err
	}
	var source catalog.Source
	if err := json.Unmarshal(data, &source); err != nil {
		return err
	}
	if source.Provider != "hashicorp/azurerm" || len(source.UpstreamRevision) != 40 {
		return fmt.Errorf("%s: want provider hashicorp/azurerm and a full upstreamRevision", sourcePath)
	}
	head, err := exec.Command("git", "-C", checkout, "rev-parse", "HEAD").Output()
	if err != nil {
		return fmt.Errorf("reading checkout revision: %w", err)
	}
	if got := strings.TrimSpace(string(head)); got != source.UpstreamRevision {
		return fmt.Errorf("checkout is at %s, source pins %s", got, source.UpstreamRevision)
	}
	types, err := scan(checkout)
	if err != nil {
		return err
	}
	formats := catalog.Formats{
		Provider:         source.Provider,
		Version:          source.UpstreamVersion,
		PulumiVersion:    source.PulumiVersion,
		UpstreamRevision: source.UpstreamRevision,
		Types:            types,
	}
	if err := formats.Validate(); err != nil {
		return err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(formats); err != nil {
		return err
	}
	if check {
		existing, err := os.ReadFile(out)
		if err != nil {
			return err
		}
		if !bytes.Equal(existing, buf.Bytes()) {
			return fmt.Errorf("%s is stale; regenerate it", out)
		}
		return nil
	}
	return os.WriteFile(out, buf.Bytes(), 0o644)
}
