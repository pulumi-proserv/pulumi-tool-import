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
	"fmt"
	"sort"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
)

// bridgedPatchOptions configures the bridged strategy's patch-state step.
type bridgedPatchOptions struct {
	Fields           *FieldsFile
	ConfigSecrets    map[string]string
	ConfigDir        string
	Archive          ArchiveOptions    // Preview + ProjectDir, for the lambda archive path
	ProviderVersions map[string]string // from buildProviderVersions(resourcesRaw)

	notRead      *notReadIndex
	programGoals map[string]PreviewStep
}

func newBridgedPatchOptions(fields *FieldsFile, configSecrets map[string]string, configDir string,
	archive ArchiveOptions, providerVersions map[string]string,
) *bridgedPatchOptions {
	o := &bridgedPatchOptions{
		Fields: fields, ConfigSecrets: configSecrets, ConfigDir: configDir,
		Archive: archive, ProviderVersions: providerVersions,
		notRead:      buildNotReadByType(fields),
		programGoals: map[string]PreviewStep{},
	}
	if archive.Preview != nil {
		for _, step := range archive.Preview.Steps {
			urn := step.URN
			if urn == "" {
				urn, _ = step.NewState["urn"].(string)
			}
			o.programGoals[urn] = step
		}
	}
	return o
}

// newPatchRegistry serves patch-state. A fields file can name types from any
// bridged package, so packages without their own strategy fall back to the
// bridged patcher rather than Unsupported.
func newPatchRegistry(opts *bridgedPatchOptions) *providers.Registry {
	return newPatchRegistryWith(bridgedOptions{patch: opts})
}

func newPatchRegistryWith(bridged bridgedOptions) *providers.Registry {
	return newRegistry(bridged).WithFallback(newBridgedStrategy("", bridged))
}

// bridgedCorrectionsState is Corrections.State for the bridged strategy: the
// final maps, after a Recover revert when one happened.
type bridgedCorrectionsState struct {
	Inputs, Outputs map[string]interface{}
}

type bridgedPatcher struct {
	opts    *bridgedPatchOptions
	version string // the resource's provider version, when the engine knows it
}

func (p bridgedPatcher) Compare(_ context.Context, req providers.CompareRequest) (providers.Corrections, error) {
	o := p.opts
	m := req.Match
	notReadFields, hasFields := o.notRead.lookup(m.Type)
	sourceKind := ""
	if m.Source != nil {
		sourceKind = m.Source.Kind()
	}
	if !hasFields {
		// A web app's default actions are corrected from Azure's rules, not
		// field data.
		inputs, outputs := copyOrEmpty(req.Inputs), copyOrEmpty(req.Outputs)
		adds, notes := webAppDefaultActions(m.Type, sourceKind, inputs, outputs)
		if len(adds)+len(notes) == 0 {
			return providers.Corrections{NoFieldData: true}, nil
		}
		return providers.Corrections{Changed: len(adds) > 0, Adds: adds, Notes: notes,
			State: bridgedCorrectionsState{Inputs: inputs, Outputs: outputs}}, nil
	}

	var digResource *ModuleResource
	tfNames := false
	var fromProgram map[string]bool
	var programDiffs []providers.Difference
	switch src := m.Source.(type) {
	case TFSource:
		digResource, tfNames = src.Resource, true
	case CFNSource:
		digResource = src.Resource
	case providers.ImportFileSource:
		digResource, fromProgram, programDiffs = programRecord(src.Inputs, notReadFields)
	}

	archiveRequested := m.Type == "aws:lambda/function:Function" && notReadFields["code"].Asset == "FileArchive"
	archiveSourcePresent := digResource != nil && digResource.Attributes["filename"] != nil && digResource.Attributes["filename"] != ""
	if goal, ok := o.programGoals[m.URN]; ok && goal.NewState != nil && archiveRequested && archiveSourcePresent {
		preview := PreviewDigest{Steps: []PreviewStep{goal}}
		paths, err := preview.LambdaArchivePaths(o.Archive.ProjectDir)
		if err != nil {
			return providers.Corrections{}, err
		}
		path, hasPath := paths[m.URN]
		if !hasPath {
			return providers.Corrections{}, fmt.Errorf("lambda %s does not declare a local code archive in the preview; omit code from the fields file for an image/S3-based program, or wire the deployed ZIP into the program", m.URN)
		}
		resourceCopy := *digResource
		resourceCopy.Attributes = make(map[string]interface{}, len(digResource.Attributes))
		for key, value := range digResource.Attributes {
			resourceCopy.Attributes[key] = value
		}
		resourceCopy.Attributes["filename"] = path
		digResource = &resourceCopy
	}

	var c providers.Corrections
	suppressFalsy := false
	if o.Fields.FalsyDefaultSuppression != nil {
		if minVersion, ok := o.Fields.FalsyDefaultSuppression[providerPackage(m.Type)]; ok {
			provVersion := p.version
			if provVersion == "" {
				provVersion = lookupProviderVersion(m.ProviderRef, o.ProviderVersions)
			}
			if provVersion != "" && semverAtLeast(provVersion, minVersion) {
				suppressFalsy = true
			}
		}
	}

	var fields []patchFieldDescriptor
	for pulumiField, meta := range notReadFields {
		if fromProgram != nil && meta.Asset != "" {
			// preview --json does not carry an asset's contents; leave it to
			// the program.
			continue
		}
		if _, unknown := digResource.attribute(pulumiField).(unknownProgramValue); unknown {
			continue
		}
		suppressDefault := suppressFalsy && meta.Default != nil && isFalsyDefault(meta.Default)
		if suppressDefault {
			c.Tally.SkippedFalsySuppressed++
		}
		tfName := pulumiField
		if tfNames {
			tfName = tfNameForPulumiField(pulumiField)
		}
		fields = append(fields, patchFieldDescriptor{
			PulumiName:              pulumiField,
			TFName:                  tfName,
			Default:                 meta.Default,
			HasDefault:              meta.Default != nil,
			SuppressDefaultFallback: suppressDefault,
			AssetType:               meta.Asset,
			AssetKind:               meta.AssetKind,
			ArchiveFormat:           meta.ArchiveFormat,
			HashField:               meta.HashField,
			LambdaCodeDownload:      providerPackage(m.Type) == "aws",
		})
	}

	inputs := copyOrEmpty(req.Inputs)
	outputs := copyOrEmpty(req.Outputs)
	res, inputs, outputs, err := patchAndValidateResource(m.URN, m.Name, fields, inputs, outputs, digResource, o.ConfigSecrets, o.ConfigDir)
	if err != nil {
		return providers.Corrections{}, err
	}

	c.Changed = res.patched
	c.Tally.FromSource = res.fieldsFromDigest
	c.Tally.FromDefaults = res.fieldsFromDefaults
	c.Tally.SkippedSensitive = res.skippedSensitive
	c.Tally.DeltaValidated = res.deltaValidated
	c.Tally.DeltaFailed = res.deltaFailed
	c.State = bridgedCorrectionsState{Inputs: inputs, Outputs: outputs}
	for key, value := range inputs {
		if old, had := req.Inputs[key]; !had || !equalValues(old, value) {
			evidence := "fields-file"
			if fromProgram[key] {
				evidence = "program"
			}
			c.Adds = append(c.Adds, providers.FieldChange{Path: key, Value: value, Reason: "not_read", Evidence: evidence})
		}
	}
	sort.Slice(c.Adds, func(i, j int) bool { return c.Adds[i].Path < c.Adds[j].Path })
	c.Differences = append(c.Differences, programDiffs...)
	actionAdds, actionNotes := webAppDefaultActions(m.Type, sourceKind, inputs, outputs)
	c.Adds = append(c.Adds, actionAdds...)
	c.Notes = append(c.Notes, actionNotes...)
	c.Changed = c.Changed || len(actionAdds) > 0
	return c, nil
}

func (p bridgedPatcher) WriteState(resource map[string]interface{}, c providers.Corrections) error {
	st, ok := c.State.(bridgedCorrectionsState)
	if !ok {
		return nil
	}
	resource["inputs"] = st.Inputs
	resource["outputs"] = st.Outputs
	return nil
}

func copyOrEmpty(m map[string]interface{}) map[string]interface{} {
	if m == nil {
		return map[string]interface{}{}
	}
	return deepCopyJSONValue(m).(map[string]interface{})
}

// unknownProgramValue marks a program input preview could not resolve. The
// field is left out of the patch entirely, so neither the unknown sentinel
// nor a schema default lands in state.
type unknownProgramValue struct{}

// unreturnedWhy explains a field Read never returns whose program value
// can't be checked against the cloud.
const unreturnedWhy = "the cloud never returns this field, so the program's value can't be checked " +
	"against it; left unset, so preview shows an update and up sends the program's value. " +
	"Supply the current value (the update re-sets it), or rotate it on purpose"

// programRecord turns the program's preview inputs into the value record
// the bridged patch reads for an import-file source. Only fields Read never
// returns are considered: the cloud is the source for everything else.
//
// Nothing checks a program value against the cloud for these fields, so a
// value is written only when it equals the schema default, the value the
// patch writes when the program leaves the field out. Any other value, and
// every secret (preview --json redacts it as "[secret]"), is left unset and
// reported: writing it would hide a program value that differs from the
// cloud's, with no way to notice. fromProgram names the fields whose value
// comes from the program.
func programRecord(program map[string]interface{}, notRead map[string]notReadFieldMeta,
) (*ModuleResource, map[string]bool, []providers.Difference) {
	attrs := map[string]interface{}{}
	fromProgram := map[string]bool{}
	var diffs []providers.Difference
	for _, field := range sortedNotReadFields(notRead) {
		value, ok := program[field]
		if !ok || value == nil {
			continue
		}
		if s, isString := value.(string); isString {
			switch s {
			case secretPlaceholder:
				attrs[field] = "(sensitive)"
				diffs = append(diffs, providers.Difference{Path: field, Program: secretPlaceholder, Why: unreturnedWhy})
				continue
			case unknownPlaceholder:
				attrs[field] = unknownProgramValue{}
				continue
			}
		}
		if def := notRead[field].Default; def != nil && equalValues(value, def) {
			attrs[field] = value
			fromProgram[field] = true
			continue
		}
		attrs[field] = unknownProgramValue{}
		diffs = append(diffs, providers.Difference{Path: field, Program: value, Why: unreturnedWhy})
	}
	return &ModuleResource{Attributes: attrs}, fromProgram, diffs
}

func sortedNotReadFields(m map[string]notReadFieldMeta) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// attribute is nil-safe: a Terraform or CloudFormation match can lack a
// digest record.
func (r *ModuleResource) attribute(name string) interface{} {
	if r == nil {
		return nil
	}
	return r.Attributes[name]
}
