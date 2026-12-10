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
	bridged := bridgedOptions{patch: opts}
	return newRegistry(bridged).WithFallback(newBridgedStrategy("", bridged))
}

// bridgedCorrectionsState is Corrections.State for the bridged strategy: the
// final maps, after a Recover revert when one happened.
type bridgedCorrectionsState struct {
	Inputs, Outputs map[string]interface{}
}

type bridgedPatcher struct{ opts *bridgedPatchOptions }

func (p bridgedPatcher) Compare(_ context.Context, req providers.CompareRequest) (providers.Corrections, error) {
	o := p.opts
	m := req.Match
	notReadFields, hasFields := o.notRead.lookup(m.Type)
	if !hasFields {
		return providers.Corrections{NoFieldData: true}, nil
	}

	var digResource *ModuleResource
	tfNames := false
	switch src := m.Source.(type) {
	case TFSource:
		digResource, tfNames = src.Resource, true
	case CFNSource:
		digResource = src.Resource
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
			provVersion := lookupProviderVersion(m.ProviderRef, o.ProviderVersions)
			if provVersion != "" && semverAtLeast(provVersion, minVersion) {
				suppressFalsy = true
			}
		}
	}

	var fields []patchFieldDescriptor
	for pulumiField, meta := range notReadFields {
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
			c.Adds = append(c.Adds, providers.FieldChange{Path: key, Value: value, Reason: "not_read", Evidence: "fields-file"})
		}
	}
	sort.Slice(c.Adds, func(i, j int) bool { return c.Adds[i].Path < c.Adds[j].Path })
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
