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

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
)

// patchResources runs each custom resource's provider strategy and folds the
// results into result. matchSource returns the source's record for a state
// resource, or nil when the source has none.
func patchResources(ctx context.Context, resourcesRaw []interface{}, reg *providers.Registry,
	matchSource func(urn, name, resType string) providers.SourceRecord, result *PatchStateResult,
) error {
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

		provider, err := reg.Lookup(resType).Open(ctx, providers.OpenRequest{})
		if err != nil {
			return err
		}
		patcher := provider.Patcher()
		if patcher == nil {
			result.NoFields++
			continue
		}

		source := matchSource(urn, name, resType)
		inputsRaw, _ := rMap["inputs"].(map[string]interface{})
		outputsRaw, _ := rMap["outputs"].(map[string]interface{})
		c, err := patcher.Compare(ctx, providers.CompareRequest{
			Match:   providers.Match{URN: urn, Name: name, Type: resType, Source: source, ProviderRef: providerRef},
			Inputs:  inputsRaw,
			Outputs: outputsRaw,
		})
		if err != nil {
			return err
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
