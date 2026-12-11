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
	"strings"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
)

// patchResources runs each custom resource's provider strategy and folds the
// results into result. matchSource returns the source's record for a state
// resource, or nil when the source has none.
func patchResources(ctx context.Context, resourcesRaw []interface{}, reg *providers.Registry, sourceKind string,
	matchSource func(urn, name, resType string) providers.SourceRecord, result *PatchStateResult,
) error {
	return patchResourcesWith(ctx, resourcesRaw, reg, matchSource, patchEngineOptions{sourceKind: sourceKind}, result)
}

// patchEngineOptions are the engine's optional inputs.
type patchEngineOptions struct {
	// sourceKind is the source's providers.Source* kind. A strategy that
	// does not accept it is not opened, and the resource is reported.
	sourceKind string
	// program returns the program's checked inputs for a URN, or nil.
	program func(urn string) map[string]interface{}
	// report records each resource's corrections in result.Resources.
	report bool
}

// ResourceCorrections is one resource's entry in the patch-state report.
type ResourceCorrections struct {
	URN         string
	Type        string
	Adds        []providers.FieldChange `json:",omitempty"`
	Drops       []providers.FieldChange `json:",omitempty"`
	Differences []providers.Difference  `json:",omitempty"`
	Notes       []string                `json:",omitempty"`
}

func patchResourcesWith(ctx context.Context, resourcesRaw []interface{}, reg *providers.Registry,
	matchSource func(urn, name, resType string) providers.SourceRecord, opts patchEngineOptions,
	result *PatchStateResult,
) error {
	providerVersions := buildProviderVersions(resourcesRaw)
	for i, raw := range resourcesRaw {
		rMap, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		custom, _ := rMap["custom"].(bool)
		if !custom {
			continue
		}
		urn, _ := rMap["urn"].(string)
		resType, _ := rMap["type"].(string)
		providerRef, _ := rMap["provider"].(string)
		name := urnName(urn)

		strategy := reg.Lookup(resType)
		if !providers.Accepts(strategy, opts.sourceKind) {
			result.NoFields++
			reportUnsupported(result, urn, resType, providers.DescribeSource(opts.sourceKind))
			continue
		}
		provider, err := strategy.Open(ctx, providers.OpenRequest{
			Version: providerVersions[providerURN(providerRef)],
		})
		if err != nil {
			return err
		}
		patcher := provider.Patcher()
		if patcher == nil {
			result.NoFields++
			reportUnsupported(result, urn, resType, "")
			continue
		}

		source := matchSource(urn, name, resType)
		inputsRaw, _ := rMap["inputs"].(map[string]interface{})
		outputsRaw, _ := rMap["outputs"].(map[string]interface{})
		var program map[string]interface{}
		if opts.program != nil {
			program = opts.program(urn)
		}
		c, err := patcher.Compare(ctx, providers.CompareRequest{
			Match:   providers.Match{URN: urn, Name: name, Type: resType, Source: source, ProviderRef: providerRef},
			Inputs:  inputsRaw,
			Outputs: outputsRaw,
			Program: program,
		})
		if err != nil {
			return err
		}
		if opts.report && (len(c.Adds)+len(c.Drops)+len(c.Differences)+len(c.Notes) > 0) {
			result.Resources = append(result.Resources, ResourceCorrections{URN: urn, Type: resType,
				Adds: c.Adds, Drops: c.Drops, Differences: c.Differences, Notes: c.Notes})
		}
		if c.NoFieldData {
			result.NoFields++
			continue
		}

		result.SkippedFalsySuppressed += c.Tally.SkippedFalsySuppressed
		result.FieldsFromDigest += c.Tally.FromSource
		result.FieldsFromDefaults += c.Tally.FromDefaults
		result.SkippedSensitive += c.Tally.SkippedSensitive
		if c.Changed {
			result.Patched++
		}
		if c.Tally.DeltaValidated {
			result.DeltaValidated++
		}
		if c.Tally.DeltaFailed {
			result.DeltaFailed++
		}
		if !c.Changed && source == nil {
			result.NoMatch++
			result.NoMatchNotes = append(result.NoMatchNotes, noMatchNote(urn, name, "the fields file"))
		}

		if err := patcher.WriteState(rMap, c); err != nil {
			return err
		}
		resourcesRaw[i] = rMap
	}
	return nil
}

// reportUnsupported records a resource left as imported because its
// provider has no state patching (from this source, when from is set).
// Provider resources are never patched, so they are not reported.
func reportUnsupported(result *PatchStateResult, urn, resType, from string) {
	if strings.HasPrefix(resType, "pulumi:providers:") {
		return
	}
	line := urn + ": " + providers.PackageOf(resType) + " state patching not supported"
	if from != "" {
		line += " " + from
	}
	result.Unsupported = append(result.Unsupported, line+"; state left as imported")
}

// providerURN strips the "::<id>" suffix from a provider reference.
func providerURN(ref string) string {
	if i := strings.LastIndex(ref, "::"); i > 0 {
		return ref[:i]
	}
	return ref
}
