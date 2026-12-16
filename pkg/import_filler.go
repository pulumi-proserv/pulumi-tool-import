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

package pkg

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/pulumi-proserv/pulumi-tool-import/importids/catalog"
	"github.com/pulumi-proserv/pulumi-tool-import/pkg/importid"
	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
)

// ImportEntry represents a single resource in a Pulumi import file.
type ImportEntry struct {
	Type      string `json:"type"`
	Name      string `json:"name"`
	ID        string `json:"id,omitempty"`
	Parent    string `json:"parent,omitempty"`
	Provider  string `json:"provider,omitempty"`
	Component bool   `json:"component,omitempty"`
	Version   string `json:"version,omitempty"`
	// LogicalName is the resource's name in the program, set when Name had to
	// differ from it to stay unique in the file.
	LogicalName string `json:"logicalName,omitempty"`
}

func (e *ImportEntry) logicalName() string {
	if e.LogicalName != "" {
		return e.LogicalName
	}
	return e.Name
}

// ImportFile represents the top-level Pulumi import file structure.
type ImportFile struct {
	NameTable map[string]string `json:"nameTable,omitempty"`
	Resources []ImportEntry     `json:"resources"`
}

// FillResult contains statistics from the fill operation.
type FillResult struct {
	Filled    int
	Skipped   int
	Unmatched int
	// UnmatchedEntries names the entries counted in Unmatched, one line each.
	UnmatchedEntries []string `json:",omitempty"`
	Warnings         []string
	// NonImportable lists resources left out of the import file because their
	// Terraform type declares no importer.
	NonImportable []NonImportableResource
}

// NonImportableResource is a resource that exists in the digest but cannot be
// imported, recorded so it can be written into state directly instead.
type NonImportableResource struct {
	// Type is the Pulumi type token.
	Type string `json:"type"`
	// Name is the resource's name in the Pulumi program.
	Name string `json:"name"`
	// Parent is the import-file parent component name, if any.
	Parent string `json:"parent,omitempty"`
	// TerraformAddress is the resource's address in Terraform state.
	TerraformAddress string `json:"terraformAddress"`
	// ID is the import ID the resource would have used, composed the same way
	// as for an importable resource. It is the provider's own ID format, so it
	// is what a state entry for this resource should carry.
	ID string `json:"id"`
	// Attributes are the Terraform state attributes, carried through for
	// state injection.
	Attributes map[string]interface{} `json:"attributes,omitempty"`
	// RedactedAttributes maps each redacted Terraform attribute path to the
	// Pulumi stack config key holding the real value. Keys are either a bare
	// top-level attribute name ("password") or a rendered nested path
	// ("user[0].password") — exactly the string the tagged placeholder
	// carries, matched by equality and never parsed. The placeholders in
	// Attributes must be resolved from config before the resource is written
	// to state.
	RedactedAttributes   map[string]string      `json:"redactedAttributes,omitempty"`
	PulumiOutputs        map[string]interface{} `json:"pulumiOutputs,omitempty"`
	RawStateDelta        map[string]interface{} `json:"rawStateDelta,omitempty"`
	RawStateDeltaReason  string                 `json:"rawStateDeltaReason,omitempty"`
	InjectionStateReason string                 `json:"injectionStateReason,omitempty"`
	SchemaVersion        int64                  `json:"schemaVersion,omitempty"`
}

// redactedPlaceholder is the value the digest substitutes for attributes
// Terraform marked sensitive; see redactSensitivePaths.
const redactedPlaceholder = "(sensitive)"

// redactedAttributeKeys maps every redacted attribute path — bare top-level
// names and the rendered paths nested tags carry — to the stack config key
// where "digest tf" stored the real value. Returns nil when nothing was
// redacted.
func redactedAttributeKeys(tfAddress string, attrs map[string]interface{}) map[string]string {
	var keys map[string]string
	record := func(path string) {
		if keys == nil {
			keys = map[string]string{}
		}
		keys[path] = flattenAddressPath(tfAddress, path)
	}
	for name, value := range attrs {
		if s, ok := value.(string); ok && s == redactedPlaceholder {
			record(name)
			continue
		}
		collectTaggedPlaceholders(value, record)
	}
	return keys
}

// collectTaggedPlaceholders walks a value and calls record with the path each
// tagged placeholder carries.
func collectTaggedPlaceholders(v interface{}, record func(path string)) {
	switch val := v.(type) {
	case string:
		if path, ok := placeholderPath(val); ok {
			record(path)
		}
	case map[string]interface{}:
		for _, elem := range val {
			collectTaggedPlaceholders(elem, record)
		}
	case []interface{}:
		for _, elem := range val {
			collectTaggedPlaceholders(elem, record)
		}
	}
}

// FillImportFile fills placeholder import IDs from the digest, in place. An
// entry is filled only when resourceMappings (TF address to Pulumi resource)
// names it; see pairMapped. Every other entry keeps its placeholder and is
// listed in the result.
func FillImportFile(digest *ModuleMap, importFile *ImportFile, resourceMappings map[string]string) (*FillResult, error) {
	result := &FillResult{}
	state := &fillState{result: result, dropped: map[*ImportEntry]bool{}}

	targets := importFileTargets(importFile)
	paired, warnings, err := pairMapped(digest, resourceMappings, targets, "import file")
	if err != nil {
		return nil, err
	}
	result.Warnings = warnings

	for i := range importFile.Resources {
		entry := &importFile.Resources[i]
		if entry.Component {
			result.Skipped++
			continue
		}
		if tfRes := paired[entry.Name]; tfRes != nil && entry.ID == "<PLACEHOLDER>" {
			state.assign(entry, tfRes)
		}
	}

	// Drop entries that cannot be imported. Leaving them in would fail the
	// import mid-run; counting them as unmatched would suggest a missing ID.
	if len(state.dropped) > 0 {
		kept := make([]ImportEntry, 0, len(importFile.Resources))
		for i := range importFile.Resources {
			if state.dropped[&importFile.Resources[i]] {
				continue
			}
			kept = append(kept, importFile.Resources[i])
		}
		importFile.Resources = kept
	}

	// Count unmatched: entries still with <PLACEHOLDER> that aren't components.
	paths := map[string]string{}
	for _, t := range targets {
		paths[t.key] = strings.Join(t.path, "/")
	}
	for i := range importFile.Resources {
		entry := &importFile.Resources[i]
		if !entry.Component && entry.ID == "<PLACEHOLDER>" {
			result.Unmatched++
			line := fmt.Sprintf("%s %s", entry.Type, paths[entry.Name])
			if entry.logicalName() != entry.Name {
				line += fmt.Sprintf(" (%q in the import file)", entry.Name)
			}
			result.UnmatchedEntries = append(result.UnmatchedEntries, line)
		}
	}

	return result, nil
}

// importFileTargets lists the import file's resources as mapping targets,
// keyed by entry name, which is unique in the file.
func importFileTargets(importFile *ImportFile) []mappingTarget {
	byName := map[string]*ImportEntry{}
	for i := range importFile.Resources {
		byName[importFile.Resources[i].Name] = &importFile.Resources[i]
	}
	var targets []mappingTarget
	for i := range importFile.Resources {
		entry := &importFile.Resources[i]
		if entry.Component {
			continue
		}
		t := mappingTarget{key: entry.Name, resourceType: entry.Type, path: []string{entry.logicalName()}, alias: entry.Name}
		seen := map[string]bool{}
		for parent := entry.Parent; parent != "" && !seen[parent]; {
			seen[parent] = true
			if p, ok := byName[parent]; ok {
				t.path = append([]string{p.logicalName()}, t.path...)
				parent = p.Parent
				continue
			}
			// The parent is already in the stack: the name table has its URN,
			// but nothing has its own parents.
			name := parent
			if urn := importFile.NameTable[parent]; urn != "" {
				name = urnName(urn)
			}
			t.path = append([]string{name}, t.path...)
			t.partial = true
			break
		}
		targets = append(targets, t)
	}
	return targets
}

// fillState carries the running result across the filler's phases.
type fillState struct {
	result *FillResult
	// dropped holds entries to remove from the import file, keyed by pointer
	// into importFile.Resources.
	dropped map[*ImportEntry]bool
}

// assign gives an import entry the ID of the Terraform resource it matched,
// unless that resource cannot be imported — in which case the entry is dropped
// and recorded for state injection instead.
func (s *fillState) assign(entry *ImportEntry, tfRes *ModuleResource) {
	if tfRes.NonImportable {
		s.result.NonImportable = append(s.result.NonImportable, NonImportableResource{
			Type:                 entry.Type,
			Name:                 entry.logicalName(),
			Parent:               entry.Parent,
			TerraformAddress:     tfRes.TerraformAddress,
			ID:                   tfRes.ImportID,
			Attributes:           tfRes.Attributes,
			RedactedAttributes:   redactedAttributeKeys(tfRes.TerraformAddress, tfRes.Attributes),
			PulumiOutputs:        tfRes.PulumiOutputs,
			RawStateDelta:        tfRes.RawStateDelta,
			RawStateDeltaReason:  tfRes.RawStateDeltaReason,
			InjectionStateReason: tfRes.InjectionStateReason,
			SchemaVersion:        tfRes.SchemaVersion,
		})
		s.dropped[entry] = true
		return
	}
	entry.ID = tfRes.ImportID
	s.result.Filled++
}

// collectAllResources walks the nested module map and indexes all managed resources by TF address.
func collectAllResources(modules map[string]*ModuleMapEntry, out map[string]*ModuleResource) {
	for _, entry := range modules {
		for i := range entry.Resources {
			r := &entry.Resources[i]
			if r.Mode == "managed" {
				out[r.TerraformAddress] = r
			}
		}
		if entry.Modules != nil {
			collectAllResources(entry.Modules, out)
		}
	}
}

// sharedStateIDOfType returns the one resource among those sharing a state ID
// whose translated Pulumi type is pulumiType, or nil if none or several are.
func sharedStateIDOfType(shared []*ModuleResource, pulumiType string) *ModuleResource {
	var match *ModuleResource
	for _, r := range shared {
		if leafType(extractTypeFromURN(r.TranslatedURN)) != pulumiType {
			continue
		}
		if match != nil {
			return nil
		}
		match = r
	}
	return match
}

// leafType drops a URN type's parent qualification ("Comp$aws:x:Y" -> "aws:x:Y").
func leafType(urnType string) string {
	if i := strings.LastIndex(urnType, "$"); i >= 0 {
		return urnType[i+1:]
	}
	return urnType
}

// extractTypeFromURN extracts the Pulumi type token from a URN string.
// URN format: urn:pulumi:stack::project::type::name
// If the string is not a valid URN (e.g., a raw TF address fallback), it returns "".
func extractTypeFromURN(urn string) string {
	if !strings.HasPrefix(urn, "urn:pulumi:") {
		return ""
	}
	// Split on "::" — parts: [urn:pulumi:stack, project, type, name]
	parts := strings.SplitN(urn, "::", 4)
	if len(parts) < 4 {
		return ""
	}
	return parts[2]
}

// TranslateResult is what composing import IDs from the formats table did.
type TranslateResult struct {
	Translated int
	// Unverified counts populated IDs not successfully checked by a catalog
	// template or composer. A matched state ID alone is not proof of importability.
	Unverified int
	Notes      []string
	// Unsupported has one line per entry whose provider does not compose
	// import IDs from Terraform state; those IDs are left as they are.
	Unsupported []string `json:",omitempty"`
}

// TranslateImportIDs selects catalogs from destination pins and reports unresolved IDs.
func TranslateImportIDs(importFile *ImportFile, digest *ModuleMap) int {
	result := TranslateImportIDsForProviders(importFile, digest, nil)
	for _, note := range result.Notes {
		fmt.Fprintln(os.Stderr, note)
	}
	return result.Translated
}

// TranslateImportIDsForProviders prefers each import entry's explicit version;
// otherwise it uses the digest's resolved Pulumi AWS pin. Missing/unsupported
// pins produce a diagnostic and leave IDs untouched, without cross-major fallback.
func TranslateImportIDsForProviders(importFile *ImportFile, digest *ModuleMap, override *importid.Formats) TranslateResult {
	return translateImportIDsWithRegistry(importFile, digest, newRegistry(bridgedOptions{importIDOverride: override}))
}

// TranslateImportIDsWith rewrites each import-file entry's ID for Terraform
// types whose import ID is not their state ID. Template entries expand over
// the digest resource's attributes; manual entries use the selected catalog's
// composer, or leave the ID alone with a note quoting the
// documented form. Types absent from the table keep the state ID.
func TranslateImportIDsWith(importFile *ImportFile, digest *ModuleMap, c *catalog.Catalog) TranslateResult {
	return translateImportIDsWithRegistry(importFile, digest, newRegistry(bridgedOptions{fixedCatalog: c}))
}

func translateImportIDsWithRegistry(importFile *ImportFile, digest *ModuleMap, reg *providers.Registry) TranslateResult {
	ctx := context.Background()
	// A state ID that belongs to more than one managed resource cannot pick
	// out the attributes to compose from: the import entry names the ID and
	// nothing else. Whichever resource happened to be indexed last would
	// otherwise compose a confident, unverifiable import ID, so record the
	// collisions and leave those entries alone.
	// The entry's Pulumi type still separates resources of different types
	// (an azurerm subnet and its NSG association share the subnet's ID).
	tfByID := map[string]*ModuleResource{}
	ambiguous := map[string][]*ModuleResource{}
	index := func(r *ModuleResource) {
		if r.Mode != "managed" || r.ImportID == "" {
			return
		}
		if prev, seen := tfByID[r.ImportID]; seen {
			if len(ambiguous[r.ImportID]) == 0 {
				ambiguous[r.ImportID] = []*ModuleResource{prev}
			}
			ambiguous[r.ImportID] = append(ambiguous[r.ImportID], r)
			return
		}
		tfByID[r.ImportID] = r
	}
	for i := range digest.RootResources {
		index(&digest.RootResources[i])
	}
	var indexModules func(map[string]*ModuleMapEntry)
	indexModules = func(modules map[string]*ModuleMapEntry) {
		for _, entry := range modules {
			for i := range entry.Resources {
				index(&entry.Resources[i])
			}
			indexModules(entry.Modules)
		}
	}
	indexModules(digest.Modules)

	var res TranslateResult
	noted := map[string]bool{}
	note := func(message string) {
		if message != "" && !noted[message] {
			res.Notes = append(res.Notes, message)
			noted[message] = true
		}
	}
	// One provider per (package, version), as the catalog cache did; an Open
	// error is remembered so it is reported, not retried, per entry.
	type openKey struct{ pkg, version string }
	type opened struct {
		resolver providers.ImportIDResolver
		err      error
	}
	openedProviders := map[openKey]opened{}
	label := func(entry *ImportEntry) string {
		if l, ok := reg.Lookup(entry.Type).(interface{ Label() string }); ok {
			return l.Label()
		}
		return reg.Lookup(entry.Type).Package()
	}
	openImportIDResolver := func(entry *ImportEntry) (providers.ImportIDResolver, error) {
		strategy := reg.Lookup(entry.Type)
		key := openKey{strategy.Package(), entry.Version}
		if o, ok := openedProviders[key]; ok {
			return o.resolver, o.err
		}
		var o opened
		provider, err := strategy.Open(ctx, providers.OpenRequest{Version: entry.Version, Providers: digest.Providers})
		if err != nil {
			o.err = err
		} else {
			o.resolver = provider.ImportIDs()
			if w, ok := provider.(interface{ OpenWarning() string }); ok {
				note(w.OpenWarning())
			}
		}
		openedProviders[key] = o
		return o.resolver, o.err
	}
	for i := range importFile.Resources {
		entry := &importFile.Resources[i]
		if entry.Component || entry.ID == "" || entry.ID == "<PLACEHOLDER>" {
			continue
		}
		res.Unverified++
		if s := reg.Lookup(entry.Type); !providers.Accepts(s, providers.SourceTF) {
			res.Unsupported = append(res.Unsupported, fmt.Sprintf(
				"%s %s: %s import IDs are not composed %s; the ID is left as is",
				entry.Type, entry.Name, s.Package(), providers.DescribeSource(providers.SourceTF)))
			continue
		}
		resolver, err := openImportIDResolver(entry)
		if err != nil {
			note(label(entry) + " import IDs not composed: " + err.Error())
			continue
		}
		if resolver == nil {
			continue
		}
		tf := tfByID[entry.ID]
		if shared := ambiguous[entry.ID]; len(shared) > 0 {
			tf = sharedStateIDOfType(shared, entry.Type)
			if tf == nil {
				if !noted[entry.ID] {
					noted[entry.ID] = true
					addrs := make([]string, 0, len(shared))
					for _, r := range shared {
						addrs = append(addrs, r.TerraformAddress)
					}
					sort.Strings(addrs)
					res.Notes = append(res.Notes, fmt.Sprintf("%s: share state ID %q; import ID left unresolved — set it by hand",
						strings.Join(addrs, ", "), entry.ID))
				}
				continue
			}
		}
		if tf == nil {
			continue
		}
		composed, ok, err := resolver.ImportID(ctx, providers.Match{Name: entry.Name, Type: entry.Type, Source: TFSource{Resource: tf}})
		if err != nil {
			res.Notes = append(res.Notes, importIDNote(err))
			continue
		}
		if !ok {
			continue
		}
		newID := composed.ID

		if newID != "" {
			res.Unverified--
		}
		if newID != "" && newID != entry.ID {
			entry.ID = newID
			res.Translated++
		}
	}
	return res
}
