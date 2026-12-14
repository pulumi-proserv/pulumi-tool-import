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

// Command azurenativespec generates data/azure-native-spec-fields.json: for
// each azure-native resource type, the body properties of the PUT operation
// at the API version and ARM path the provider's metadata records, classified
// from the Azure REST API specs as read_only (readOnly, or x-ms-mutability
// without create or update) or create_only (x-ms-mutability without update).
//
// The specs come from a local azure-rest-api-specs checkout (--specs) or are
// sparse-cloned at a pinned revision (--specs-ref) into --work. The pin
// azure-native uses is its azure-rest-api-specs submodule at the release tag.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/azurenative"
)

// defaultTypes are the resource types of the #128 import.
var defaultTypes = []string{
	"azure-native:network:PrivateDnsZoneGroup",
	"azure-native:network:PrivateEndpoint",
	"azure-native:network:Subnet",
	"azure-native:network:VirtualNetwork",
	"azure-native:network:VirtualNetworkPeering",
	"azure-native:resources:ResourceGroup",
	"azure-native:web:AppServicePlan",
	"azure-native:web:WebApp",
	"azure-native:web:WebAppSlot",
}

const specsRepo = "Azure/azure-rest-api-specs"

func main() {
	version := flag.String("version", "", "azure-native provider version; metadata is read from the installed plugin")
	metadataPath := flag.String("metadata", "", "metadata-compact.json to use instead of the plugin's")
	specs := flag.String("specs", "", "local azure-rest-api-specs checkout")
	specsRef := flag.String("specs-ref", "", "azure-rest-api-specs revision to sparse-clone into --work")
	work := flag.String("work", "", "directory for the --specs-ref clone")
	revision := flag.String("revision", "", "revision to record for --specs (default: its git HEAD)")
	types := flag.String("types", strings.Join(defaultTypes, ","), "comma-separated resource types")
	out := flag.String("out", "", "file to write")
	check := flag.Bool("check", false, "compare with --out instead of writing it")
	flag.Parse()
	if err := run(*version, *metadataPath, *specs, *specsRef, *work, *revision, *types, *out, *check); err != nil {
		fmt.Fprintln(os.Stderr, "azurenativespec:", err)
		os.Exit(1)
	}
}

func run(version, metadataPath, specs, specsRef, work, revision, typeList, out string, check bool) error {
	if version == "" || out == "" {
		return fmt.Errorf("--version and --out are required")
	}
	if (specs == "") == (specsRef == "") {
		return fmt.Errorf("give exactly one of --specs and --specs-ref")
	}
	types := strings.Split(typeList, ",")
	sort.Strings(types)

	var meta *azurenative.Metadata
	var err error
	if metadataPath != "" {
		var data []byte
		if data, err = os.ReadFile(metadataPath); err == nil {
			meta, err = azurenative.Parse(data)
		}
	} else {
		meta, err = azurenative.NewLoader().Load(version)
	}
	if err != nil {
		return err
	}

	if specsRef != "" {
		if work == "" {
			return fmt.Errorf("--specs-ref needs --work")
		}
		specs = filepath.Join(work, "azure-rest-api-specs")
		if err := sparseClone(specs, specsRef, specDirs(meta, types)); err != nil {
			return err
		}
		revision = specsRef
	}
	if revision == "" {
		head, err := exec.Command("git", "-C", specs, "rev-parse", "HEAD").Output()
		if err != nil {
			return fmt.Errorf("reading the specs revision (or pass --revision): %w", err)
		}
		revision = strings.TrimSpace(string(head))
	}

	result, err := generate(meta, specs, types)
	if err != nil {
		return err
	}
	result.ProviderVersion = version
	result.Specs = azurenative.SpecSource{Repo: specsRepo, Revision: revision}
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	for typ, why := range result.Unresolved {
		fmt.Fprintf(os.Stderr, "azurenativespec: %s unresolved: %s\n", typ, why)
	}
	if check {
		current, err := os.ReadFile(out)
		if err != nil {
			return err
		}
		if !bytes.Equal(current, data) {
			return fmt.Errorf("%s is out of date; rerun without --check", out)
		}
		return nil
	}
	return os.WriteFile(out, data, 0o600)
}

var namespaceRE = regexp.MustCompile(`(?i)/providers/Microsoft\.([A-Za-z]+)/`)

// specDirs guesses the specification/<service> directories the types need:
// the lowercased namespace after "Microsoft.", "resources" for paths with no
// provider namespace (resource groups), and the shared common-types.
func specDirs(meta *azurenative.Metadata, types []string) []string {
	set := map[string]bool{"common-types": true}
	for _, typ := range types {
		res := meta.Resource(typ)
		if res == nil {
			continue
		}
		m := namespaceRE.FindAllStringSubmatch(res.Path, -1)
		if len(m) == 0 {
			set["resources"] = true
			continue
		}
		set[strings.ToLower(m[len(m)-1][1])] = true
	}
	return sortedKeys(set)
}

// sparseClone fetches one revision of the specs repo with only the given
// specification directories checked out.
func sparseClone(dir, ref string, dirs []string) error {
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if err := git(dir, "init", "-q"); err != nil {
			return err
		}
		if err := git(dir, "remote", "add", "origin", "https://github.com/"+specsRepo); err != nil {
			return err
		}
	}
	patterns := []string{"sparse-checkout", "set", "--no-cone"}
	for _, d := range dirs {
		if d == "common-types" {
			patterns = append(patterns, "/specification/common-types/")
		} else {
			patterns = append(patterns, "/specification/"+d+"/resource-manager/")
		}
	}
	if err := git(dir, patterns...); err != nil {
		return err
	}
	if err := git(dir, "fetch", "-q", "--depth", "1", "--filter=blob:none", "origin", ref); err != nil {
		return err
	}
	// A blobless checkout requests every blob in one batch, which GitHub
	// refuses (HTTP 400) unless the request is sent unchunked. Blobs already
	// fetched are kept, so a retry also makes progress.
	if err := git(dir, "config", "http.postBuffer", "524288000"); err != nil {
		return err
	}
	var err error
	for range 5 {
		if err = git(dir, "checkout", "-q", "FETCH_HEAD"); err == nil {
			return nil
		}
	}
	return err
}

func git(dir string, args ...string) error {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return nil
}
