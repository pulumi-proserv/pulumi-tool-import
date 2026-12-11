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
	"github.com/pulumi-proserv/pulumi-tool-import/internal/tfaddr"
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
	Warnings  []string
	// NonImportable lists resources left out of the import file because their
	// Terraform type declares no importer.
	NonImportable []NonImportableResource
}

// NonImportableResource is a resource that exists in the digest but cannot be
// imported, recorded so it can be written into state directly instead.
type NonImportableResource struct {
	// Type is the Pulumi type token.
	Type string `json:"type"`
	// Name is the Pulumi resource name from the import file.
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

// FillImportFile matches TF resources from a digest to Pulumi import file entries
// and fills in placeholder import IDs. It modifies importFile in place.
//
// moduleMappings maps TF module paths to Pulumi component names (e.g., "module.core_rds" → "core_rds").
// resourceMappings maps TF resource addresses to Pulumi resource names (e.g., "aws_s3_bucket.my_bucket" → "my_bucket").
func FillImportFile(digest *ModuleMap, importFile *ImportFile, moduleMappings, resourceMappings map[string]string) *FillResult {
	result := &FillResult{}
	state := &fillState{result: result, dropped: map[*ImportEntry]bool{}}

	// Build a lookup of all TF resources by address for resource-level mappings.
	tfByAddress := map[string]*ModuleResource{}
	for i := range digest.RootResources {
		r := &digest.RootResources[i]
		if r.Mode == "managed" {
			tfByAddress[r.TerraformAddress] = r
		}
	}
	collectAllResources(digest.Modules, tfByAddress)

	// Build a lookup of import entries by name for resource-level mappings.
	importByName := map[string]*ImportEntry{}
	for i := range importFile.Resources {
		entry := &importFile.Resources[i]
		if !entry.Component {
			importByName[entry.Name] = entry
		}
	}

	// Phase 1: Apply resource-level mappings (direct TF address → Pulumi name).
	for tfAddr, pulumiName := range resourceMappings {
		tfRes, tfOk := tfByAddress[tfAddr]
		entry, importOk := importByName[pulumiName]
		if !tfOk {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("TF resource %q from resource mapping not found in digest", tfAddr))
			continue
		}
		if !importOk {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("Pulumi resource %q from resource mapping not found in import file", pulumiName))
			continue
		}
		if entry.ID != "<PLACEHOLDER>" {
			continue // already filled
		}
		if tfType := leafType(extractTypeFromURN(tfRes.TranslatedURN)); tfType != "" && tfType != entry.Type {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("resource mapping pairs %q (%s) with %q of type %s", tfAddr, tfType, pulumiName, entry.Type))
		}
		state.assign(entry, tfRes)
	}

	// Phase 2: Group remaining import entries by parent for module-level matching.
	byParent := map[string][]*ImportEntry{} // parentName -> children
	var orphans []*ImportEntry              // entries with no parent
	componentNames := map[string]bool{}     // track component entries

	for i := range importFile.Resources {
		entry := &importFile.Resources[i]
		if entry.Component {
			componentNames[entry.Name] = true
			result.Skipped++
			continue
		}
		if entry.ID != "<PLACEHOLDER>" {
			continue // already filled by resource mapping
		}
		if state.dropped[entry] {
			continue // already handled as non-importable by resource mapping
		}
		if entry.Parent != "" {
			byParent[entry.Parent] = append(byParent[entry.Parent], entry)
		} else {
			orphans = append(orphans, entry)
		}
	}

	// Group TF resources by module path from digest.
	tfByModule := map[string][]ModuleResource{}
	collectModuleResources(digest.Modules, tfByModule)

	// Match components to modules using module mappings.
	for tfModulePath, componentName := range moduleMappings {
		tfResources, tfOk := tfByModule[tfModulePath]
		importEntries, importOk := byParent[componentName]

		if !tfOk {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("TF module %q from mapping not found in digest", tfModulePath))
			continue
		}
		if !importOk {
			// All children may have been filled by resource mappings in Phase 1,
			// or the component has no unfilled children. Only warn if the component
			// name doesn't appear anywhere in the import file.
			if !componentNames[componentName] {
				result.Warnings = append(result.Warnings,
					fmt.Sprintf("component %q from mapping not found in import file", componentName))
			}
			continue
		}

		warnings := matchChildren(tfResources, importEntries, state)
		result.Warnings = append(result.Warnings, warnings...)

		// Remove matched parent from byParent so it's not double-counted as unmatched.
		delete(byParent, componentName)
	}

	// Handle root resources: match orphaned import entries against digest rootResources.
	if len(orphans) > 0 && len(digest.RootResources) > 0 {
		warnings := matchChildren(digest.RootResources, orphans, state)
		result.Warnings = append(result.Warnings, warnings...)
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
	for i := range importFile.Resources {
		entry := &importFile.Resources[i]
		if !entry.Component && entry.ID == "<PLACEHOLDER>" {
			result.Unmatched++
		}
	}

	return result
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
	if s.dropped[entry] {
		// Already dropped as non-importable. A dropped entry keeps its
		// <PLACEHOLDER> ID, so the "already filled" guards elsewhere do not
		// catch it; without this, a second mapping onto the same Pulumi name
		// would refill the entry and count it as filled while it stays
		// scheduled for removal — silently turning an importable resource
		// into a create. First mapping wins, as it does for filled entries.
		return
	}
	if tfRes.NonImportable {
		s.result.NonImportable = append(s.result.NonImportable, NonImportableResource{
			Type:                 entry.Type,
			Name:                 entry.Name,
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

// collectModuleResources walks the nested module map and flattens resources by their TF path.
func collectModuleResources(modules map[string]*ModuleMapEntry, out map[string][]ModuleResource) {
	for _, entry := range modules {
		// Only include managed resources (skip data sources).
		var managed []ModuleResource
		for _, r := range entry.Resources {
			if r.Mode == "managed" {
				managed = append(managed, r)
			}
		}
		if len(managed) > 0 {
			out[entry.TerraformPath] = managed
		}
		if entry.Modules != nil {
			collectModuleResources(entry.Modules, out)
		}
	}
}

// matchChildren matches TF resources to import entries within a single group
// by type + resource name. The import entry name follows the convention
// "${componentName}-${tfResourceName}" (set by the component skill), so we
// extract the suffix after the parent prefix and match it against the TF
// resource name (last segment of the terraform address).
//
// Falls back to type-only matching when there's exactly one unused candidate
// of a given type (for components that predate the naming convention),
// warning when more than one candidate makes the guess ambiguous.
//
// The guess is deliberate: a wrong import ID fails loudly at "pulumi import"
// rather than corrupting state — the same stance as BuildDigestNameMap
// (pkg/state_patcher.go), whose doc covers the asymmetry with injection and
// the divergences between the two matchers (#37 tracks consolidating them).
func matchChildren(tfResources []ModuleResource, importEntries []*ImportEntry, state *fillState) (warnings []string) {
	// Index TF resources by type::name key for exact matching.
	type typeNameKey struct{ pulumiType, tfName string }
	byTypeName := map[typeNameKey]*ModuleResource{}
	// Also index by type only for fallback.
	byType := map[string][]ModuleResource{}

	for i := range tfResources {
		r := &tfResources[i]
		pulumiType := extractTypeFromURN(r.TranslatedURN)
		if pulumiType == "" {
			continue
		}
		tfName := extractResourceName(r.TerraformAddress)
		byTypeName[typeNameKey{pulumiType, tfName}] = r
		byType[pulumiType] = append(byType[pulumiType], *r)
	}

	used := map[string]bool{}
	for _, entry := range importEntries {
		if entry.ID != "<PLACEHOLDER>" {
			continue
		}

		// Extract the suffix from the import entry name.
		suffix := extractImportSuffix(entry.Name, entry.Parent)

		// Try exact match by type + name first.
		if suffix != "" {
			key := typeNameKey{entry.Type, suffix}
			if r, ok := byTypeName[key]; ok && !used[r.TerraformAddress] {
				state.assign(entry, r)
				used[r.TerraformAddress] = true
				continue
			}
		}

		// Fallback: if exactly one unused candidate of this type, use it.
		candidates := unusedOfType(byType, entry.Type, used)
		if len(candidates) == 1 {
			state.assign(entry, &candidates[0])
			used[candidates[0].TerraformAddress] = true
		} else if len(candidates) > 1 {
			warnings = append(warnings,
				fmt.Sprintf("no name match and %d type candidates for %s %q (suffix %q)",
					len(candidates), entry.Type, entry.Name, suffix))
		}
	}
	return warnings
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

// unusedOfType returns TF resources of the given Pulumi type that haven't been used yet.
func unusedOfType(byType map[string][]ModuleResource, pulumiType string, used map[string]bool) []ModuleResource {
	var result []ModuleResource
	for _, r := range byType[pulumiType] {
		if !used[r.TerraformAddress] {
			result = append(result, r)
		}
	}
	return result
}

// extractResourceName extracts the TF resource name from a terraform address.
// "module.vpc.aws_vpc.main" → "main"
// "module.vpc.aws_subnet.public[0]" → "public[0]"
// "aws_s3_bucket.my_bucket" → "my_bucket"
func extractResourceName(address string) string {
	instance, err := tfaddr.ParseResource(address)
	if err != nil {
		return ""
	}
	return tfaddr.Name(instance.Resource.Resource.Name, instance.Resource.Key)
}

// extractImportSuffix extracts the resource name suffix from a Pulumi import
// entry name by stripping the parent component name prefix.
// ("core_rds-aurora_cluster", "core_rds") → "aurora_cluster"
// ("my-bucket", "") → "my-bucket"
func extractImportSuffix(name, parent string) string {
	if parent == "" {
		return name
	}
	prefix := parent + "-"
	if strings.HasPrefix(name, prefix) {
		return name[len(prefix):]
	}
	return name
}

// normalizeInstanceKey converts TF instance key notation to the format used in
// Pulumi resource names (underscores instead of brackets).
// "public[0]" → "public_0"
// `params["my_key"]` → "params_my_key"
// "main" → "main" (no key)
func normalizeInstanceKey(s string) string {
	instance, err := tfaddr.ParseName(s)
	if err != nil || instance.Key == nil {
		return s
	}
	return instance.Resource.Name + "_" + tfaddr.KeyValue(instance.Key)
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
