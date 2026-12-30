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

package pkg

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/azurenative"
	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
)

// The import-file source: a Pulumi import file (from "pulumi preview
// --import-file") plus the preview JSON of the same program. Each entry is
// matched to its preview step by type and name, and carries the program's
// checked inputs, which native providers compose import IDs from.

// ProgramInputsByURN returns each step's checked program inputs
// (newState.inputs), keyed by URN.
func (d *PreviewDigest) ProgramInputsByURN() map[string]map[string]interface{} {
	out := map[string]map[string]interface{}{}
	if d == nil {
		return out
	}
	for _, step := range d.Steps {
		urn := step.URN
		if urn == "" {
			urn, _ = step.NewState["urn"].(string)
		}
		inputs, ok := step.NewState["inputs"].(map[string]interface{})
		if urn == "" || !ok {
			continue
		}
		out[urn] = inputs
	}
	return out
}

// ProgramMatches pairs each import-file entry with the preview step of
// the same type and name, and links parents. Entries whose (type, name) is
// shared by more than one preview step get no inputs, with a note.
func ProgramMatches(importFile *ImportFile, preview *PreviewDigest) ([]*providers.Match, []string) {
	type key struct{ typ, name string }
	steps := map[key][]PreviewStep{}
	if preview != nil {
		for _, s := range preview.Steps {
			urn := s.URN
			if urn == "" {
				urn, _ = s.NewState["urn"].(string)
			}
			if urn == "" {
				continue
			}
			s.URN = urn
			typ := urnResourceType(urn)
			steps[key{typ, urnName(urn)}] = append(steps[key{typ, urnName(urn)}], s)
		}
	}

	var notes []string
	matches := make([]*providers.Match, len(importFile.Resources))
	byName := map[string]*providers.Match{}
	byURN := map[string]*providers.Match{}
	deps := map[*providers.Match]map[string]interface{}{}
	for i := range importFile.Resources {
		e := &importFile.Resources[i]
		m := &providers.Match{Type: e.Type, Name: e.Name}
		src := providers.ProgramSource{ID: placeholderFree(e.ID)}
		switch found := steps[key{e.Type, e.Name}]; len(found) {
		case 0:
		case 1:
			m.URN = found[0].URN
			src.Inputs, _ = found[0].NewState["inputs"].(map[string]interface{})
			byURN[m.URN] = m
			if d, ok := found[0].NewState["propertyDependencies"].(map[string]interface{}); ok {
				deps[m] = d
			}
		default:
			notes = append(notes, fmt.Sprintf("%s %s: %d preview steps share this type and name; program inputs not used",
				e.Type, e.Name, len(found)))
		}
		m.Source = src
		matches[i] = m
		byName[e.Name] = m
	}
	for i := range importFile.Resources {
		e := &importFile.Resources[i]
		if e.Parent == "" {
			continue
		}
		parent := byName[e.Parent]
		if parent == nil {
			if urn := importFile.NameTable[e.Parent]; urn != "" {
				parent = &providers.Match{URN: urn, Type: urnResourceType(urn), Name: urnName(urn)}
			}
		}
		matches[i].Parent = parent
	}
	for m, d := range deps {
		src := m.Source.(providers.ProgramSource)
		for input, urns := range d {
			list, _ := urns.([]interface{})
			for _, u := range list {
				if dep := byURN[fmt.Sprint(u)]; dep != nil && dep != m {
					if src.InputDeps == nil {
						src.InputDeps = map[string][]*providers.Match{}
					}
					src.InputDeps[input] = append(src.InputDeps[input], dep)
				}
			}
		}
		m.Source = src
	}
	return matches, notes
}

// urnResourceType is the URN's own type, without its parents' types.
func urnResourceType(urn string) string {
	t := extractTypeFromURN(urn)
	if i := strings.LastIndex(t, "$"); i >= 0 {
		return t[i+1:]
	}
	return t
}

func placeholderFree(id string) string {
	if id == "<PLACEHOLDER>" {
		return ""
	}
	return id
}

// ProgramResolveResult reports ResolveProgramIDs.
type ProgramResolveResult struct {
	Filled, AlreadySet, Unresolved int
	Notes                          []string
	// Unsupported has one line per entry whose provider cannot compose its
	// import ID from an import file.
	Unsupported []string
}

// ResolveProgramIDs fills missing import IDs through each entry's
// provider strategy. Parents are resolved before their children so a child
// can compose its ID from its ARM ancestor's. defaultVersions supplies a
// provider version by package for entries without one.
func ResolveProgramIDs(importFile *ImportFile, preview *PreviewDigest, reg *providers.Registry,
	defaultVersions map[string]string,
) ProgramResolveResult {
	ctx := context.Background()
	matches, notes := ProgramMatches(importFile, preview)
	res := ProgramResolveResult{Notes: notes}
	noted := map[string]bool{}
	note := func(s string) {
		if s != "" && !noted[s] {
			noted[s] = true
			res.Notes = append(res.Notes, s)
		}
	}

	type openKey struct{ pkg, version string }
	type opened struct {
		p   providers.Provider
		err error
	}
	cache := map[openKey]opened{}
	open := func(e *ImportEntry) (providers.Provider, error) {
		s := reg.Lookup(e.Type)
		version := e.Version
		if version == "" {
			version = defaultVersions[providers.PackageOf(e.Type)]
		}
		k := openKey{s.Package(), version}
		if o, ok := cache[k]; ok {
			return o.p, o.err
		}
		p, err := s.Open(ctx, providers.OpenRequest{Version: version, Providers: defaultVersions})
		if err == nil {
			if w, ok := p.(interface{ OpenWarning() string }); ok {
				note(w.OpenWarning())
			}
		}
		cache[k] = opened{p, err}
		return p, err
	}

	index := map[*providers.Match]int{}
	for i, m := range matches {
		index[m] = i
	}
	done := map[int]bool{}
	var resolve func(i int)
	resolve = func(i int) {
		if done[i] {
			return
		}
		done[i] = true
		m := matches[i]
		if j, ok := index[m.Parent]; ok {
			resolve(j)
		}
		if src, ok := m.Source.(providers.ProgramSource); ok {
			for _, ds := range src.InputDeps {
				for _, d := range ds {
					if j, ok := index[d]; ok {
						resolve(j)
					}
				}
			}
		}
		e := &importFile.Resources[i]
		if e.Component || strings.HasPrefix(e.Type, "pulumi:providers:") {
			// Components and providers are created from the file, not read.
			return
		}
		if placeholderFree(e.ID) != "" {
			res.AlreadySet++
			return
		}
		if s := reg.Lookup(e.Type); !providers.Accepts(s, providers.SourceProgram) {
			res.Unresolved++
			res.Unsupported = append(res.Unsupported, fmt.Sprintf(
				"%s %s: %s import IDs not supported %s; supply them in the import file",
				e.Type, e.Name, providers.PackageOf(e.Type), providers.DescribeSource(providers.SourceProgram)))
			return
		}
		p, err := open(e)
		if err != nil {
			res.Unresolved++
			note(fmt.Sprintf("%s: %v", providers.PackageOf(e.Type), err))
			return
		}
		resolver := p.ImportIDs()
		if resolver == nil {
			res.Unresolved++
			res.Unsupported = append(res.Unsupported, fmt.Sprintf("%s %s: %s import IDs not supported; supply them in the import file",
				e.Type, e.Name, providers.PackageOf(e.Type)))
			return
		}
		id, ok, err := resolver.ImportID(ctx, *m)
		if err != nil {
			res.Unresolved++
			note(importIDNote(err))
			return
		}
		if !ok {
			res.Unresolved++
			note(fmt.Sprintf("%s %s: no import ID rule", e.Type, e.Name))
			return
		}
		note(id.Warning)
		e.ID = id.ID
		src, _ := m.Source.(providers.ProgramSource)
		src.ID = id.ID
		m.Source = src
		res.Filled++
	}
	for i := range matches {
		resolve(i)
	}
	return res
}

// NewProgramRegistry is the shared registry with the given azure-native
// strategy, for the import-file source.
func NewProgramRegistry(an *azurenative.Strategy) *providers.Registry {
	return newRegistry(bridgedOptions{azureNative: an})
}

// NewProgramPatchRegistry is the import-file registry for patch-state:
// azure-native as in NewProgramRegistry, and bridged packages patched
// from the given field data, with the program's inputs as the values of
// fields Read never returns.
func NewProgramPatchRegistry(an *azurenative.Strategy, fields *FieldsFile) *providers.Registry {
	return newPatchRegistryWith(bridgedOptions{azureNative: an,
		patch: newBridgedPatchOptions(fields, nil, "", ArchiveOptions{}, nil)})
}

// NewAzureNativeStrategy builds the azure-native strategy with the default
// metadata loader and the compiled-in field data, spec classes and azurerm
// data. fieldsPath, when set, loads write-test field data in place of the
// compiled-in data.
func NewAzureNativeStrategy(fieldsPath, subscriptionID string) (*azurenative.Strategy, error) {
	s := &azurenative.Strategy{Loader: azurenative.NewLoader(), SubscriptionID: subscriptionID,
		Fields: azurenative.BuiltinFieldData(), Spec: azurenative.BuiltinSpecFields(),
		Azurerm: azurenative.BuiltinAzurermFields()}
	if fieldsPath != "" {
		f, err := azurenative.LoadFieldData(fieldsPath)
		if err != nil {
			return nil, err
		}
		s.Fields = f
	}
	return s, nil
}

// ResolveProgramImportIDs fills the import IDs the program's inputs
// determine: pulumi-azure ARM IDs from the built-in templates, and
// azure-native IDs from the provider's ARM path templates. Other packages
// are reported as unsupported.
func ResolveProgramImportIDs(importFile *ImportFile, preview *PreviewDigest, an *azurenative.Strategy,
	subscription, azureNativeVersion string,
) ProgramResolveResult {
	reg := newRegistry(bridgedOptions{azureNative: an,
		armIDs: &azureARMIDResolver{ids: BuiltinAzureARMIDs(), subscription: subscription}})
	return ResolveProgramIDs(importFile, preview, reg, map[string]string{azurenative.Package: azureNativeVersion})
}

// ResolveProgramIDsAzureNative fills azure-native import IDs.
func ResolveProgramIDsAzureNative(importFile *ImportFile, preview *PreviewDigest, s *azurenative.Strategy,
	version string,
) ProgramResolveResult {
	return ResolveProgramIDs(importFile, preview, NewProgramRegistry(s),
		map[string]string{azurenative.Package: version})
}

// PatchStateFromPreview runs patch-state for resources imported from an
// import file: each custom resource is compared with the program's checked
// inputs from preview through its provider strategy. Component and provider
// resources, which import records without inputs, get the program's inputs
// they lack.
func PatchStateFromPreview(stateData []byte, preview *PreviewDigest, reg *providers.Registry,
) ([]byte, *PatchStateResult, error) {
	var state map[string]interface{}
	dec := json.NewDecoder(strings.NewReader(string(stateData)))
	dec.UseNumber()
	if err := dec.Decode(&state); err != nil {
		return nil, nil, fmt.Errorf("parsing state: %w", err)
	}
	deployment, ok := state["deployment"].(map[string]interface{})
	if !ok {
		return nil, nil, fmt.Errorf("state missing deployment")
	}
	resourcesRaw, ok := deployment["resources"].([]interface{})
	if !ok {
		return nil, nil, fmt.Errorf("state missing resources")
	}

	program := preview.ProgramInputsByURN()
	ids := map[string]string{}
	for _, raw := range resourcesRaw {
		if r, ok := raw.(map[string]interface{}); ok {
			urn, _ := r["urn"].(string)
			ids[urn], _ = r["id"].(string)
		}
	}
	matchSource := func(urn, _, _ string) providers.SourceRecord {
		return providers.ProgramSource{ID: ids[urn], Inputs: program[urn]}
	}
	result := &PatchStateResult{}
	// Providers first: the patch engine reads each resource's provider
	// version from its provider's inputs.
	fillUnrecordedInputs(resourcesRaw, program, result, true)
	opts := patchEngineOptions{report: true, sourceKind: providers.SourceProgram, program: func(urn string) map[string]interface{} {
		if p, ok := program[urn]; ok {
			return p
		}
		return nil
	}}
	if err := patchResourcesWith(context.Background(), resourcesRaw, reg, matchSource, opts, result); err != nil {
		return nil, nil, err
	}
	fillUnrecordedInputs(resourcesRaw, program, result, false)

	out, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return nil, nil, fmt.Errorf("marshaling patched state: %w", err)
	}
	return out, result, nil
}

// fillUnrecordedInputs adds the program's inputs that a component or
// provider resource's state lacks. Import records both without inputs, so
// preview shows every argument as an addition; there is no cloud value to
// compare. A component's recorded input that differs from the program is
// replaced, since a component's inputs come only from the program; a
// provider's recorded inputs are kept. A value the preview redacted or did
// not know yet is never written: it would be saved as if it were real. One
// already recorded, by an earlier version of this tool, is removed.
// wantProviders selects provider resources rather than components.
func fillUnrecordedInputs(resourcesRaw []interface{}, program map[string]map[string]interface{},
	result *PatchStateResult, wantProviders bool,
) {
	for _, raw := range resourcesRaw {
		r, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		custom, _ := r["custom"].(bool)
		typ, _ := r["type"].(string)
		urn, _ := r["urn"].(string)
		provider := strings.HasPrefix(typ, "pulumi:providers:")
		if provider != wantProviders || (custom && !provider) || typ == "pulumi:pulumi:Stack" || program[urn] == nil {
			continue
		}
		inputs, _ := r["inputs"].(map[string]interface{})
		if inputs == nil {
			inputs = map[string]interface{}{}
		}
		var added, dropped []providers.FieldChange
		var notes []string
		createFirstNoted := false
		for _, k := range sortedMapKeys(inputs) {
			if kind := placeholderKind(inputs[k]); kind != "" {
				dropped = append(dropped, providers.FieldChange{Path: k, Value: inputs[k],
					Reason: "saved-placeholder", Evidence: kind})
				delete(inputs, k)
			}
		}
		for _, k := range sortedMapKeys(program[urn]) {
			want := program[urn][k]
			old, has := inputs[k]
			if has && (provider || reflect.DeepEqual(old, want)) {
				continue
			}
			if kind := placeholderKind(want); kind != "" {
				outcome := "left unset"
				if has {
					outcome = "keeps its recorded value"
				}
				notes = append(notes, fmt.Sprintf("%s %s: the program's value is %s in the preview", k, outcome, kind))
				if provider && !has && !createFirstNoted {
					notes = append(notes, providerCreateFirstNote(urn))
					createFirstNoted = true
				}
				continue
			}
			inputs[k] = want
			reason := "component-input"
			if provider {
				reason = "provider-input"
			} else if has {
				reason = "component-input-changed"
			}
			added = append(added, providers.FieldChange{Path: k, Value: want,
				Reason: reason, Evidence: "program"})
		}
		if len(added) == 0 && len(dropped) == 0 && len(notes) == 0 {
			continue
		}
		r["inputs"] = inputs
		if len(added) > 0 || len(dropped) > 0 {
			result.Patched++
		}
		result.Resources = append(result.Resources, ResourceCorrections{URN: urn, Type: typ,
			Adds: added, Drops: dropped, Notes: notes})
	}
}

// providerCreateFirstNote explains a provider input that can't be filled.
// pulumi import creates a provider that isn't in state yet from the import
// file, without the program's settings. Created first by the program, it
// records them all, secrets included, and needs no patch.
func providerCreateFirstNote(urn string) string {
	return fmt.Sprintf("the provider was probably created by pulumi import; create providers first with "+
		"pulumi up --target '%s', then import", urn)
}

// placeholderKind reports whether v holds, at any depth, a value the preview
// redacted ("secret") or did not know yet ("unknown"); "" when it holds neither.
func placeholderKind(v interface{}) string {
	switch val := v.(type) {
	case string:
		if val == secretPlaceholder || isRedactedPlaceholder(val) {
			return "secret"
		}
		if val == unknownPlaceholder {
			return "unknown"
		}
	case map[string]interface{}:
		for _, e := range val {
			if k := placeholderKind(e); k != "" {
				return k
			}
		}
	case []interface{}:
		for _, e := range val {
			if k := placeholderKind(e); k != "" {
				return k
			}
		}
	}
	return ""
}

func sortedMapKeys(m map[string]interface{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
