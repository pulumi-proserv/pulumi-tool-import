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

package main

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pulumi-proserv/pulumi-tool-import/importids/catalog"
	"github.com/pulumi-proserv/pulumi-tool-import/internal/fielddata"
	"github.com/pulumi-proserv/pulumi-tool-import/pkg/azurenative"
)

// azurermFields is the azurerm data in the JSON shape
// azurenative.ParseAzurermFields reads: for each azure-native type, the
// input paths azurerm knows but a pulumi-azure import would not record as
// an input. It is written as pkg/azurenative/zz_azurerm_fields.go.
type azurermFields struct {
	Comment         string                         `json:"_comment"`
	Provider        string                         `json:"provider"`
	ProviderVersion string                         `json:"providerVersion"`
	Azurerm         sourcePin                      `json:"azurerm"`
	PulumiAzure     string                         `json:"pulumiAzure"`
	Resources       map[string]*azurermFieldsEntry `json:"resources"`
	Unresolved      map[string]string              `json:"unresolved,omitempty"`
}

type sourcePin struct {
	Version  string `json:"version"`
	Revision string `json:"revision"`
}

type azurermFieldsEntry struct {
	APIVersion string `json:"apiVersion"`
	// Azurerm lists the azurerm resources whose imports were combined: a
	// path is recorded if any of them records it.
	Azurerm []string `json:"azurerm"`
	// NotRecorded maps a dotted SDK path ("x[]" for array elements before
	// a further step) to why: "not read", or "output only (<attr>)". A path
	// covers its descendants.
	NotRecorded map[string]string `json:"notRecorded"`
}

// specTypes lists the types of a spec fields file, sorted.
func specTypes() []string {
	var out []string
	for t := range azurenative.BuiltinSpecFields().Resources {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// runGenerate checks the checkouts against the pins, then writes or checks
// the data file.
func runGenerate(sourcePath, checkout, pulumiAzure, version string, natives []string, root string, check bool) error {
	if checkout == "" || pulumiAzure == "" || len(natives) == 0 || natives[0] == "" {
		return fmt.Errorf("--azurerm, --pulumi-azure and --types are required")
	}
	var source catalog.Source
	if err := readJSONFile(sourcePath, &source); err != nil {
		return err
	}
	head, err := exec.Command("git", "-C", checkout, "rev-parse", "HEAD").Output()
	if err != nil {
		return fmt.Errorf("reading azurerm checkout revision: %w", err)
	}
	if got := strings.TrimSpace(string(head)); got != source.UpstreamRevision {
		return fmt.Errorf("azurerm checkout is at %s, %s pins %s", got, sourcePath, source.UpstreamRevision)
	}
	tag, err := exec.Command("git", "-C", pulumiAzure, "describe", "--tags", "--exact-match").Output()
	if err != nil {
		return fmt.Errorf("pulumi-azure checkout is not at a tag: %w", err)
	}
	if got := strings.TrimSpace(string(tag)); got != source.PulumiVersion {
		return fmt.Errorf("pulumi-azure checkout is at %s, %s pins %s", got, sourcePath, source.PulumiVersion)
	}
	doc, err := generateFields(checkout, pulumiAzure, version, natives)
	if err != nil {
		return err
	}
	doc.Azurerm = sourcePin{Version: source.UpstreamVersion, Revision: source.UpstreamRevision}
	doc.PulumiAzure = source.PulumiVersion
	data, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	return fielddata.Kinds["azure-native-azurerm"].WriteJSON(root, data, check,
		fmt.Sprintf("From azurerm %s and pulumi-azure %s for azure-native %s.", source.UpstreamVersion,
			source.PulumiVersion, version))
}

// generateFields builds the data for the given azure-native types.
func generateFields(checkout, pulumiAzure, version string, natives []string) (*azurermFields, error) {
	ps, err := loadPulumiSchema(filepath.Join(pulumiAzure, "provider/cmd/pulumi-resource-azure"))
	if err != nil {
		return nil, err
	}
	md, err := azurenative.NewLoader().Load(version)
	if err != nil {
		return nil, err
	}
	indexWireNames(md)
	a, ds, err := discover(checkout, md, ps.tokens, natives)
	if err != nil {
		return nil, err
	}
	doc := &azurermFields{Provider: azurenative.Package, ProviderVersion: version,
		Resources: map[string]*azurermFieldsEntry{}, Unresolved: map[string]string{}}
	for _, d := range ds {
		if len(d.Resources) == 0 {
			doc.Unresolved[d.Native] = d.Unresolved
			continue
		}
		res := md.Resource(d.Native)
		var facts []*rmFacts
		var states []*stateResource
		e := &azurermFieldsEntry{APIVersion: res.APIVersion}
		for _, r := range d.Resources {
			f, err := analyse(a, md, r)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", r.Name, err)
			}
			s, err := importState(a, md, ps, r)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", r.Name, err)
			}
			facts, states = append(facts, f), append(states, s)
			e.Azurerm = append(e.Azurerm, r.Name)
		}
		sort.Strings(e.Azurerm)
		e.NotRecorded = notRecorded(nativeIndex(md, res), facts, states)
		// Path parameters (name, resourceGroupName) name the resource; the
		// patcher handles them from the ID.
		for _, p := range res.PUT {
			if p.Location == "path" && p.Value != nil {
				delete(e.NotRecorded, p.Name)
				delete(e.NotRecorded, p.Value.SdkName)
			}
		}
		doc.Resources[d.Native] = e
	}
	if len(doc.Unresolved) == 0 {
		doc.Unresolved = nil
	}
	return doc, nil
}

// notRecorded classifies every azure-native input path azurerm knows: it is
// recorded when an attribute the import keeps as an input carries it, an
// ancestor or a descendant of it; otherwise it is not recorded. Paths
// azurerm's API version lacks are left out. Only the topmost not-recorded
// path of a subtree is kept.
func notRecorded(index map[string][]string, facts []*rmFacts, states []*stateResource) map[string]string {
	var inState, outOnly []stateAttr
	for _, s := range states {
		for _, a := range s.Attrs {
			a.TF = s.Name + ":" + a.TF
			if a.InState {
				inState = append(inState, a)
			} else {
				outOnly = append(outOnly, a)
			}
		}
	}
	related := func(w, n string) bool {
		return w == n || strings.HasPrefix(w, n+".") || strings.HasPrefix(n, w+".")
	}
	carries := func(attrs []stateAttr, n string) []string {
		var out []string
		for _, a := range attrs {
			for _, w := range a.ARM {
				if related(w, n) {
					out = append(out, a.TF)
					break
				}
			}
		}
		sort.Strings(out)
		return out
	}
	known := func(n string) bool {
		for _, f := range facts {
			if f.knownPaths[n] {
				return true
			}
		}
		return false
	}
	all := map[string]string{}
	for n, paths := range index {
		if !known(n) || len(carries(inState, n)) > 0 {
			continue
		}
		why := "not read"
		if o := carries(outOnly, n); len(o) > 0 {
			why = "output only (" + strings.Join(o, ", ") + ")"
		}
		for _, p := range paths {
			all[p] = why
		}
	}
	out := map[string]string{}
	for p, why := range all {
		if !coveredByAncestor(all, p) {
			out[p] = why
		}
	}
	return out
}

func coveredByAncestor(set map[string]string, p string) bool {
	for i := strings.LastIndex(p, "."); i >= 0; i = strings.LastIndex(p, ".") {
		p = p[:i]
		if _, ok := set[strings.TrimSuffix(p, "[]")]; ok {
			return true
		}
		if _, ok := set[p]; ok {
			return true
		}
	}
	return false
}
